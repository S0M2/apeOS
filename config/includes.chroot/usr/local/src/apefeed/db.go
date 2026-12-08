package main

import (
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Feed struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Category     string `json:"category"`
	URL          string `json:"url"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	LastSync     string `json:"last_sync,omitempty"`
	LastError    string `json:"last_error,omitempty"`
	UnreadCount  int    `json:"unread_count"`
}

type Article struct {
	ID          string `json:"id"`
	FeedID      string `json:"feed_id"`
	FeedName    string `json:"feed_name"`
	Title       string `json:"title"`
	Link        string `json:"link"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"` // RFC3339
	Read        bool   `json:"read"`
	Starred     bool   `json:"starred"`
}

type DB struct {
	sql *sql.DB
}

func hashID(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:8])
}

func openDB(dir string) (*DB, error) {
	if dir == "" {
		h, _ := os.UserHomeDir()
		dir = filepath.Join(h, ".local", "share", "apefeed")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	sqldb, err := sql.Open("sqlite", filepath.Join(dir, "apefeed.db")+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	d := &DB{sql: sqldb}
	if err := d.migrate(); err != nil {
		_ = sqldb.Close()
		return nil, err
	}
	d.seedDefaults()
	d.PruneOldArticles(30)
	return d, nil
}

func (d *DB) Close() error { return d.sql.Close() }

func (d *DB) migrate() error {
	_, err := d.sql.Exec(`
CREATE TABLE IF NOT EXISTS feeds (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	category TEXT NOT NULL DEFAULT 'Tech',
	url TEXT NOT NULL UNIQUE,
	etag TEXT NOT NULL DEFAULT '',
	last_modified TEXT NOT NULL DEFAULT '',
	last_sync TEXT NOT NULL DEFAULT '',
	last_error TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS articles (
	id TEXT PRIMARY KEY,
	feed_id TEXT NOT NULL,
	feed_name TEXT NOT NULL,
	title TEXT NOT NULL,
	link TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL DEFAULT '',
	published_at TEXT NOT NULL DEFAULT '',
	read INTEGER NOT NULL DEFAULT 0,
	starred INTEGER NOT NULL DEFAULT 0,
	fetched_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_art_feed ON articles(feed_id);
CREATE INDEX IF NOT EXISTS idx_art_pub ON articles(published_at DESC);
`)
	return err
}

func (d *DB) seedDefaults() {
	var cnt int
	_ = d.sql.QueryRow(`SELECT COUNT(*) FROM feeds`).Scan(&cnt)
	if cnt > 0 {
		return
	}
	defaults := []Feed{
		{Name: "CERT-FR", Category: "CyberSec", URL: "https://www.cert.ssi.gouv.fr/feed/"},
		{Name: "Debian Security", Category: "CyberSec", URL: "https://www.debian.org/security/dsa-long"},
		{Name: "BleepingComp", Category: "CyberSec", URL: "https://www.bleepingcomputer.com/feed/"},
		{Name: "HackerNews", Category: "Tech", URL: "https://hnrss.org/frontpage"},
	}
	for _, f := range defaults {
		_ = d.UpsertFeed(f)
	}
}

func (d *DB) UpsertFeed(f Feed) error {
	if f.ID == "" {
		f.ID = hashID(f.URL)
	}
	if f.Category == "" {
		f.Category = "Tech"
	}
	_, err := d.sql.Exec(`
INSERT INTO feeds(id, name, category, url, etag, last_modified, last_sync, last_error)
VALUES (?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
	name=excluded.name, category=excluded.category, url=excluded.url,
	etag=excluded.etag, last_modified=excluded.last_modified,
	last_sync=excluded.last_sync, last_error=excluded.last_error`,
		f.ID, f.Name, f.Category, f.URL, f.ETag, f.LastModified, f.LastSync, f.LastError,
	)
	return err
}

func (d *DB) DeleteFeed(id string) error {
	_, _ = d.sql.Exec(`DELETE FROM articles WHERE feed_id=?`, id)
	_, err := d.sql.Exec(`DELETE FROM feeds WHERE id=?`, id)
	return err
}

func (d *DB) ListFeeds() []Feed {
	rows, err := d.sql.Query(`
SELECT f.id, f.name, f.category, f.url, f.etag, f.last_modified, f.last_sync, f.last_error,
       (SELECT COUNT(*) FROM articles a WHERE a.feed_id=f.id AND a.read=0)
FROM feeds f ORDER BY f.category ASC, f.name ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Feed
	for rows.Next() {
		var f Feed
		if rows.Scan(&f.ID, &f.Name, &f.Category, &f.URL, &f.ETag, &f.LastModified, &f.LastSync, &f.LastError, &f.UnreadCount) == nil {
			out = append(out, f)
		}
	}
	return out
}

func (d *DB) UpsertArticles(feed Feed, arts []Article) (added int) {
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := d.sql.Begin()
	if err != nil {
		return 0
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`
INSERT OR IGNORE INTO articles(id, feed_id, feed_name, title, link, body, published_at, read, starred, fetched_at)
VALUES (?,?,?,?,?,?,?,0,0,?)`)
	if err != nil {
		return 0
	}
	defer stmt.Close()
	for _, a := range arts {
		if a.ID == "" {
			a.ID = hashID(feed.ID + "|" + a.Link + "|" + a.Title)
		}
		res, err := stmt.Exec(a.ID, feed.ID, feed.Name, a.Title, a.Link, a.Body, a.PublishedAt, now)
		if err == nil {
			if n, _ := res.RowsAffected(); n > 0 {
				added++
			}
		}
	}
	_ = tx.Commit()
	return added
}

func (d *DB) ListArticles(feedID string, filterMode int, search string) []Article {
	var conds []string
	var args []any
	if feedID != "" {
		conds = append(conds, `feed_id=?`)
		args = append(args, feedID)
	}
	switch filterMode {
	case 1: // Non lus
		conds = append(conds, `read=0`)
	case 2: // Favoris
		conds = append(conds, `starred=1`)
	}
	q := `SELECT id, feed_id, feed_name, title, link, body, published_at, read, starred FROM articles`
	if len(conds) > 0 {
		q += ` WHERE ` + strings.Join(conds, ` AND `)
	}
	q += ` ORDER BY published_at DESC, fetched_at DESC LIMIT 200`

	rows, err := d.sql.Query(q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	low := strings.ToLower(strings.TrimSpace(search))
	var out []Article
	for rows.Next() {
		var a Article
		var r, s int
		if rows.Scan(&a.ID, &a.FeedID, &a.FeedName, &a.Title, &a.Link, &a.Body, &a.PublishedAt, &r, &s) == nil {
			a.Read = r == 1
			a.Starred = s == 1
			if low == "" || strings.Contains(strings.ToLower(a.Title+" "+a.FeedName+" "+a.Body), low) {
				out = append(out, a)
			}
		}
	}
	return out
}

func (d *DB) SetRead(id string, read bool) {
	v := 0
	if read {
		v = 1
	}
	_, _ = d.sql.Exec(`UPDATE articles SET read=? WHERE id=?`, v, id)
}

func (d *DB) ToggleStar(id string) {
	_, _ = d.sql.Exec(`UPDATE articles SET starred = 1 - starred WHERE id=?`, id)
}

func (d *DB) MarkFeedAllRead(feedID string) {
	if feedID == "" {
		_, _ = d.sql.Exec(`UPDATE articles SET read=1`)
		return
	}
	_, _ = d.sql.Exec(`UPDATE articles SET read=1 WHERE feed_id=?`, feedID)
}

// PruneOldArticles supprime les articles non favoris de plus de N jours (les favoris ★ restent à vie).
func (d *DB) PruneOldArticles(days int) {
	cutoff := time.Now().AddDate(0, 0, -days).UTC().Format(time.RFC3339)
	_, _ = d.sql.Exec(`DELETE FROM articles WHERE starred=0 AND fetched_at < ?`, cutoff)
}

func (d *DB) TotalUnread() int {
	var c int
	_ = d.sql.QueryRow(`SELECT COUNT(*) FROM articles WHERE read=0`).Scan(&c)
	return c
}

func relTime(iso string) string {
	if iso == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return ""
	}
	diff := time.Since(t)
	switch {
	case diff < time.Minute:
		return "à l'inst."
	case diff < time.Hour:
		return fmt.Sprintf("%dm", int(diff.Minutes()))
	case diff < 24*time.Hour:
		return fmt.Sprintf("%dh", int(diff.Hours()))
	case diff < 48*time.Hour:
		return "hier"
	default:
		return fmt.Sprintf("%dj", int(diff.Hours()/24))
	}
}

func truncateStr(s string, max int) string {
	r := []rune(s)
	if max <= 0 {
		return ""
	}
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}
