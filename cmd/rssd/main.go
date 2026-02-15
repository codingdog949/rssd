package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"rssd/internal/config"
	"rssd/internal/dedup"
	"rssd/internal/dispatcher"
	"rssd/internal/fetcher"
	"rssd/internal/httpserver"
	"rssd/internal/metrics"
	"rssd/internal/webhook"
)

func main() {
	var cfgPath string
	var dbPath string
	flag.StringVar(&cfgPath, "config", "./config.yaml", "path to config yaml")
	flag.StringVar(&dbPath, "db", "./data/rssd.db", "path to sqlite db")
	flag.Parse()

	// Build logger first so all startup failures are visible with consistent fields.
	logger := buildLogger()

	// Load + validate runtime config (including env placeholder expansion).
	cfg, err := config.Load(cfgPath)
	if err != nil {
		logger.Error("load config failed", "error", err)
		os.Exit(1)
	}

	if err := dispatcher.EnsureDataDir(dbPath); err != nil {
		logger.Error("create data dir failed", "error", err)
		os.Exit(1)
	}
	if cfg.Global.InsecureSkipVerify {
		logger.Warn("global.insecure_skip_verify=true; use for testing only")
	}

	// SQLite stores sent/delivery-attempt state so dedup survives restarts.
	store, err := dedup.NewSQLite(dbPath)
	if err != nil {
		logger.Error("open sqlite failed", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	m := &metrics.Metrics{}
	f := fetcher.New(
		time.Duration(cfg.Global.HTTPTimeoutSeconds)*time.Second,
		cfg.Global.UserAgent,
		cfg.Global.MaxFeedBytes,
		cfg.Global.InsecureSkipVerify,
	)
	w := webhook.New(cfg.Webhook.URL, cfg.Webhook.BearerToken, time.Duration(cfg.Webhook.TimeoutSeconds)*time.Second, cfg.Webhook.IncludeRaw)
	svc := dispatcher.New(cfgPath, cfg, logger, f, store, w, m)

	// Cancel root context on SIGINT/SIGTERM for graceful shutdown.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Health endpoints are intentionally lightweight and always-on.
	httpSrv := httpserver.New(cfg.Global.HealthAddr, svc.IsReady, m)
	go func() {
		logger.Info("health server started", "addr", cfg.Global.HealthAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("health server error", "error", err)
			stop()
		}
	}()

	logger.Info("rssd service started")
	if err := svc.Run(ctx); err != nil {
		logger.Error("service stopped with error", "error", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	logger.Info("rssd service stopped")
}

func buildLogger() *slog.Logger {
	level := new(slog.LevelVar)
	switch strings.ToLower(strings.TrimSpace(os.Getenv("RSSD_LOG_LEVEL"))) {
	case "debug":
		level.Set(slog.LevelDebug)
	case "warn":
		level.Set(slog.LevelWarn)
	case "error":
		level.Set(slog.LevelError)
	default:
		level.Set(slog.LevelInfo)
	}
	h := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	return slog.New(h).With("service", "rssd", "version", version())
}

func version() string {
	if v := os.Getenv("RSSD_VERSION"); v != "" {
		return v
	}
	return "dev"
}
