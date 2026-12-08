package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestNormalizeICSURL(t *testing.T) {
	if got := normalizeICSURL("webcal://example.com/cal.ics"); got != "https://example.com/cal.ics" {
		t.Fatalf("unexpected url: %q", got)
	}
}

func TestParseICSRRuleMultiDayAndDiff(t *testing.T) {
	sample := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:ev-rec",
		"DTSTART;TZID=Europe/Paris:20261209T093000",
		"DTEND;TZID=Europe/Paris:20261209T110000",
		"RRULE:FREQ=WEEKLY;COUNT=3",
		"SUMMARY:Cours Sécurité\\, TP",
		"  Réseau",
		"LOCATION:Salle B12",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:ev-multi",
		"DTSTART;VALUE=DATE:20261224",
		"DTEND;VALUE=DATE:20261227",
		"SUMMARY:Vacances",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\r\n")

	evs := parseICS(sample, "feed-1", "Fac")
	if len(evs) != 6 { // 3 weekly + 3 multi-day
		t.Fatalf("expected 6 expanded events, got %d", len(evs))
	}
	if evs[0].Title != "Cours Sécurité, TP Réseau" || evs[0].Location != "Salle B12" {
		t.Fatalf("unexpected event 0: %+v", evs[0])
	}

	// Test diff changement de salle
	evs2 := append([]Item{}, evs...)
	evs2[0].Location = "IE-320"
	changes := diffFeedEvents(evs, evs2)
	if len(changes) == 0 || !strings.Contains(changes[0], "IE-320") {
		t.Fatalf("expected room change detection, got %v", changes)
	}
}

func TestConflictsUndoSubtasksBackupExportAndViews(t *testing.T) {
	dir := t.TempDir()
	db, err := openDB(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Conflits horaires
	st1 := time.Date(2026, 12, 9, 10, 0, 0, 0, time.Local)
	ev1 := &Item{Type: "event", Title: "Cours A", DueDate: "2026-12-09", StartAt: st1.UTC().Format(time.RFC3339), EndAt: st1.Add(time.Hour).UTC().Format(time.RFC3339)}
	ev2 := &Item{Type: "event", Title: "Cours B", DueDate: "2026-12-09", StartAt: st1.Add(30 * time.Minute).UTC().Format(time.RFC3339), EndAt: st1.Add(90 * time.Minute).UTC().Format(time.RFC3339)}
	_ = db.SaveItem(ev1)
	_ = db.SaveItem(ev2)
	conf := detectConflicts(db.EventsOnDate("2026-12-09"))
	if !conf[ev1.ID] || !conf[ev2.ID] {
		t.Fatalf("expected conflict between overlapping events")
	}

	// Sous-tâches + Undo/Redo
	td := &Item{Type: "task", Title: "TP Forensics", DueDate: "2026-12-09", Priority: 1, RRule: "after:3d"}
	_ = db.SaveItem(td)
	sub := &Item{ParentID: td.ID, Type: "task", Title: "Analyser PCAP"}
	_ = db.SaveItem(sub)
	if len(db.Subtasks(td.ID)) != 1 {
		t.Fatalf("expected 1 subtask")
	}
	_ = db.DeleteItem(sub.ID)
	if _, ok := db.Undo(); !ok {
		t.Fatalf("expected undo to succeed")
	}
	if _, ok := db.Redo(); !ok {
		t.Fatalf("expected redo to succeed")
	}

	// Export .ics & todo.txt
	if !strings.Contains(exportLocalICS(db), "BEGIN:VCALENDAR") {
		t.Fatalf("invalid ics export")
	}
	if !strings.Contains(exportTodoTxt(db), "TP Forensics") {
		t.Fatalf("invalid todo.txt export")
	}

	// Backup SQLite VACUUM INTO
	bpath, err := db.BackupDaily()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(bpath); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}

	// Rendu large (7j), étroit (3j), mois, tâches et modales
	m := newTUIModel(db, defaultConfig())
	for _, w := range []int{120, 80} {
		m.width, m.height = w, 32
		m.tab = 0
		m.weekView = true
		if !strings.Contains(m.View(), "APEPLAN") {
			t.Fatalf("week view failed at width %d", w)
		}
		m.weekView = false
		if !strings.Contains(m.View(), "APEPLAN") {
			t.Fatalf("month view failed at width %d", w)
		}
		m.tab = 1
		if !strings.Contains(m.View(), "APEPLAN") {
			t.Fatalf("tasks view failed at width %d", w)
		}
	}
}

func FuzzParseICS(f *testing.F) {
	f.Add("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nDTSTART:20261209T100000Z\r\nSUMMARY:Test\r\nEND:VEVENT\r\nEND:VCALENDAR")
	f.Add("BEGIN:VEVENT\nDTSTART:bad\nRRULE:FREQ=DAILY;INTERVAL=0\nEND:VEVENT")
	f.Add("")
	f.Fuzz(func(t *testing.T, raw string) {
		_ = parseICS(raw, "f1", "test")
	})
}

func FuzzParseQuickCapture(f *testing.F) {
	f.Add("demain 14h dentiste #santé")
	f.Add("dans 3j rendre TP !1 #ecole")
	f.Add("25/12 99h99 \x00\xff test")
	f.Add("")
	ref := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)
	f.Fuzz(func(t *testing.T, raw string) {
		it := parseQuickCapture(raw, ref)
		if strings.ContainsAny(it.Title, "\r\n") {
			t.Fatalf("newline leaked into title: %q", it.Title)
		}
	})
}
