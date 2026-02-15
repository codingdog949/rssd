package dispatcher

import (
	"testing"
	"time"

	"rssd/internal/config"
)

func TestComputeInterval(t *testing.T) {
	feed := config.FeedConfig{MinIntervalSeconds: 30, MaxIntervalSeconds: 300}

	if got := ComputeInterval(10, feed, 120); got != 30*time.Second {
		t.Fatalf("expected min clamp 30s, got %v", got)
	}
	if got := ComputeInterval(999, feed, 120); got != 300*time.Second {
		t.Fatalf("expected max clamp 300s, got %v", got)
	}
	if got := ComputeInterval(90, feed, 120); got != 90*time.Second {
		t.Fatalf("expected ttl 90s, got %v", got)
	}
	feed.ForceIntervalSeconds = 5
	if got := ComputeInterval(90, feed, 120); got != 5*time.Second {
		t.Fatalf("expected force interval 5s, got %v", got)
	}
}
