package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad_ExpandsEnv(t *testing.T) {
	t.Setenv("RSSD_WEBHOOK_TOKEN", "abc123")
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
webhook:
  url: https://example.com/hook
  bearer_token: ${RSSD_WEBHOOK_TOKEN}
feeds:
  - id: f1
    url: https://example.com/feed.xml
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Webhook.BearerToken != "abc123" {
		t.Fatalf("expected expanded token, got %q", cfg.Webhook.BearerToken)
	}
	if !cfg.Feeds[0].IsEnabled() {
		t.Fatalf("expected default feed enabled")
	}
}

func TestLoad_RejectsInsecureWebhookByDefault(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
webhook:
  url: http://example.com/hook
  bearer_token: token
feeds:
  - id: f1
    url: https://example.com/feed.xml
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(cfgPath)
	if err == nil {
		t.Fatalf("expected insecure webhook validation error")
	}
	if !strings.Contains(err.Error(), "must use https") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoad_AllowsInsecureWebhookWhenExplicitlyEnabled(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
webhook:
  url: http://example.com/hook
  bearer_token: token
  allow_insecure_http: true
feeds:
  - id: f1
    url: https://example.com/feed.xml
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("expected config load success, got: %v", err)
	}
	if !cfg.Webhook.AllowInsecureHTTP {
		t.Fatalf("expected allow_insecure_http=true")
	}
}
