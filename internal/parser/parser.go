package parser

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
)

type ParsedFeed struct {
	Title      string
	TTLSeconds int
	Items      []Item
}

type Item struct {
	ID         string
	Title      string
	Link       string
	Author     string
	Summary    string
	Content    string
	Categories []string
	Published  *time.Time
	Updated    *time.Time
	Raw        map[string]string
}

func Parse(feedBytes []byte) (ParsedFeed, error) {
	p := gofeed.NewParser()
	feed, err := p.ParseString(string(feedBytes))
	if err != nil {
		return ParsedFeed{}, fmt.Errorf("parse feed: %w", err)
	}

	out := ParsedFeed{Title: feed.Title, TTLSeconds: extractTTL(feed)}
	for _, it := range feed.Items {
		item := Item{
			ID:         strings.TrimSpace(it.GUID),
			Title:      strings.TrimSpace(it.Title),
			Link:       strings.TrimSpace(it.Link),
			Summary:    strings.TrimSpace(it.Description),
			Content:    strings.TrimSpace(it.Content),
			Categories: it.Categories,
			Raw: map[string]string{
				"guid":        strings.TrimSpace(it.GUID),
				"title":       strings.TrimSpace(it.Title),
				"link":        strings.TrimSpace(it.Link),
				"description": strings.TrimSpace(it.Description),
			},
		}
		if it.Author != nil {
			item.Author = strings.TrimSpace(it.Author.Name)
		}
		if it.PublishedParsed != nil {
			t := it.PublishedParsed.UTC()
			item.Published = &t
			item.Raw["published"] = t.Format(time.RFC3339)
		}
		if it.UpdatedParsed != nil {
			t := it.UpdatedParsed.UTC()
			item.Updated = &t
			item.Raw["updated"] = t.Format(time.RFC3339)
		}
		out.Items = append(out.Items, item)
	}

	// Process older entries first to preserve chronological delivery order.
	sort.Slice(out.Items, func(i, j int) bool {
		pi := out.Items[i].Published
		pj := out.Items[j].Published
		if pi == nil && pj == nil {
			return out.Items[i].Title < out.Items[j].Title
		}
		if pi == nil {
			return true
		}
		if pj == nil {
			return false
		}
		return pi.Before(*pj)
	})

	return out, nil
}

func extractTTL(feed *gofeed.Feed) int {
	if feed == nil || feed.Extensions == nil {
		return 0
	}
	// RSS `<ttl>` is commonly exposed via extensions and typically in minutes.
	for ns, byName := range feed.Extensions {
		_ = ns
		exts := byName["ttl"]
		for _, ext := range exts {
			v := strings.TrimSpace(ext.Value)
			if v == "" {
				continue
			}
			n, err := strconv.Atoi(v)
			if err == nil && n > 0 {
				// RSS ttl is usually minutes.
				return n * 60
			}
		}
	}
	return 0
}

func DedupKey(feedID string, item Item) string {
	// Priority: guid > link > title+published_at fallback.
	base := strings.TrimSpace(item.ID)
	if base == "" {
		base = strings.TrimSpace(strings.ToLower(item.Link))
	}
	if base == "" {
		timePart := ""
		if item.Published != nil {
			timePart = item.Published.UTC().Format(time.RFC3339)
		}
		base = strings.TrimSpace(item.Title) + "|" + timePart
	}
	sum := sha256.Sum256([]byte(feedID + "|" + base))
	return hex.EncodeToString(sum[:])
}

func EventID(feedID string, item Item) string {
	// Event ID is stable for the same logical item content identity.
	link := strings.ToLower(strings.TrimSpace(item.Link))
	key := link
	if key == "" {
		key = strings.TrimSpace(item.Title)
	}
	if item.Published != nil {
		key += "|" + item.Published.UTC().Format(time.RFC3339)
	}
	sum := sha256.Sum256([]byte(feedID + "|" + key))
	return hex.EncodeToString(sum[:])
}
