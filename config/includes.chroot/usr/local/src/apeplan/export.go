package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strings"
	"time"
)

// exportLocalICS génère un fichier RFC 5545 contenant tous les rendez-vous locaux.
func exportLocalICS(db *DB) string {
	evs := db.ListItems(`WHERE type IN ('event','reminder') AND feed_id='' ORDER BY due_date ASC, start_at ASC`)
	var sb strings.Builder
	sb.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//ApeOS//ApePlan 2.0//FR\r\n")
	for _, ev := range evs {
		sb.WriteString("BEGIN:VEVENT\r\n")
		sb.WriteString("UID:" + ev.ID + "@apeplan\r\n")
		sb.WriteString("SUMMARY:" + ev.Title + "\r\n")
		if ev.Location != "" {
			sb.WriteString("LOCATION:" + ev.Location + "\r\n")
		}
		if ev.AllDay || ev.StartAt == "" {
			d := strings.ReplaceAll(ev.DueDate, "-", "")
			sb.WriteString("DTSTART;VALUE=DATE:" + d + "\r\n")
		} else if st, err := time.Parse(time.RFC3339, ev.StartAt); err == nil {
			sb.WriteString("DTSTART:" + st.UTC().Format("20060102T150405Z") + "\r\n")
			en := st.Add(time.Hour)
			if ev.EndAt != "" {
				if te, err := time.Parse(time.RFC3339, ev.EndAt); err == nil {
					en = te
				}
			}
			sb.WriteString("DTEND:" + en.UTC().Format("20060102T150405Z") + "\r\n")
		}
		if ev.RRule != "" {
			sb.WriteString("RRULE:" + ev.RRule + "\r\n")
		}
		sb.WriteString("END:VEVENT\r\n")
	}
	sb.WriteString("END:VCALENDAR\r\n")
	return sb.String()
}

// exportTodoTxt exporte les tâches au format standard todo.txt.
func exportTodoTxt(db *DB) string {
	tasks := db.ListItems(`WHERE type='task' AND parent_id='' ORDER BY status DESC, priority ASC, due_date ASC`)
	var sb strings.Builder
	for _, t := range tasks {
		if t.Status == "done" {
			sb.WriteString("x ")
		} else {
			prio := "B"
			if t.Priority == 1 {
				prio = "A"
			} else if t.Priority == 3 {
				prio = "C"
			}
			sb.WriteString("(" + prio + ") ")
		}
		sb.WriteString(t.Title)
		if t.Project != "" {
			sb.WriteString(" +" + strings.ReplaceAll(t.Project, " ", "_"))
		}
		if t.DueDate != "" {
			sb.WriteString(" due:" + t.DueDate)
		}
		if t.Tags != "" {
			sb.WriteString(" " + t.Tags)
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// exportTasksMarkdown exporte les tâches en Markdown propre.
func exportTasksMarkdown(db *DB) string {
	var sb strings.Builder
	sb.WriteString("# Tâches ApePlan\n")
	for _, p := range db.Projects() {
		sb.WriteString("\n## " + p + "\n")
		for _, t := range db.ListItems(`WHERE type='task' AND parent_id='' AND project=? ORDER BY status DESC, priority ASC`, p) {
			mark := " "
			if t.Status == "done" {
				mark = "x"
			}
			extra := ""
			if t.DueDate != "" {
				extra += " (" + t.DueDate + ")"
			}
			sb.WriteString(fmt.Sprintf("- [%s] P%d %s%s\n", mark, t.Priority, t.Title, extra))
		}
	}
	return sb.String()
}

// exportTasksCSV écrit les tâches en CSV sur stdout.
func exportTasksCSV(db *DB) error {
	w := csv.NewWriter(os.Stdout)
	_ = w.Write([]string{"id", "status", "priority", "project", "title", "due_date", "tags", "time_spent_min"})
	for _, t := range db.ListItems(`WHERE type='task' AND parent_id='' ORDER BY project, priority`) {
		_ = w.Write([]string{
			t.ID, t.Status, fmt.Sprintf("P%d", t.Priority), t.Project, t.Title, t.DueDate, t.Tags, fmt.Sprintf("%d", t.TimeSpentSec/60),
		})
	}
	w.Flush()
	return w.Error()
}
