package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Global  GlobalConfig  `yaml:"global"`
	Webhook WebhookConfig `yaml:"webhook"`
	Feeds   []FeedConfig  `yaml:"feeds"`
}

type GlobalConfig struct {
	DefaultIntervalSeconds int    `yaml:"default_interval_seconds"`
	HTTPTimeoutSeconds     int    `yaml:"http_timeout_seconds"`
	MaxConcurrency         int    `yaml:"max_concurrency"`
	MaxFeedBytes           int64  `yaml:"max_feed_bytes"`
	InsecureSkipVerify     bool   `yaml:"insecure_skip_verify"`
	UserAgent              string `yaml:"user_agent"`
	HealthAddr             string `yaml:"health_addr"`
}

type WebhookConfig struct {
	URL               string `yaml:"url"`
	BearerToken       string `yaml:"bearer_token"`
	TimeoutSeconds    int    `yaml:"timeout_seconds"`
	IncludeRaw        bool   `yaml:"include_raw"`
	AllowInsecureHTTP bool   `yaml:"allow_insecure_http"`
}

type FeedConfig struct {
	ID                   string `yaml:"id"`
	URL                  string `yaml:"url"`
	Enabled              *bool  `yaml:"enabled"`
	MinIntervalSeconds   int    `yaml:"min_interval_seconds"`
	MaxIntervalSeconds   int    `yaml:"max_interval_seconds"`
	ForceIntervalSeconds int    `yaml:"force_interval_seconds"`
}

func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	// Allow `${ENV_NAME}` style placeholders in YAML.
	expanded := os.ExpandEnv(string(b))

	var cfg Config
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config yaml: %w", err)
	}

	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Global.DefaultIntervalSeconds <= 0 {
		c.Global.DefaultIntervalSeconds = 120
	}
	if c.Global.HTTPTimeoutSeconds <= 0 {
		c.Global.HTTPTimeoutSeconds = 15
	}
	if c.Global.MaxConcurrency <= 0 {
		c.Global.MaxConcurrency = 4
	}
	if c.Global.MaxFeedBytes <= 0 {
		c.Global.MaxFeedBytes = 10 * 1024 * 1024
	}
	if strings.TrimSpace(c.Global.UserAgent) == "" {
		c.Global.UserAgent = "rssd/1.0"
	}
	if strings.TrimSpace(c.Global.HealthAddr) == "" {
		c.Global.HealthAddr = ":8080"
	}
	if c.Webhook.TimeoutSeconds <= 0 {
		c.Webhook.TimeoutSeconds = 10
	}
	for i := range c.Feeds {
		if c.Feeds[i].MinIntervalSeconds <= 0 {
			c.Feeds[i].MinIntervalSeconds = 15
		}
		if c.Feeds[i].MaxIntervalSeconds <= 0 {
			c.Feeds[i].MaxIntervalSeconds = 1800
		}
	}
	if !c.Webhook.IncludeRaw {
		// false is a valid user value, so keep false by default to reduce payload size.
		// If users need raw fields they can set include_raw: true.
	}
}

func (c Config) Validate() error {
	// Keep validation strict so runtime failures happen at startup, not mid-loop.
	if strings.TrimSpace(c.Webhook.URL) == "" {
		return fmt.Errorf("webhook.url is required")
	}
	webhookURL, err := url.Parse(strings.TrimSpace(c.Webhook.URL))
	if err != nil {
		return fmt.Errorf("webhook.url is invalid: %w", err)
	}
	if webhookURL.Scheme == "" || webhookURL.Host == "" {
		return fmt.Errorf("webhook.url must include scheme and host")
	}
	// Default to HTTPS to avoid accidentally leaking webhook credentials over plaintext.
	if webhookURL.Scheme != "https" && !c.Webhook.AllowInsecureHTTP {
		return fmt.Errorf("webhook.url must use https unless webhook.allow_insecure_http=true")
	}
	if strings.TrimSpace(c.Webhook.BearerToken) == "" {
		return fmt.Errorf("webhook.bearer_token is required")
	}

	seen := map[string]struct{}{}
	enabledCount := 0
	// Reject duplicate IDs so dedup keys and logs remain unambiguous.
	for _, f := range c.Feeds {
		if strings.TrimSpace(f.ID) == "" {
			return fmt.Errorf("feeds[].id is required")
		}
		if strings.TrimSpace(f.URL) == "" {
			return fmt.Errorf("feeds[%s].url is required", f.ID)
		}
		if _, ok := seen[f.ID]; ok {
			return fmt.Errorf("duplicate feed id: %s", f.ID)
		}
		seen[f.ID] = struct{}{}
		if f.IsEnabled() {
			enabledCount++
		}
	}
	if enabledCount == 0 {
		return fmt.Errorf("at least one enabled feed is required")
	}
	return nil
}

func (f FeedConfig) IsEnabled() bool {
	// nil means "not set in YAML", defaulting to enabled.
	if f.Enabled == nil {
		return true
	}
	return *f.Enabled
}

// Fingerprint normalizes config ordering so semantically equivalent files hash identically.
func (c Config) Fingerprint() string {
	clone := c
	// Sort first so equivalent configs hash to the same value.
	sort.Slice(clone.Feeds, func(i, j int) bool { return clone.Feeds[i].ID < clone.Feeds[j].ID })
	b, _ := yaml.Marshal(clone)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
