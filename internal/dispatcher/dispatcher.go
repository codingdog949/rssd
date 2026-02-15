package dispatcher

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"

	"rssd/internal/config"
	"rssd/internal/dedup"
	"rssd/internal/fetcher"
	"rssd/internal/metrics"
	"rssd/internal/parser"
	"rssd/internal/retry"
	"rssd/internal/webhook"
)

type Service struct {
	cfgPath string
	logger  *slog.Logger

	fetcher *fetcher.Fetcher
	store   *dedup.Store
	webhook *webhook.Client
	metrics *metrics.Metrics

	ready atomic.Bool

	mu          sync.Mutex
	cfg         config.Config
	fingerprint string
	feedCancel  map[string]context.CancelFunc
	feedDone    map[string]chan struct{}
	sem         chan struct{}
}

func New(cfgPath string, cfg config.Config, logger *slog.Logger, f *fetcher.Fetcher, s *dedup.Store, w *webhook.Client, m *metrics.Metrics) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	if m == nil {
		m = &metrics.Metrics{}
	}
	return &Service{
		cfgPath:     cfgPath,
		logger:      logger,
		fetcher:     f,
		store:       s,
		webhook:     w,
		metrics:     m,
		cfg:         cfg,
		fingerprint: cfg.Fingerprint(),
		feedCancel:  map[string]context.CancelFunc{},
		feedDone:    map[string]chan struct{}{},
		sem:         make(chan struct{}, max(1, cfg.Global.MaxConcurrency)),
	}
}

func (s *Service) IsReady() bool { return s.ready.Load() }

func (s *Service) Metrics() *metrics.Metrics { return s.metrics }

func (s *Service) Run(ctx context.Context) error {
	// Start loops from the initial config, then keep watching for live updates.
	s.applyConfig(ctx, s.cfg)
	s.ready.Store(true)

	go s.watchConfig(ctx)

	<-ctx.Done()
	s.stopAll()
	return nil
}

func (s *Service) watchConfig(ctx context.Context) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		s.logger.Error("failed to create fs watcher", "error", err)
		return
	}
	defer watcher.Close()

	dir := filepath.Dir(s.cfgPath)
	if err := watcher.Add(dir); err != nil {
		s.logger.Error("failed to watch config dir", "dir", dir, "error", err)
		return
	}

	base := filepath.Base(s.cfgPath)
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-watcher.Events:
			if !ok {
				return
			}
			if filepath.Base(ev.Name) != base {
				continue
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
				continue
			}
			// Small debounce to avoid reading half-written files.
			time.Sleep(200 * time.Millisecond)
			s.metrics.ConfigReloadTotal.Add(1)
			cfg, err := config.Load(s.cfgPath)
			if err != nil {
				s.metrics.ConfigReloadErrTotal.Add(1)
				s.logger.Error("config reload failed; keeping old config", "error", err)
				continue
			}
			if cfg.Fingerprint() == s.currentFingerprint() {
				continue
			}
			s.applyConfig(ctx, cfg)
			s.logger.Info("config reloaded")
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			s.logger.Error("fs watcher error", "error", err)
		}
	}
}

func (s *Service) currentFingerprint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fingerprint
}

func (s *Service) applyConfig(rootCtx context.Context, cfg config.Config) {
	// Swap mutable runtime dependencies under lock, then restart loops out of lock.
	s.mu.Lock()
	old := s.feedCancel
	oldDone := s.feedDone
	// Rebuild clients so timeout/TLS/webhook settings take effect immediately.
	s.fetcher = fetcher.New(
		time.Duration(cfg.Global.HTTPTimeoutSeconds)*time.Second,
		cfg.Global.UserAgent,
		cfg.Global.MaxFeedBytes,
		cfg.Global.InsecureSkipVerify,
	)
	s.webhook = webhook.New(
		cfg.Webhook.URL,
		cfg.Webhook.BearerToken,
		time.Duration(cfg.Webhook.TimeoutSeconds)*time.Second,
		cfg.Webhook.IncludeRaw,
	)
	s.feedCancel = map[string]context.CancelFunc{}
	s.feedDone = map[string]chan struct{}{}
	s.cfg = cfg
	s.fingerprint = cfg.Fingerprint()
	s.sem = make(chan struct{}, max(1, cfg.Global.MaxConcurrency))
	s.mu.Unlock()

	// Stop old loops first so each feed has a single active worker.
	for _, cancel := range old {
		cancel()
	}
	for _, done := range oldDone {
		<-done
	}

	for _, feed := range cfg.Feeds {
		// Each enabled feed gets an isolated loop so one noisy source does not block others.
		if !feed.IsEnabled() {
			continue
		}
		feedCtx, cancel := context.WithCancel(rootCtx)
		done := make(chan struct{})

		s.mu.Lock()
		s.feedCancel[feed.ID] = cancel
		s.feedDone[feed.ID] = done
		s.mu.Unlock()

		// Pass config snapshot to avoid racing with future reloads.
		go s.runFeedLoop(feedCtx, feed, cfg, done)
	}
}

func (s *Service) stopAll() {
	s.mu.Lock()
	old := s.feedCancel
	oldDone := s.feedDone
	s.feedCancel = map[string]context.CancelFunc{}
	s.feedDone = map[string]chan struct{}{}
	s.mu.Unlock()

	for _, cancel := range old {
		cancel()
	}
	for _, done := range oldDone {
		<-done
	}
}

func (s *Service) runFeedLoop(ctx context.Context, feed config.FeedConfig, cfg config.Config, done chan struct{}) {
	defer close(done)
	s.logger.Info("feed loop started", "feed_id", feed.ID, "url", feed.URL)
	defer s.logger.Info("feed loop stopped", "feed_id", feed.ID)

	ttlSeconds := 0
	for {
		nextTTL, err := s.runFeedOnce(ctx, feed, cfg.Webhook.IncludeRaw)
		if err != nil && !strings.Contains(err.Error(), "context canceled") {
			s.logger.Warn("feed run failed", "feed_id", feed.ID, "error", err)
		}
		if nextTTL > 0 {
			ttlSeconds = nextTTL
		}

		interval := ComputeInterval(ttlSeconds, feed, cfg.Global.DefaultIntervalSeconds)
		t := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

func (s *Service) runFeedOnce(ctx context.Context, feed config.FeedConfig, includeRaw bool) (int, error) {
	// Global semaphore caps concurrent fetch/send work across all feeds.
	sem := s.currentSemaphore()
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-ctx.Done():
		return 0, ctx.Err()
	}

	fetchClient := s.currentFetcher()
	webhookClient := s.currentWebhook()

	s.metrics.FeedFetchTotal.Add(1)
	feedBytes, err := fetchClient.Fetch(ctx, feed.URL)
	if err != nil {
		s.metrics.FeedFetchErrorTotal.Add(1)
		return 0, err
	}

	parsed, err := parser.Parse(feedBytes)
	if err != nil {
		return 0, fmt.Errorf("parse feed %s: %w", feed.ID, err)
	}

	for _, item := range parsed.Items {
		s.metrics.ItemsSeenTotal.Add(1)

		dedupKey := parser.DedupKey(feed.ID, item)
		seen, err := s.store.Seen(ctx, feed.ID, dedupKey)
		if err != nil {
			s.logger.Error("dedup check failed", "feed_id", feed.ID, "error", err)
			continue
		}
		if seen {
			s.metrics.ItemsDedupedTotal.Add(1)
			continue
		}

		evt := webhook.BuildEvent(feed.ID, feed.URL, parsed.Title, item, time.Now().UTC(), includeRaw)
		// Network errors / 429 / 5xx use exponential backoff retries.
		lastRespBody := ""
		status, sendErr := retry.Do(
			ctx,
			5,
			time.Second,
			func(attempt int) (int, error) {
				statusCode, respBody, err := webhookClient.Send(ctx, evt)
				lastRespBody = respBody
				return statusCode, err
			},
			webhook.ShouldRetry,
			func(ar retry.AttemptResult) {
				if ar.Attempt > 1 {
					s.metrics.WebhookRetryTotal.Add(1)
				}
				errDigest := ""
				if ar.Err != nil {
					errDigest = truncateErr(ar.Err)
					if lastRespBody != "" {
						errDigest += " | webhook_response=" + truncateString(lastRespBody, 256)
					}
				}
				// Attempt logging is best-effort and must not block delivery flow.
				_ = s.store.RecordAttempt(ctx, dedup.AttemptRecord{
					FeedID:      feed.ID,
					DedupKey:    dedupKey,
					AttemptNo:   ar.Attempt,
					StatusCode:  ar.StatusCode,
					DurationMS:  ar.Duration.Milliseconds(),
					ErrorDigest: errDigest,
				})
			},
		)
		if sendErr != nil {
			s.metrics.WebhookErrorTotal.Add(1)
			s.logger.Warn(
				"webhook send failed",
				"feed_id",
				feed.ID,
				"status",
				status,
				"error",
				sendErr,
				"webhook_response",
				truncateString(lastRespBody, 256),
			)
			continue
		}

		if err := s.store.MarkSent(ctx, feed.ID, dedupKey, item.Link, item.Published, status); err != nil {
			s.logger.Error("mark sent failed", "feed_id", feed.ID, "error", err)
			continue
		}
		s.metrics.ItemsSentTotal.Add(1)
	}

	return parsed.TTLSeconds, nil
}

func (s *Service) currentSemaphore() chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sem
}

func (s *Service) currentFetcher() *fetcher.Fetcher {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fetcher
}

func (s *Service) currentWebhook() *webhook.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.webhook
}

func truncateErr(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if len(msg) > 512 {
		msg = msg[:512]
	}
	return msg
}

func truncateString(v string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	if len(v) <= maxLen {
		return v
	}
	return v[:maxLen]
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func EnsureDataDir(dbPath string) error {
	dir := filepath.Dir(dbPath)
	if dir == "." || dir == "" {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}
