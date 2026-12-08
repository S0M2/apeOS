package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func flagValue(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func stripFlags(args []string) []string {
	var out []string
	skipNext := false
	for _, a := range args {
		if skipNext {
			skipNext = false
			continue
		}
		if a == "--type" || a == "--format" {
			skipNext = true
			continue
		}
		if !strings.HasPrefix(a, "--") {
			out = append(out, a)
		}
	}
	return out
}

func printJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func main() {
	cfg := loadConfig()
	db, err := openDB("")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Erreur DB:", err)
		os.Exit(1)
	}
	defer db.Close()

	if len(os.Args) > 1 {
		cmd := os.Args[1]
		args := os.Args[2:]
		asJSON := hasFlag(args, "--json")
		clean := stripFlags(args)

		switch cmd {
		case "add", "capture":
			raw := strings.Join(clean, " ")
			if raw == "" {
				fmt.Fprintln(os.Stderr, "Usage: apeplan add \"demain 14h dentiste #santé\" [--json]")
				os.Exit(1)
			}
			it := parseQuickCapture(raw, time.Now())
			if it.Type == "inbox" || it.Type == "note" {
				it.Type = "task"
			}
			if err := db.SaveItem(&it); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if asJSON {
				printJSON(it)
				return
			}
			fmt.Printf("[%s] %s (%s)\n", it.Type, it.Title, it.DueDate)
			return

		case "rofi-capture":
			c := exec.Command("rofi", "-dmenu", "-p", "ApePlan", "-theme-str", "window { width: 42%; } listview { lines: 0; }")
			out, err := c.Output()
			if err != nil {
				return
			}
			raw := strings.TrimSpace(string(out))
			if raw == "" {
				return
			}
			it := parseQuickCapture(raw, time.Now())
			if it.Type == "inbox" || it.Type == "note" {
				it.Type = "task"
			}
			_ = db.SaveItem(&it)
			sendDesktopNotification("ApePlan", fmt.Sprintf("Ajouté [%s] : %s", it.Type, it.Title))
			return

		case "list", "ls":
			t := flagValue(args, "--type")
			var items []Item
			if t != "" {
				items = db.ListItems(`WHERE type=? AND status!='archived' ORDER BY due_date ASC, priority ASC`, t)
			} else {
				items = db.ListItems(`WHERE status!='archived' AND parent_id='' ORDER BY due_date ASC, priority ASC`)
			}
			if asJSON {
				printJSON(items)
				return
			}
			for _, it := range items {
				fmt.Printf("%s  %-6s  %-10s  %s\n", it.ID[:8], it.Type, it.DueDate, it.Title)
			}
			return

		case "done":
			if len(clean) < 1 {
				fmt.Fprintln(os.Stderr, "Usage: apeplan done <id-ou-prefixe>")
				os.Exit(1)
			}
			items := db.ListItems(`WHERE id LIKE ? LIMIT 1`, clean[0]+"%")
			if len(items) == 0 {
				fmt.Fprintln(os.Stderr, "Item introuvable")
				os.Exit(1)
			}
			msg := db.ToggleTaskDone(&items[0])
			if asJSON {
				printJSON(items[0])
				return
			}
			fmt.Println(msg)
			return

		case "del", "rm":
			if len(clean) < 1 {
				fmt.Fprintln(os.Stderr, "Usage: apeplan del <id-ou-prefixe>")
				os.Exit(1)
			}
			items := db.ListItems(`WHERE id LIKE ? LIMIT 1`, clean[0]+"%")
			if len(items) == 0 {
				fmt.Fprintln(os.Stderr, "Item introuvable")
				os.Exit(1)
			}
			_ = db.DeleteItem(items[0].ID)
			if asJSON {
				printJSON(map[string]string{"deleted": items[0].ID})
				return
			}
			fmt.Println("Supprimé :", items[0].Title)
			return

		case "today":
			today := time.Now().Format("2006-01-02")
			evs := db.EventsOnDate(today)
			tds := db.TasksOnDate(today)
			if asJSON {
				printJSON(map[string]any{"date": today, "events": evs, "tasks": tds})
				return
			}
			fmt.Printf("Aujourd'hui (%s)\n", today)
			for _, ev := range evs {
				fmt.Printf("  ┃ %-11s %s\n", formatEventTime(ev), ev.Title)
			}
			for _, td := range tds {
				mark := "[ ]"
				if td.Status == "done" {
					mark = "[✓]"
				}
				fmt.Printf("  %s P%d %s\n", mark, td.Priority, td.Title)
			}
			return

		case "next":
			now := time.Now().UTC()
			today := now.In(time.Local).Format("2006-01-02")
			evs := db.ListItems(`WHERE type IN ('event','reminder') AND status='open' AND start_at>=? AND due_date>=? AND (feed_id='' OR feed_id IN (SELECT id FROM feeds WHERE enabled=1)) ORDER BY start_at ASC LIMIT 1`, now.Format(time.RFC3339), today)
			if len(evs) == 0 {
				if asJSON {
					printJSON(map[string]any{"next": nil})
				}
				return
			}
			ev := evs[0]
			st, _ := time.Parse(time.RFC3339, ev.StartAt)
			mins := int(time.Until(st).Minutes())
			if asJSON {
				printJSON(map[string]any{"event": ev, "in_minutes": mins})
				return
			}
			if hasFlag(args, "--polybar") {
				if mins <= 120 {
					fmt.Printf("󰃭 %s %s (%dm)\n", st.In(time.Local).Format("15:04"), truncateStr(ev.Title, 24), mins)
				}
				return
			}
			if mins < 60 {
				fmt.Printf("Dans %d min : %s\n", mins, ev.Title)
			} else {
				fmt.Printf("%s : %s\n", st.In(time.Local).Format("15:04"), ev.Title)
			}
			return

		case "import":
			if len(clean) < 1 {
				fmt.Fprintln(os.Stderr, "Usage: apeplan import <fichier.ics>")
				os.Exit(1)
			}
			data, err := os.ReadFile(clean[0])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			evs := parseICS(string(data), "", "")
			for i := range evs {
				_ = db.SaveItem(&evs[i])
			}
			fmt.Printf("Importé %d événement(s) depuis %s\n", len(evs), clean[0])
			return

		case "export":
			switch {
			case hasFlag(args, "--todotxt"):
				fmt.Print(exportTodoTxt(db))
			case hasFlag(args, "--csv"):
				_ = exportTasksCSV(db)
			case hasFlag(args, "--md"):
				fmt.Print(exportTasksMarkdown(db))
			default:
				fmt.Print(exportLocalICS(db))
			}
			return

		case "sync":
			type resRow struct {
				Feed        string   `json:"feed"`
				Events      int      `json:"events"`
				NotModified bool     `json:"not_modified,omitempty"`
				Changes     []string `json:"changes,omitempty"`
				Error       string   `json:"error,omitempty"`
			}
			var results []resRow
			for _, f := range db.ListFeeds() {
				if !f.Enabled {
					continue
				}
				res, err := fetchAndParseFeed(f)
				if err != nil {
					f.LastError = err.Error()
					_ = db.UpsertFeed(f)
					results = append(results, resRow{Feed: f.Name, Error: err.Error()})
					continue
				}
				var changes []string
				if !res.NotModified {
					changes, _ = db.ReplaceFeedEvents(f.ID, res.Events)
					f.EventCount = len(res.Events)
					f.ETag = res.ETag
					f.LastModified = res.LastModified
				}
				f.LastSync = time.Now().Format("15:04")
				f.LastSyncUnix = time.Now().Unix()
				f.LastError = ""
				_ = db.UpsertFeed(f)
				results = append(results, resRow{Feed: f.Name, Events: f.EventCount, NotModified: res.NotModified, Changes: changes})
			}
			if asJSON {
				printJSON(results)
				return
			}
			for _, r := range results {
				if r.Error != "" {
					fmt.Printf("[ERR] %s: %s\n", r.Feed, r.Error)
				} else if r.NotModified {
					fmt.Printf("[304] %s: inchangé (%d événements)\n", r.Feed, r.Events)
				} else {
					fmt.Printf("[OK]  %s: %d événements\n", r.Feed, r.Events)
				}
			}
			return

		case "backup":
			dst, err := db.BackupDaily()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println("Backup SQLite :", dst)
			return

		case "doctor":
			fmt.Println("=== ApePlan Doctor ===")
			fmt.Println("SQLite integrity :", db.IntegrityCheck())
			fmt.Println("Config           :", configPath())
			fmt.Println("Base de données  :", db.dataDir)
			feeds := db.ListFeeds()
			fmt.Printf("Abonnements .ics : %d\n", len(feeds))
			for _, f := range feeds {
				st := "OK"
				if f.LastError != "" {
					st = "ERR: " + f.LastError
				}
				fmt.Printf("  - %-16s (%d évén.) [%s]\n", f.Name, f.EventCount, st)
			}
			return

		case "daemon":
			runDaemon(db, cfg)
			return

		case "daemon-install":
			if err := installSystemdUserUnit(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
	}

	p := tea.NewProgram(newTUIModel(db, cfg), tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
