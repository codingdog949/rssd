package fetcher

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Fetcher struct {
	client             *http.Client
	userAgent          string
	maxBytes           int64
	insecureSkipVerify bool
}

func New(timeout time.Duration, userAgent string, maxBytes int64, insecureSkipVerify bool) *Fetcher {
	if maxBytes <= 0 {
		maxBytes = 10 * 1024 * 1024
	}
	transport := &http.Transport{}
	// This switch is intentionally test-only and should stay disabled in production.
	if insecureSkipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // test-only flag
	}
	return &Fetcher{
		client:             &http.Client{Timeout: timeout, Transport: transport},
		userAgent:          userAgent,
		maxBytes:           maxBytes,
		insecureSkipVerify: insecureSkipVerify,
	}
}

func (f *Fetcher) Fetch(ctx context.Context, feedURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", f.userAgent)
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml, */*")

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request feed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("feed status code: %d", resp.StatusCode)
	}

	// Read one extra byte so we can detect and reject oversized responses deterministically.
	body, err := io.ReadAll(io.LimitReader(resp.Body, f.maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read feed body: %w", err)
	}
	if int64(len(body)) > f.maxBytes {
		return nil, fmt.Errorf("feed body too large: > %d bytes", f.maxBytes)
	}
	return body, nil
}
