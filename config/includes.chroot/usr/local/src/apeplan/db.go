package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"
	_ "modernc.org/sqlite"
)

// Item : modèle unifié (event | task | reminder)
type Item struct {
	ID              string `json:"id"`
	ParentID        string `json:"parent_id,omitempty"` // sous-tâches
	Type            string `json:"type"`
	Title           string `json:"title"`
	BodyMD          string `json:"body_md,omitempty"`
	Status          string `json:"status"` // open | done | archived
	Priority        int    `json:"priority"`
	Project         string `json:"project,omitempty"`
	Tags            string `json:"tags,omitempty"`
	StartAt         string `json:"start_at,omitempty"` // RFC3339 UTC
	EndAt           string `json:"end_at,omitempty"`   // RFC3339 UTC
	DueDate         string `json:"due_date,omitempty"` // YYYY-MM-DD
	AllDay          bool   `json:"all_day,omitempty"`
	TZ              string `json:"tz,omitempty"`
	Location        string `json:"location,omitempty"`
	RRule           string `json:"rrule,omitempty"` // récurrence (ex: WEEKLY;BYDAY=MO ou after:3d)
	FeedID          string `json:"feed_id,omitempty"`
	FeedName        string `json:"feed_name,omitempty"`
	ExternalUID     string `json:"external_uid,omitempty"`
	RemindBeforeMin int    `json:"remind_before_min,omitempty"`
	NotifiedAt      string `json:"notified_at,omitempty"`
	TimeSpentSec    int    `json:"time_spent_sec,omitempty"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

type CalFeed struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	URL          string `json:"url"`
	Enabled      bool   `json:"enabled"`
	Color        string `json:"color"`
	AuthHeader   string `json:"auth_header,omitempty"` // Bearer ... ou Basic ...
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	LastSync     string `json:"last_sync,omitempty"`
	LastSyncUnix int64  `json:"last_sync_unix,omitempty"`
	LastError    string `json:"last_error,omitempty"`
	EventCount   int    `json:"event_count"`
}

type UndoEntry struct {
	ID     int
	Action string // save | delete
	Before string // JSON Item
	After  string // JSON Item
}

type DB struct {
	sql     *sql.DB
	dataDir string
	undoPtr int
	undoLog []UndoEntry
}

func newULID() string {
	return ulid.MustNew(ulid.Timestamp(time.Now().UTC()), rand.Reader).String()
}

func defaultDataDir() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "share", "apeplan")
}

func openDB(dir string) (*DB, error) {
	if dir == "" {
		dir = defaultDataDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dir, "apeplan.db")
	sqldb, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	d := &DB{sql: sqldb, dataDir: dir}
	if err := d.migrate(); err != nil {
		_ = sqldb.Close()
		return nil, err
	}
	d.migrateLegacyJSON()
	d.seedIfEmpty()
	d.ArchiveOldDoneTasks(7)
	return d, nil
}

func (d *DB) Close() error { return d.sql.Close() }

func (d *DB) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS items (
	id TEXT PRIMARY KEY,
	parent_id TEXT NOT NULL DEFAULT '',
	type TEXT NOT NULL,
	title TEXT NOT NULL,
	body_md TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'open',
	priority INTEGER NOT NULL DEFAULT 2,
	project TEXT NOT NULL DEFAULT 'Général',
	tags TEXT NOT NULL DEFAULT '',
	start_at TEXT NOT NULL DEFAULT '',
	end_at TEXT NOT NULL DEFAULT '',
	due_date TEXT NOT NULL DEFAULT '',
	all_day INTEGER NOT NULL DEFAULT 0,
	tz TEXT NOT NULL DEFAULT '',
	location TEXT NOT NULL DEFAULT '',
	rrule TEXT NOT NULL DEFAULT '',
	feed_id TEXT NOT NULL DEFAULT '',
	feed_name TEXT NOT NULL DEFAULT '',
	external_uid TEXT NOT NULL DEFAULT '',
	remind_before_min INTEGER NOT NULL DEFAULT 0,
	notified_at TEXT NOT NULL DEFAULT '',
	time_spent_sec INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_items_type ON items(type);
CREATE INDEX IF NOT EXISTS idx_items_due ON items(due_date);
CREATE INDEX IF NOT EXISTS idx_items_start ON items(start_at);
CREATE INDEX IF NOT EXISTS idx_items_feed ON items(feed_id);

CREATE TABLE IF NOT EXISTS links (
	from_id TEXT NOT NULL,
	to_id TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'ref',
	PRIMARY KEY (from_id, to_id, kind)
);

CREATE TABLE IF NOT EXISTS feeds (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	url TEXT NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	color TEXT NOT NULL DEFAULT '#7bc496',
	auth_header TEXT NOT NULL DEFAULT '',
	etag TEXT NOT NULL DEFAULT '',
	last_modified TEXT NOT NULL DEFAULT '',
	last_sync TEXT NOT NULL DEFAULT '',
	last_sync_unix INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	event_count INTEGER NOT NULL DEFAULT 0
);
`
	if _, err := d.sql.Exec(schema); err != nil {
		return err
	}
	// Migrations douces sur DB existante (avant de créer l'index sur parent_id)
	alters := []string{
		`ALTER TABLE items ADD COLUMN parent_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE items ADD COLUMN rrule TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE feeds ADD COLUMN auth_header TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE feeds ADD COLUMN etag TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE feeds ADD COLUMN last_modified TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE feeds ADD COLUMN last_sync_unix INTEGER NOT NULL DEFAULT 0`,
		`CREATE INDEX IF NOT EXISTS idx_items_parent ON items(parent_id)`,
	}
	for _, stmt := range alters {
		_, _ = d.sql.Exec(stmt)
	}
	return nil
}

func (d *DB) migrateLegacyJSON() {
	var cnt int
	_ = d.sql.QueryRow(`SELECT COUNT(*) FROM feeds`).Scan(&cnt)
	if cnt > 0 {
		return
	}
	h, _ := os.UserHomeDir()
	legacy := filepath.Join(h, ".config", "apeplan", "data.json")
	b, err := os.ReadFile(legacy)
	if err != nil {
		return
	}
	var old struct {
		Feeds  []CalFeed `json:"feeds"`
		Events []struct {
			ID, FeedID, FeedName, Title, Date, Start, End, Location string
			AllDay                                                  bool
		} `json:"events"`
	}
	if json.Unmarshal(b, &old) != nil {
		return
	}
	for _, f := range old.Feeds {
		_ = d.UpsertFeed(f)
	}
	for _, ev := range old.Events {
		it := Item{
			ID: newULID(), Type: "event", Title: ev.Title, Status: "open", Priority: 2,
			DueDate: ev.Date, AllDay: ev.AllDay, Location: ev.Location,
			FeedID: ev.FeedID, FeedName: ev.FeedName, ExternalUID: ev.ID,
		}
		if ev.Date != "" && ev.Start != "" {
			if t, err := time.ParseInLocation("2006-01-02 15:04", ev.Date+" "+ev.Start, time.Local); err == nil {
				it.StartAt = t.UTC().Format(time.RFC3339)
			}
		}
		if ev.Date != "" && ev.End != "" {
			if t, err := time.ParseInLocation("2006-01-02 15:04", ev.Date+" "+ev.End, time.Local); err == nil {
				it.EndAt = t.UTC().Format(time.RFC3339)
			}
		}
		_ = d.SaveItem(&it)
	}
}

func (d *DB) seedIfEmpty() {
	var cnt int
	_ = d.sql.QueryRow(`SELECT COUNT(*) FROM items WHERE type='task'`).Scan(&cnt)
	if cnt > 0 {
		return
	}
	today := time.Now().Format("2006-01-02")
	_ = d.SaveItem(&Item{
		Type: "task", Title: "Découvrir ApePlan (Enter sur un jour, ? pour l'aide)",
		Project: "Général", Priority: 2, DueDate: today, Tags: "#apeplan",
	})
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// DataVersion permet au TUI de détecter toute modification externe (CLI / daemon).
func (d *DB) DataVersion() int64 {
	var v int64
	_ = d.sql.QueryRow(`PRAGMA data_version`).Scan(&v)
	return v
}

// IntegrityCheck vérifie la santé SQLite (utilisé par apeplan doctor).
func (d *DB) IntegrityCheck() string {
	var res string
	if err := d.sql.QueryRow(`PRAGMA integrity_check`).Scan(&res); err != nil {
		return "erreur: " + err.Error()
	}
	return res
}

// BackupDaily crée un snapshot SQLite propre (VACUUM INTO) et garde les 7 derniers jours.
func (d *DB) BackupDaily() (string, error) {
	bdir := filepath.Join(d.dataDir, "backups")
	if err := os.MkdirAll(bdir, 0o700); err != nil {
		return "", err
	}
	today := time.Now().Format("2006-01-02")
	dst := filepath.Join(bdir, fmt.Sprintf("apeplan-%s.db", today))
	if _, err := os.Stat(dst); err == nil {
		return dst, nil // déjà sauvegardé aujourd'hui
	}
	if _, err := d.sql.Exec(fmt.Sprintf(`VACUUM INTO '%s'`, strings.ReplaceAll(dst, "'", "''"))); err != nil {
		return "", err
	}
	// Rotation : garder les 7 plus récents
	entries, _ := os.ReadDir(bdir)
	var files []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".db") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	for len(files) > 7 {
		_ = os.Remove(filepath.Join(bdir, files[0]))
		files = files[1:]
	}
	return dst, nil
}

// ArchiveOldDoneTasks archive les tâches terminées de plus de N jours.
func (d *DB) ArchiveOldDoneTasks(days int) {
	cutoff := time.Now().AddDate(0, 0, -days).UTC().Format(time.RFC3339)
	_, _ = d.sql.Exec(`UPDATE items SET status='archived' WHERE type='task' AND status='done' AND updated_at < ?`, cutoff)
}

// --- Undo / Redo multi-niveaux (50 ops) ---

func (d *DB) pushUndo(action string, before, after *Item) {
	var bStr, aStr string
	if before != nil {
		if b, err := json.Marshal(before); err == nil {
			bStr = string(b)
		}
	}
	if after != nil {
		if b, err := json.Marshal(after); err == nil {
			aStr = string(b)
		}
	}
	if d.undoPtr < len(d.undoLog) {
		d.undoLog = d.undoLog[:d.undoPtr]
	}
	d.undoLog = append(d.undoLog, UndoEntry{Action: action, Before: bStr, After: aStr})
	if len(d.undoLog) > 50 {
		d.undoLog = d.undoLog[len(d.undoLog)-50:]
	}
	d.undoPtr = len(d.undoLog)
}

func (d *DB) Undo() (string, bool) {
	if d.undoPtr <= 0 {
		return "", false
	}
	d.undoPtr--
	op := d.undoLog[d.undoPtr]
	if op.Before == "" && op.After != "" {
		var after Item
		if json.Unmarshal([]byte(op.After), &after) == nil {
			_ = d.deleteItemRaw(after.ID)
			return "Annulé : " + after.Title, true
		}
	} else if op.Before != "" {
		var before Item
		if json.Unmarshal([]byte(op.Before), &before) == nil {
			_ = d.saveItemRaw(&before)
			return "Restauré : " + before.Title, true
		}
	}
	return "", false
}

func (d *DB) Redo() (string, bool) {
	if d.undoPtr >= len(d.undoLog) {
		return "", false
	}
	op := d.undoLog[d.undoPtr]
	d.undoPtr++
	if op.Action == "delete" && op.Before != "" {
		var before Item
		if json.Unmarshal([]byte(op.Before), &before) == nil {
			_ = d.deleteItemRaw(before.ID)
			return "Rétabli : suppr " + before.Title, true
		}
	} else if op.After != "" {
		var after Item
		if json.Unmarshal([]byte(op.After), &after) == nil {
			_ = d.saveItemRaw(&after)
			return "Rétabli : " + after.Title, true
		}
	}
	return "", false
}

func (d *DB) SaveItem(it *Item) error {
	var before *Item
	if it.ID != "" {
		if old, err := d.GetItem(it.ID); err == nil {
			before = old
		}
	}
	if err := d.saveItemRaw(it); err != nil {
		return err
	}
	cp := *it
	d.pushUndo("save", before, &cp)
	return nil
}

func (d *DB) saveItemRaw(it *Item) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if it.ID == "" {
		it.ID = newULID()
	}
	if it.Status == "" {
		it.Status = "open"
	}
	if it.Priority == 0 {
		it.Priority = 2
	}
	if it.Project == "" {
		it.Project = "Général"
	}
	if it.CreatedAt == "" {
		it.CreatedAt = now
	}
	it.UpdatedAt = now
	if it.DueDate == "" && it.StartAt != "" {
		if t, err := time.Parse(time.RFC3339, it.StartAt); err == nil {
			it.DueDate = t.In(time.Local).Format("2006-01-02")
		}
	}
	_, err := d.sql.Exec(`
INSERT INTO items (
	id, parent_id, type, title, body_md, status, priority, project, tags,
	start_at, end_at, due_date, all_day, tz, location, rrule,
	feed_id, feed_name, external_uid, remind_before_min, notified_at,
	time_spent_sec, created_at, updated_at
) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
	parent_id=excluded.parent_id, type=excluded.type, title=excluded.title,
	body_md=excluded.body_md, status=excluded.status, priority=excluded.priority,
	project=excluded.project, tags=excluded.tags, start_at=excluded.start_at,
	end_at=excluded.end_at, due_date=excluded.due_date, all_day=excluded.all_day,
	tz=excluded.tz, location=excluded.location, rrule=excluded.rrule,
	feed_id=excluded.feed_id, feed_name=excluded.feed_name,
	external_uid=excluded.external_uid, remind_before_min=excluded.remind_before_min,
	notified_at=excluded.notified_at, time_spent_sec=excluded.time_spent_sec,
	updated_at=excluded.updated_at`,
		it.ID, it.ParentID, it.Type, it.Title, it.BodyMD, it.Status, it.Priority, it.Project, it.Tags,
		it.StartAt, it.EndAt, it.DueDate, boolInt(it.AllDay), it.TZ, it.Location, it.RRule,
		it.FeedID, it.FeedName, it.ExternalUID, it.RemindBeforeMin, it.NotifiedAt,
		it.TimeSpentSec, it.CreatedAt, it.UpdatedAt,
	)
	return err
}

func (d *DB) DeleteItem(id string) error {
	before, _ := d.GetItem(id)
	if err := d.deleteItemRaw(id); err != nil {
		return err
	}
	if before != nil {
		d.pushUndo("delete", before, nil)
	}
	return nil
}

func (d *DB) deleteItemRaw(id string) error {
	_, _ = d.sql.Exec(`DELETE FROM items WHERE parent_id=?`, id)
	_, _ = d.sql.Exec(`DELETE FROM links WHERE from_id=? OR to_id=?`, id, id)
	_, err := d.sql.Exec(`DELETE FROM items WHERE id=?`, id)
	return err
}

const selectItemCols = `SELECT id, parent_id, type, title, body_md, status, priority, project, tags,
	start_at, end_at, due_date, all_day, tz, location, rrule,
	feed_id, feed_name, external_uid, remind_before_min, notified_at,
	time_spent_sec, created_at, updated_at FROM items `

func scanItems(rows *sql.Rows) ([]Item, error) {
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var it Item
		var allDay int
		if err := rows.Scan(
			&it.ID, &it.ParentID, &it.Type, &it.Title, &it.BodyMD, &it.Status, &it.Priority, &it.Project, &it.Tags,
			&it.StartAt, &it.EndAt, &it.DueDate, &allDay, &it.TZ, &it.Location, &it.RRule,
			&it.FeedID, &it.FeedName, &it.ExternalUID, &it.RemindBeforeMin, &it.NotifiedAt,
			&it.TimeSpentSec, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, err
		}
		it.AllDay = allDay == 1
		out = append(out, it)
	}
	return out, nil
}

func (d *DB) GetItem(id string) (*Item, error) {
	rows, err := d.sql.Query(selectItemCols+`WHERE id=?`, id)
	if err != nil {
		return nil, err
	}
	items, err := scanItems(rows)
	if err != nil || len(items) == 0 {
		return nil, fmt.Errorf("introuvable")
	}
	return &items[0], nil
}

func (d *DB) ListItems(where string, args ...any) []Item {
	rows, err := d.sql.Query(selectItemCols+where, args...)
	if err != nil {
		return nil
	}
	items, _ := scanItems(rows)
	return items
}

func (d *DB) Subtasks(parentID string) []Item {
	return d.ListItems(`WHERE parent_id=? ORDER BY status DESC, id ASC`, parentID)
}

func (d *DB) EventsOnDate(date string) []Item {
	return d.ListItems(`WHERE type IN ('event','reminder') AND due_date=? AND (feed_id='' OR feed_id IN (SELECT id FROM feeds WHERE enabled=1)) ORDER BY all_day DESC, start_at ASC`, date)
}

func (d *DB) TasksOnDate(date string) []Item {
	return d.ListItems(`WHERE type='task' AND parent_id='' AND status!='archived' AND due_date=? ORDER BY status DESC, priority ASC, id ASC`, date)
}

func (d *DB) Projects() []string {
	rows, err := d.sql.Query(`SELECT DISTINCT project FROM items WHERE type='task' AND parent_id='' AND status!='archived' ORDER BY project ASC`)
	if err != nil {
		return []string{"Général"}
	}
	defer rows.Close()
	seen := map[string]bool{"Général": true}
	res := []string{"Général"}
	for rows.Next() {
		var p string
		if rows.Scan(&p) == nil && p != "" && !seen[p] {
			seen[p] = true
			res = append(res, p)
		}
	}
	return res
}

func (d *DB) RenameProject(oldName, newName string) error {
	if oldName == "" || newName == "" || oldName == newName {
		return nil
	}
	_, err := d.sql.Exec(`UPDATE items SET project=? WHERE type='task' AND project=?`, newName, oldName)
	return err
}

func (d *DB) DeleteProject(name string) error {
	if name == "" || name == "Général" {
		return nil
	}
	_, err := d.sql.Exec(`UPDATE items SET project='Général' WHERE type='task' AND project=?`, name)
	return err
}

// CompleteTask gère aussi la récurrence intelligente ("after:3d" ou "weekly") !
func (d *DB) ToggleTaskDone(it *Item) string {
	if it.Status == "done" {
		it.Status = "open"
		_ = d.SaveItem(it)
		return "Tâche rouverte"
	}
	it.Status = "done"
	_ = d.SaveItem(it)
	if it.RRule != "" {
		nextDue := nextRecurringTaskDate(it.RRule, it.DueDate, time.Now())
		if nextDue != "" {
			next := *it
			next.ID = newULID()
			next.Status = "open"
			next.DueDate = nextDue
			next.TimeSpentSec = 0
			_ = d.saveItemRaw(&next)
			return "Terminée · prochaine occurrence : " + nextDue
		}
	}
	return "Tâche terminée"
}

func nextRecurringTaskDate(rrule, curDue string, now time.Time) string {
	low := strings.ToLower(strings.TrimSpace(rrule))
	if strings.HasPrefix(low, "after:") {
		spec := strings.TrimPrefix(low, "after:")
		spec = strings.TrimSuffix(spec, "d")
		spec = strings.TrimSuffix(spec, "j")
		var n int
		if _, err := fmt.Sscanf(spec, "%d", &n); err == nil && n > 0 {
			return now.AddDate(0, 0, n).Format("2006-01-02")
		}
	}
	base := now
	if curDue != "" {
		if t, err := time.ParseInLocation("2006-01-02", curDue, time.Local); err == nil {
			base = t
		}
	}
	switch {
	case strings.Contains(low, "daily"):
		return base.AddDate(0, 0, 1).Format("2006-01-02")
	case strings.Contains(low, "weekly"):
		return base.AddDate(0, 0, 7).Format("2006-01-02")
	case strings.Contains(low, "monthly"):
		return base.AddDate(0, 1, 0).Format("2006-01-02")
	}
	return ""
}

// --- Links ---

func (d *DB) AddLink(fromID, toID, kind string) {
	if fromID == "" || toID == "" || fromID == toID {
		return
	}
	if kind == "" {
		kind = "ref"
	}
	_, _ = d.sql.Exec(`INSERT OR IGNORE INTO links(from_id, to_id, kind) VALUES (?,?,?)`, fromID, toID, kind)
}

func (d *DB) Backlinks(itemID string) []Item {
	return d.ListItems(`WHERE id IN (SELECT from_id FROM links WHERE to_id=?) OR id IN (SELECT to_id FROM links WHERE from_id=?) ORDER BY updated_at DESC`, itemID, itemID)
}

// --- Feeds ---

func (d *DB) ListFeeds() []CalFeed {
	rows, err := d.sql.Query(`SELECT id, name, url, enabled, color, auth_header, etag, last_modified, last_sync, last_sync_unix, last_error, event_count FROM feeds ORDER BY name ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []CalFeed
	for rows.Next() {
		var f CalFeed
		var en int
		if rows.Scan(&f.ID, &f.Name, &f.URL, &en, &f.Color, &f.AuthHeader, &f.ETag, &f.LastModified, &f.LastSync, &f.LastSyncUnix, &f.LastError, &f.EventCount) == nil {
			f.Enabled = en == 1
			out = append(out, f)
		}
	}
	return out
}

func (d *DB) FeedColorMap() map[string]string {
	m := map[string]string{}
	for _, f := range d.ListFeeds() {
		m[f.ID] = f.Color
	}
	return m
}

func (d *DB) UpsertFeed(f CalFeed) error {
	if f.ID == "" {
		f.ID = newULID()
	}
	if f.Color == "" {
		f.Color = "#7bc496"
	}
	_, err := d.sql.Exec(`
INSERT INTO feeds(id, name, url, enabled, color, auth_header, etag, last_modified, last_sync, last_sync_unix, last_error, event_count)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
	name=excluded.name, url=excluded.url, enabled=excluded.enabled,
	color=excluded.color, auth_header=excluded.auth_header,
	etag=excluded.etag, last_modified=excluded.last_modified,
	last_sync=excluded.last_sync, last_sync_unix=excluded.last_sync_unix,
	last_error=excluded.last_error, event_count=excluded.event_count`,
		f.ID, f.Name, f.URL, boolInt(f.Enabled), f.Color, f.AuthHeader,
		f.ETag, f.LastModified, f.LastSync, f.LastSyncUnix, f.LastError, f.EventCount,
	)
	return err
}

func (d *DB) DeleteFeed(id string) error {
	_, _ = d.sql.Exec(`DELETE FROM items WHERE feed_id=?`, id)
	_, err := d.sql.Exec(`DELETE FROM feeds WHERE id=?`, id)
	return err
}

// ReplaceFeedEvents remplace proprement les événements d'un flux et retourne les changements détectés (salle / horaire).
func (d *DB) ReplaceFeedEvents(feedID string, incoming []Item) ([]string, error) {
	oldEvents := d.ListItems(`WHERE feed_id=?`, feedID)
	changes := diffFeedEvents(oldEvents, incoming)

	// Déduplication par ExternalUID + DueDate + StartAt
	dedup := make([]Item, 0, len(incoming))
	seen := map[string]bool{}
	for _, it := range incoming {
		key := it.ExternalUID + "|" + it.DueDate + "|" + it.StartAt
		if it.ExternalUID != "" && seen[key] {
			continue
		}
		seen[key] = true
		dedup = append(dedup, it)
	}

	tx, err := d.sql.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM items WHERE feed_id=?`, feedID); err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	stmt, err := tx.Prepare(`
INSERT INTO items (
	id, parent_id, type, title, body_md, status, priority, project, tags,
	start_at, end_at, due_date, all_day, tz, location, rrule,
	feed_id, feed_name, external_uid, remind_before_min, notified_at,
	time_spent_sec, created_at, updated_at
) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	for _, it := range dedup {
		if it.ID == "" {
			it.ID = newULID()
		}
		if _, err := stmt.Exec(
			it.ID, "", "event", it.Title, it.BodyMD, "open", 2, "Agenda", it.Tags,
			it.StartAt, it.EndAt, it.DueDate, boolInt(it.AllDay), it.TZ, it.Location, it.RRule,
			feedID, it.FeedName, it.ExternalUID, it.RemindBeforeMin, "",
			0, now, now,
		); err != nil {
			return nil, err
		}
	}
	return changes, tx.Commit()
}

func diffFeedEvents(oldEvs, newEvs []Item) []string {
	if len(oldEvs) == 0 {
		return nil
	}
	byUID := map[string]Item{}
	for _, e := range oldEvs {
		if e.ExternalUID != "" {
			byUID[e.ExternalUID+"|"+e.DueDate] = e
		}
	}
	var changes []string
	for _, n := range newEvs {
		if n.ExternalUID == "" {
			continue
		}
		if old, ok := byUID[n.ExternalUID+"|"+n.DueDate]; ok {
			if old.Location != n.Location && n.Location != "" {
				changes = append(changes, fmt.Sprintf("Salle modifiée : %s → %s", n.Title, n.Location))
			} else if old.StartAt != n.StartAt {
				changes = append(changes, fmt.Sprintf("Horaire modifié : %s → %s", n.Title, formatEventTime(n)))
			}
		}
	}
	return changes
}

// --- Conflits horaires & Recherche Fuzzy ---

func detectConflicts(evs []Item) map[string]bool {
	conflicts := map[string]bool{}
	type span struct {
		id         string
		start, end time.Time
	}
	var spans []span
	for _, ev := range evs {
		if ev.AllDay || ev.StartAt == "" {
			continue
		}
		st, err := time.Parse(time.RFC3339, ev.StartAt)
		if err != nil {
			continue
		}
		en := st.Add(time.Hour)
		if ev.EndAt != "" {
			if te, err := time.Parse(time.RFC3339, ev.EndAt); err == nil && te.After(st) {
				en = te
			}
		}
		spans = append(spans, span{ev.ID, st, en})
	}
	for i := 0; i < len(spans); i++ {
		for j := i + 1; j < len(spans); j++ {
			if spans[i].start.Before(spans[j].end) && spans[j].start.Before(spans[i].end) {
				conflicts[spans[i].id] = true
				conflicts[spans[j].id] = true
			}
		}
	}
	return conflicts
}

func (d *DB) FuzzySearch(query string, limit int) []Item {
	q := strings.ToLower(strings.TrimSpace(query))
	all := d.ListItems(`WHERE status!='archived' AND parent_id='' ORDER BY updated_at DESC LIMIT 300`)
	if q == "" {
		if len(all) > limit {
			return all[:limit]
		}
		return all
	}
	var out []Item
	for _, it := range all {
		hay := strings.ToLower(it.Title + " " + it.Tags + " " + it.Project + " " + it.DueDate + " " + it.Location)
		if fuzzyMatch(q, hay) {
			out = append(out, it)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

func fuzzyMatch(needle, hay string) bool {
	if strings.Contains(hay, needle) {
		return true
	}
	ni := 0
	nr := []rune(needle)
	for _, r := range hay {
		if ni < len(nr) && r == nr[ni] {
			ni++
		}
	}
	return ni == len(nr)
}

func formatEventTime(ev Item) string {
	if ev.AllDay || ev.StartAt == "" {
		return "journée"
	}
	t, err := time.Parse(time.RFC3339, ev.StartAt)
	if err != nil {
		return "—"
	}
	res := t.In(time.Local).Format("15:04")
	if ev.EndAt != "" {
		if te, err := time.Parse(time.RFC3339, ev.EndAt); err == nil {
			res += "–" + te.In(time.Local).Format("15:04")
		}
	}
	return res
}

func overdueLabel(dueDate string, done bool) string {
	if dueDate == "" || done {
		return ""
	}
	t, err := time.ParseInLocation("2006-01-02", dueDate, time.Local)
	if err != nil {
		return ""
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	diff := int(t.Sub(today).Hours() / 24)
	if diff < 0 {
		return fmt.Sprintf("retard %dj", -diff)
	}
	if diff == 0 {
		return "auj."
	}
	if diff <= 3 {
		return fmt.Sprintf("J-%d", diff)
	}
	return ""
}

func sanitizeText(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r < 0x20 || r == 0x7f {
			b.WriteRune(' ')
		} else {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	runes := []rune(out)
	if len(runes) > 200 {
		out = string(runes[:200])
	}
	return out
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
