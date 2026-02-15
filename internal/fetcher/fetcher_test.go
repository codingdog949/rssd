package fetcher

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetch_RejectsOversizedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("123456"))
	}))
	defer srv.Close()

	f := New(3*time.Second, "rssd-test", 5, false)
	_, err := f.Fetch(context.Background(), srv.URL)
	if err == nil {
		t.Fatalf("expected oversized body error")
	}
}

func TestFetch_InsecureSkipVerifyToggle(t *testing.T) {
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer tlsSrv.Close()

	secureFetcher := New(3*time.Second, "rssd-test", 1024, false)
	_, err := secureFetcher.Fetch(context.Background(), tlsSrv.URL)
	if err == nil {
		t.Fatalf("expected tls verification error without insecure_skip_verify")
	}

	insecureFetcher := New(3*time.Second, "rssd-test", 1024, true)
	body, err := insecureFetcher.Fetch(context.Background(), tlsSrv.URL)
	if err != nil {
		t.Fatalf("expected fetch success with insecure_skip_verify=true, got: %v", err)
	}
	if strings.TrimSpace(string(body)) != "ok" {
		t.Fatalf("unexpected body: %q", string(body))
	}
}
