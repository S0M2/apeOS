package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func sendDesktopNotification(title, body string) {
	if runtime.GOOS == "darwin" {
		script := fmt.Sprintf(`display notification %q with title %q`, body, title)
		_ = exec.Command("osascript", "-e", script).Run()
		return
	}
	_ = exec.Command("notify-send", "-u", "normal", title, body).Run()
}

// sendReminderWithSnooze utilise dunstify (si présent sous Linux) pour proposer "Snooze 10 min".
func sendReminderWithSnooze(db *DB, it Item, body string) {
	if runtime.GOOS == "linux" {
		if _, err := exec.LookPath("dunstify"); err == nil {
			go func(item Item, msg string) {
				out, err := exec.Command("dunstify", "-u", "normal", "-A", "snooze,Snooze 10 min", "ApePlan", msg).Output()
				if err == nil && strings.TrimSpace(string(out)) == "snooze" {
					item.NotifiedAt = ""
					item.RemindBeforeMin = 0
					item.StartAt = time.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339)
					_ = db.saveItemRaw(&item)
				}
			}(it, body)
			return
		}
	}
	sendDesktopNotification("ApePlan", body)
}

func copyToClipboard(text string) bool {
	if runtime.GOOS == "darwin" {
		cmd := exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(text)
		return cmd.Run() == nil
	}
	cmd := exec.Command("xclip", "-i", "-selection", "clipboard")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run() == nil
}

// runDaemon : rappels (30s) + résumé matinal + synchro .ics (30m) + notifs changement salle/horaire + backup quotidien.
func runDaemon(db *DB, cfg AppConfig) {
	fmt.Println("==> [apeplan daemon] Démarré (rappels 30s · sync .ics 30m · backup quotidien)")
	lastSync := time.Time{}
	lastMorningDate := ""
	lastBackupDate := ""

	for {
		now := time.Now()
		today := now.Format("2006-01-02")
		tomorrow := now.AddDate(0, 0, 1).Format("2006-01-02")

		// 1. Résumé matinal automatique (ex: 08:00)
		if cfg.MorningSummary != "" && lastMorningDate != today && now.Format("15:04") == cfg.MorningSummary {
			evs := db.EventsOnDate(today)
			tds := db.TasksOnDate(today)
			openTasks := 0
			for _, t := range tds {
				if t.Status != "done" {
					openTasks++
				}
			}
			sendDesktopNotification("ApePlan — Bonjour", fmt.Sprintf("%d événement(s) et %d tâche(s) aujourd'hui.", len(evs), openTasks))
			lastMorningDate = today
		}

		// 2. Rappels événements à venir
		nowUTC := now.UTC()
		candidates := db.ListItems(`WHERE type IN ('event','reminder') AND status='open' AND notified_at='' AND start_at!='' AND due_date IN (?,?)`, today, tomorrow)
		for _, it := range candidates {
			st, err := time.Parse(time.RFC3339, it.StartAt)
			if err != nil {
				continue
			}
			lead := time.Duration(it.RemindBeforeMin) * time.Minute
			if lead == 0 && it.Type == "event" {
				lead = time.Duration(cfg.DefaultRemindMin) * time.Minute
			}
			triggerAt := st.Add(-lead)
			if !nowUTC.Before(triggerAt) && nowUTC.Before(st.Add(10*time.Minute)) {
				body := fmt.Sprintf("%s · %s", st.In(time.Local).Format("15:04"), it.Title)
				if it.Location != "" {
					body += " (" + it.Location + ")"
				}
				it.NotifiedAt = nowUTC.Format(time.RFC3339)
				_ = db.saveItemRaw(&it)
				sendReminderWithSnooze(db, it, body)
			}
		}

		// 3. Synchro périodique des flux .ics + alertes changements salle/horaire
		if time.Since(lastSync) >= 30*time.Minute {
			for _, f := range db.ListFeeds() {
				if !f.Enabled {
					continue
				}
				res, err := fetchAndParseFeed(f)
				if err != nil {
					f.LastError = err.Error()
					_ = db.UpsertFeed(f)
					continue
				}
				if !res.NotModified {
					changes, _ := db.ReplaceFeedEvents(f.ID, res.Events)
					for _, ch := range changes {
						sendDesktopNotification("ApePlan — "+f.Name, ch)
					}
					f.EventCount = len(res.Events)
					f.ETag = res.ETag
					f.LastModified = res.LastModified
				}
				f.LastSync = now.Format("15:04")
				f.LastSyncUnix = now.Unix()
				f.LastError = ""
				_ = db.UpsertFeed(f)
			}
			lastSync = time.Now()
		}

		// 4. Backup quotidien SQLite
		if lastBackupDate != today {
			_, _ = db.BackupDaily()
			db.ArchiveOldDoneTasks(7)
			lastBackupDate = today
		}

		time.Sleep(30 * time.Second)
	}
}

func installSystemdUserUnit() error {
	h, _ := os.UserHomeDir()
	dir := filepath.Join(h, ".config", "systemd", "user")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	exe, _ := os.Executable()
	unit := fmt.Sprintf(`[Unit]
Description=ApePlan Reminder & Calendar Sync Daemon
After=network-online.target

[Service]
ExecStart=%s daemon
Restart=on-failure
RestartSec=10

[Install]
WantedBy=default.target
`, exe)
	p := filepath.Join(dir, "apeplan.service")
	if err := os.WriteFile(p, []byte(unit), 0o644); err != nil {
		return err
	}
	fmt.Println("Service systemd --user créé :", p)
	fmt.Println("Active-le avec : systemctl --user enable --now apeplan.service")
	return nil
}
