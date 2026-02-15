package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"rssd/internal/fetcher"
)

const feedURL = "https://localhost/bilibili/user/video/613668875"

type Sink interface {
	Write(path string, data []byte) error
}

// Mock sink: only file writing, no parser/webhook/dedup involvement.
type FileSink struct{}

func (FileSink) Write(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output dir: %w", err)
		}
	}
	return os.WriteFile(path, data, 0o644)
}

func main() {
	var outPath string
	var insecure bool
	var basicUser string
	var basicPass string
	flag.StringVar(&outPath, "out", "", "output text file path")
	flag.BoolVar(&insecure, "insecure", false, "skip TLS certificate verification (test only)")
	flag.StringVar(&basicUser, "basic-user", "", "optional basic auth username")
	flag.StringVar(&basicPass, "basic-pass", "", "optional basic auth password")
	flag.Parse()

	if outPath == "" {
		fmt.Fprintln(os.Stderr, "missing required flag: -out")
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var body []byte
	var err error
	if insecure || basicUser != "" || basicPass != "" {
		body, err = fetchWithCustomClient(ctx, feedURL, 15*time.Second, "rssd-min-fetch-test/1.0", insecure, basicUser, basicPass)
	} else {
		f := fetcher.New(15*time.Second, "rssd-min-fetch-test/1.0", 10*1024*1024, false)
		body, err = f.Fetch(ctx, feedURL)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "fetch failed: %v\n", err)
		os.Exit(1)
	}

	sink := FileSink{}
	if err := sink.Write(outPath, body); err != nil {
		fmt.Fprintf(os.Stderr, "write failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("fetched %d bytes from %s\n", len(body), feedURL)
	fmt.Printf("saved to %s\n", outPath)
}

func fetchWithCustomClient(
	ctx context.Context,
	url string,
	timeout time.Duration,
	userAgent string,
	insecure bool,
	basicUser string,
	basicPass string,
) ([]byte, error) {
	tr := &http.Transport{}
	if insecure {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: tr,
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml, */*")
	if basicUser != "" || basicPass != "" {
		req.SetBasicAuth(basicUser, basicPass)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request feed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("feed status code: %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read feed body: %w", err)
	}
	return body, nil
}
