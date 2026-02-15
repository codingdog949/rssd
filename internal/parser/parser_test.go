package parser

import (
	"testing"
	"time"
)

func TestDedupKeyStable(t *testing.T) {
	now := time.Now().UTC()
	item := Item{Title: "hello", Link: "https://a", Published: &now}
	k1 := DedupKey("f1", item)
	k2 := DedupKey("f1", item)
	if k1 != k2 {
		t.Fatalf("dedup key not stable: %s %s", k1, k2)
	}
}
