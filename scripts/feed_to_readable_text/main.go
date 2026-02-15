package main

import (
	"flag"
	"fmt"
	"html"
	"os"
	"regexp"
	"strings"

	"rssd/internal/parser"
)

var tagRE = regexp.MustCompile(`<[^>]+>`)

func main() {
	var inPath string
	var outPath string
	flag.StringVar(&inPath, "in", "", "input feed xml/atom file path")
	flag.StringVar(&outPath, "out", "", "output readable text file path")
	flag.Parse()

	if strings.TrimSpace(inPath) == "" || strings.TrimSpace(outPath) == "" {
		fmt.Fprintln(os.Stderr, "usage: go run ./scripts/feed_to_readable_text -in <input.xml> -out <output.txt>")
		os.Exit(2)
	}

	data, err := os.ReadFile(inPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read input failed: %v\n", err)
		os.Exit(1)
	}

	feed, err := parser.Parse(data)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse feed failed: %v\n", err)
		os.Exit(1)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Feed Title: %s\n", feed.Title)
	fmt.Fprintf(&b, "Items: %d\n\n", len(feed.Items))

	for i, item := range feed.Items {
		fmt.Fprintf(&b, "=== Item %d ===\n", i+1)
		fmt.Fprintf(&b, "Title: %s\n", item.Title)
		fmt.Fprintf(&b, "Link: %s\n", item.Link)
		if item.Author != "" {
			fmt.Fprintf(&b, "Author: %s\n", item.Author)
		}
		if item.Published != nil {
			fmt.Fprintf(&b, "Published: %s\n", item.Published.Format("2006-01-02 15:04:05 MST"))
		}
		if item.Updated != nil {
			fmt.Fprintf(&b, "Updated: %s\n", item.Updated.Format("2006-01-02 15:04:05 MST"))
		}
		if len(item.Categories) > 0 {
			fmt.Fprintf(&b, "Categories: %s\n", strings.Join(item.Categories, ", "))
		}

		summary := cleanText(item.Summary)
		if summary != "" {
			fmt.Fprintf(&b, "Summary:\n%s\n", summary)
		}

		content := cleanText(item.Content)
		if content != "" {
			fmt.Fprintf(&b, "Content:\n%s\n", content)
		}
		b.WriteString("\n")
	}

	if err := os.WriteFile(outPath, []byte(b.String()), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write output failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("parsed %d items from %s\n", len(feed.Items), inPath)
	fmt.Printf("saved readable text to %s\n", outPath)
}

func cleanText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = html.UnescapeString(s)
	s = tagRE.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
