package dedup

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// AttemptRecord captures one webhook delivery try for troubleshooting/audit.
type AttemptRecord struct {
	FeedID      string
	DedupKey    string
	AttemptNo   int
	StatusCode  int
	DurationMS  int64
	ErrorDigest string
}

type Store struct {
	db *sql.DB
}

func NewSQLite(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// WAL improves read/write concurrency for this append-heavy workload.
	if _, err := db.Exec(`PRAGMA journal_mode=WAL;`); err != nil {
		return nil, fmt.Errorf("set journal mode: %w", err)
	}
	// Wait briefly instead of immediately failing on transient sqlite locks.
	if _, err := db.Exec(`PRAGMA busy_timeout=3000;`); err != nil {
		return nil, fmt.Errorf("set busy timeout: %w", err)
	}

	s := &Store{db: db}
	if err := s.init(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) init() error {
	schema := `
CREATE TABLE IF NOT EXISTS sent_items (
	id INTEGER PRIMARY KEY,
	feed_id TEXT NOT NULL,
	dedup_key TEXT NOT NULL,
	item_link TEXT,
	published_at TEXT,
	sent_at TEXT NOT NULL,
	webhook_status INTEGER,
	UNIQUE(feed_id, dedup_key)
);
CREATE INDEX IF NOT EXISTS idx_sent_feed ON sent_items(feed_id);

CREATE TABLE IF NOT EXISTS delivery_attempts (
	id INTEGER PRIMARY KEY,
	feed_id TEXT NOT NULL,
	dedup_key TEXT NOT NULL,
	attempt_no INTEGER NOT NULL,
	status_code INTEGER,
	duration_ms INTEGER,
	error_digest TEXT,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_attempt_feed_key ON delivery_attempts(feed_id, dedup_key);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("init schema: %w", err)
	}
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Seen(ctx context.Context, feedID, dedupKey string) (bool, error) {
	const q = `SELECT 1 FROM sent_items WHERE feed_id = ? AND dedup_key = ? LIMIT 1`
	var n int
	err := s.db.QueryRowContext(ctx, q, feedID, dedupKey).Scan(&n)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("query seen: %w", err)
	}
	return true, nil
}

// MarkSent records successful delivery; duplicates are ignored by UNIQUE(feed_id, dedup_key).
func (s *Store) MarkSent(ctx context.Context, feedID, dedupKey, link string, publishedAt *time.Time, status int) error {
	const q = `INSERT INTO sent_items(feed_id, dedup_key, item_link, published_at, sent_at, webhook_status)
VALUES(?, ?, ?, ?, ?, ?)
ON CONFLICT(feed_id, dedup_key) DO NOTHING`

	pub := ""
	if publishedAt != nil {
		pub = publishedAt.UTC().Format(time.RFC3339)
	}

	_, err := s.db.ExecContext(
		ctx,
		q,
		feedID,
		dedupKey,
		link,
		pub,
		time.Now().UTC().Format(time.RFC3339),
		status,
	)
	if err != nil {
		return fmt.Errorf("mark sent: %w", err)
	}
	return nil
}

// RecordAttempt keeps per-try status even when final delivery succeeds later.
func (s *Store) RecordAttempt(ctx context.Context, r AttemptRecord) error {
	const q = `INSERT INTO delivery_attempts(feed_id, dedup_key, attempt_no, status_code, duration_ms, error_digest, created_at)
VALUES(?, ?, ?, ?, ?, ?, ?)`
	_, err := s.db.ExecContext(
		ctx,
		q,
		r.FeedID,
		r.DedupKey,
		r.AttemptNo,
		r.StatusCode,
		r.DurationMS,
		r.ErrorDigest,
		time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("record attempt: %w", err)
	}
	return nil
}
