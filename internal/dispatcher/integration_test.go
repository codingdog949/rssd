package dispatcher

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"rssd/internal/config"
	"rssd/internal/dedup"
	"rssd/internal/fetcher"
	"rssd/internal/metrics"
	"rssd/internal/webhook"
)

func boolPtr(v bool) *bool { return &v }

func TestRunFeedOnce_DedupAcrossRuns(t *testing.T) {
	rss := `<?xml version="1.0" encoding="UTF-8" ?>
<rss version="2.0">
  <channel>
    <title>Demo</title>
    <item>
      <guid>1</guid>
      <title>A</title>
      <link>https://example.com/a</link>
      <pubDate>Tue, 10 Feb 2026 10:00:00 GMT</pubDate>
      <description>x</description>
    </item>
  </channel>
</rss>`

	rssSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(rss))
	}))
	defer rssSrv.Close()

	var webhookCalls atomic.Int64
	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookCalls.Add(1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusOK)
	}))
	defer webhookSrv.Close()

	dbPath := filepath.Join(t.TempDir(), "rssd.db")
	store, err := dedup.NewSQLite(dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer store.Close()

	cfg := config.Config{
		Global:  config.GlobalConfig{DefaultIntervalSeconds: 120, HTTPTimeoutSeconds: 5, MaxConcurrency: 2, MaxFeedBytes: 1024 * 1024, UserAgent: "rssd-test"},
		Webhook: config.WebhookConfig{URL: webhookSrv.URL, BearerToken: "token", TimeoutSeconds: 3},
		Feeds:   []config.FeedConfig{{ID: "f1", URL: rssSrv.URL}},
	}
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")

	svc := New(
		cfgPath,
		cfg,
		slog.Default(),
		fetcher.New(3*time.Second, "rssd-test", 1024*1024, false),
		store,
		webhook.New(webhookSrv.URL, "token", 3*time.Second, false),
		&metrics.Metrics{},
	)

	feed := cfg.Feeds[0]
	if _, err := svc.runFeedOnce(context.Background(), feed, false); err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	if _, err := svc.runFeedOnce(context.Background(), feed, false); err != nil {
		t.Fatalf("second run failed: %v", err)
	}

	if webhookCalls.Load() != 1 {
		t.Fatalf("expected 1 webhook call, got %d", webhookCalls.Load())
	}
}

func TestApplyConfig_UpdatesWebhookClient(t *testing.T) {
	rss := `<?xml version="1.0" encoding="UTF-8" ?>
<rss version="2.0"><channel><title>Demo</title><item><guid>1</guid><title>A</title><link>https://example.com/a</link></item></channel></rss>`
	rssSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(rss))
	}))
	defer rssSrv.Close()

	var firstCalls atomic.Int64
	firstWebhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		firstCalls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer firstWebhookSrv.Close()

	var secondCalls atomic.Int64
	secondWebhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		secondCalls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer secondWebhookSrv.Close()

	dbPath := filepath.Join(t.TempDir(), "rssd.db")
	store, err := dedup.NewSQLite(dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer store.Close()

	cfg := config.Config{
		Global: config.GlobalConfig{
			DefaultIntervalSeconds: 120,
			HTTPTimeoutSeconds:     5,
			MaxConcurrency:         2,
			MaxFeedBytes:           1024 * 1024,
			UserAgent:              "rssd-test",
		},
		Webhook: config.WebhookConfig{URL: firstWebhookSrv.URL, BearerToken: "token-1", TimeoutSeconds: 3},
		Feeds:   []config.FeedConfig{{ID: "f1", URL: rssSrv.URL, Enabled: boolPtr(false)}},
	}

	svc := New(
		filepath.Join(t.TempDir(), "config.yaml"),
		cfg,
		slog.Default(),
		fetcher.New(3*time.Second, "rssd-test", 1024*1024, false),
		store,
		webhook.New(firstWebhookSrv.URL, "token-1", 3*time.Second, false),
		&metrics.Metrics{},
	)

	feed := config.FeedConfig{ID: "f1", URL: rssSrv.URL}
	if _, err := svc.runFeedOnce(context.Background(), feed, false); err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	if firstCalls.Load() != 1 {
		t.Fatalf("expected first webhook to be called once, got %d", firstCalls.Load())
	}

	// Use a new item GUID to avoid dedup skip.
	rss2 := `<?xml version="1.0" encoding="UTF-8" ?>
<rss version="2.0"><channel><title>Demo</title><item><guid>2</guid><title>B</title><link>https://example.com/b</link></item></channel></rss>`
	rssSrv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(rss2))
	})

	cfg.Webhook.URL = secondWebhookSrv.URL
	cfg.Webhook.BearerToken = "token-2"
	svc.applyConfig(context.Background(), cfg)

	if _, err := svc.runFeedOnce(context.Background(), feed, false); err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if secondCalls.Load() != 1 {
		t.Fatalf("expected second webhook to be called once, got %d", secondCalls.Load())
	}
}
