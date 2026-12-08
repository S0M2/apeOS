package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	db, err := openDB("")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Erreur DB:", err)
		os.Exit(1)
	}
	defer db.Close()

	if len(os.Args) > 1 {
		asJSON := len(os.Args) > 2 && os.Args[2] == "--json"
		switch os.Args[1] {
		case "sync":
			totalAdded := 0
			for _, f := range db.ListFeeds() {
				res, err := fetchFeed(f)
				if err != nil {
					f.LastError = err.Error()
					_ = db.UpsertFeed(f)
					if !asJSON {
						fmt.Printf("[ERR] %s: %v\n", f.Name, err)
					}
					continue
				}
				added := 0
				if !res.NotModified {
					added = db.UpsertArticles(f, res.Articles)
					f.ETag = res.ETag
					f.LastModified = res.LastModified
				}
				f.LastSync = time.Now().Format("15:04")
				f.LastError = ""
				_ = db.UpsertFeed(f)
				totalAdded += added
				if !asJSON {
					fmt.Printf("[OK]  %-16s +%d articles\n", f.Name, added)
				}
			}
			if asJSON {
				b, _ := json.Marshal(map[string]int{"added": totalAdded, "unread": db.TotalUnread()})
				fmt.Println(string(b))
			}
			return

		case "unread":
			n := db.TotalUnread()
			if asJSON {
				fmt.Printf(`{"unread":%d}`+"\n", n)
				return
			}
			if n > 0 {
				fmt.Printf("󰑫 %d\n", n)
			}
			return

		case "import":
			if len(os.Args) < 3 {
				fmt.Fprintln(os.Stderr, "Usage: apefeed import <fichier.opml>")
				os.Exit(1)
			}
			data, err := os.ReadFile(os.Args[2])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			feeds := parseOPML(data)
			for _, f := range feeds {
				_ = db.UpsertFeed(f)
			}
			fmt.Printf("Importé %d flux depuis %s\n", len(feeds), os.Args[2])
			return

		case "export":
			fmt.Print(exportOPML(db.ListFeeds()))
			return
		}
	}

	p := tea.NewProgram(newModel(db), tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
