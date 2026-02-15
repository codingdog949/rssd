package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"rssd/internal/parser"
)

type Client struct {
	url         string
	bearerToken string
	httpClient  *http.Client
	includeRaw  bool
}

type Event struct {
	EventID   string      `json:"event_id"`
	EventType string      `json:"event_type"`
	Source    EventSource `json:"source"`
	Item      EventItem   `json:"item"`
	FetchedAt string      `json:"fetched_at"`
	Raw       any         `json:"raw,omitempty"`
}

type EventSource struct {
	FeedID    string `json:"feed_id"`
	FeedURL   string `json:"feed_url"`
	FeedTitle string `json:"feed_title"`
}

type EventItem struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Link       string   `json:"link"`
	Author     string   `json:"author,omitempty"`
	Summary    string   `json:"summary,omitempty"`
	Content    string   `json:"content,omitempty"`
	Categories []string `json:"categories,omitempty"`
	Published  string   `json:"published_at,omitempty"`
	Updated    string   `json:"updated_at,omitempty"`
}

func New(url, token string, timeout time.Duration, includeRaw bool) *Client {
	return &Client{
		url:         strings.TrimSpace(url),
		bearerToken: strings.TrimSpace(token),
		httpClient:  &http.Client{Timeout: timeout},
		includeRaw:  includeRaw,
	}
}

// BuildEvent normalizes parser output into a stable webhook payload schema.
func BuildEvent(feedID, feedURL, feedTitle string, item parser.Item, fetchedAt time.Time, includeRaw bool) Event {
	e := Event{
		EventID:   parser.EventID(feedID, item),
		EventType: "rss.item.created",
		Source: EventSource{
			FeedID:    feedID,
			FeedURL:   feedURL,
			FeedTitle: feedTitle,
		},
		Item: EventItem{
			ID:         item.ID,
			Title:      item.Title,
			Link:       item.Link,
			Author:     item.Author,
			Summary:    item.Summary,
			Content:    item.Content,
			Categories: item.Categories,
		},
		FetchedAt: fetchedAt.UTC().Format(time.RFC3339),
	}
	if item.Published != nil {
		e.Item.Published = item.Published.UTC().Format(time.RFC3339)
	}
	if item.Updated != nil {
		e.Item.Updated = item.Updated.UTC().Format(time.RFC3339)
	}
	if includeRaw {
		e.Raw = item.Raw
	}
	return e
}

// Send returns status code + sampled response body so callers can decide retry behavior.
func (c *Client) Send(ctx context.Context, event Event) (int, string, error) {
	body, err := json.Marshal(event)
	if err != nil {
		return 0, "", fmt.Errorf("marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return 0, "", fmt.Errorf("build webhook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.bearerToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("send webhook request: %w", err)
	}
	defer resp.Body.Close()

	// Keep response body sampling bounded for logs/debug use.
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	respStr := strings.TrimSpace(string(respBody))

	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		return resp.StatusCode, respStr, nil
	}
	return resp.StatusCode, respStr, fmt.Errorf("webhook status code %d", resp.StatusCode)
}

func ShouldRetry(status int, err error) bool {
	// Retry only transport failures, 429, and 5xx.
	if err != nil && status == 0 {
		return true
	}
	if status == http.StatusTooManyRequests {
		return true
	}
	if status >= 500 && status <= 599 {
		return true
	}
	return false
}
