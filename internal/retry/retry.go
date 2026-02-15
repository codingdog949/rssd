package retry

import (
	"context"
	"time"
)

type AttemptResult struct {
	Attempt    int
	StatusCode int
	Err        error
	Duration   time.Duration
}

// Do executes fn with exponential backoff until it succeeds, reaches maxAttempts,
// or context is canceled.
func Do(ctx context.Context, maxAttempts int, baseDelay time.Duration, fn func(int) (int, error), shouldRetry func(int, error) bool, onAttempt func(AttemptResult)) (int, error) {
	if maxAttempts <= 0 {
		maxAttempts = 1
	}
	if baseDelay <= 0 {
		baseDelay = time.Second
	}

	var lastStatus int
	var lastErr error

	for i := 1; i <= maxAttempts; i++ {
		start := time.Now()
		status, err := fn(i)
		res := AttemptResult{
			Attempt:    i,
			StatusCode: status,
			Err:        err,
			Duration:   time.Since(start),
		}
		if onAttempt != nil {
			onAttempt(res)
		}

		lastStatus, lastErr = status, err
		if !shouldRetry(status, err) || i == maxAttempts {
			return status, err
		}

		// base, 2*base, 4*base...
		delay := baseDelay << (i - 1)
		t := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			t.Stop()
			return lastStatus, ctx.Err()
		case <-t.C:
		}
	}

	return lastStatus, lastErr
}
