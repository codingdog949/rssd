package retry

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDo_RetriesAndStops(t *testing.T) {
	calls := 0
	status, err := Do(
		context.Background(),
		3,
		1*time.Millisecond,
		func(attempt int) (int, error) {
			calls++
			if attempt < 3 {
				return 500, errors.New("boom")
			}
			return 200, nil
		},
		func(status int, err error) bool {
			return err != nil || status >= 500
		},
		nil,
	)
	if err != nil {
		t.Fatalf("expected success, got err=%v", err)
	}
	if status != 200 {
		t.Fatalf("expected 200, got %d", status)
	}
	if calls != 3 {
		t.Fatalf("expected 3 calls, got %d", calls)
	}
}
