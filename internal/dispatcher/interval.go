package dispatcher

import (
	"time"

	"rssd/internal/config"
)

// ComputeInterval applies polling priority:
// force_interval_seconds > feed ttl > default_interval_seconds, then clamps by min/max.
func ComputeInterval(ttlSeconds int, feed config.FeedConfig, defaultSeconds int) time.Duration {
	if feed.ForceIntervalSeconds > 0 {
		return time.Duration(feed.ForceIntervalSeconds) * time.Second
	}

	seconds := defaultSeconds
	// Feed-declared TTL is advisory and may still be clamped below.
	if ttlSeconds > 0 {
		seconds = ttlSeconds
	}

	minSec := feed.MinIntervalSeconds
	if minSec <= 0 {
		minSec = 15
	}
	maxSec := feed.MaxIntervalSeconds
	if maxSec <= 0 {
		maxSec = 1800
	}

	if seconds < minSec {
		seconds = minSec
	}
	if seconds > maxSec {
		seconds = maxSec
	}
	if seconds <= 0 {
		seconds = 120
	}

	return time.Duration(seconds) * time.Second
}
