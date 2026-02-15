package webhook

import (
	"encoding/json"
	"testing"
	"time"

	"rssd/internal/parser"
)

func TestBuildEvent_JSONShape(t *testing.T) {
	now := time.Date(2026, 2, 10, 10, 0, 0, 0, time.UTC)
	item := parser.Item{ID: "id1", Title: "title", Link: "https://x", Raw: map[string]string{"x": "y"}}
	e := BuildEvent("f1", "https://feed", "Feed", item, now, true)
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal event: %v", err)
	}
	if m["event_type"] != "rss.item.created" {
		t.Fatalf("unexpected event_type: %v", m["event_type"])
	}
	if _, ok := m["raw"]; !ok {
		t.Fatalf("expected raw field")
	}
}
