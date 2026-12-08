package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type TodoItem struct {
	ID       int    `json:"id"`
	Text     string `json:"text"`
	Done     bool   `json:"done"`
	Priority int    `json:"priority"` // 1=haute, 2=normale, 3=basse
	Due      string `json:"due,omitempty"`
	Tags     string `json:"tags,omitempty"`
}

type TodoProject struct {
	Name  string     `json:"name"`
	Items []TodoItem `json:"items"`
}

type TodoStore struct {
	NextID   int           `json:"next_id"`
	Projects []TodoProject `json:"projects"`
}

func todoPath() string { return homePath(".config", "apeos", "todos.json") }

func defaultTodoStore() TodoStore {
	return TodoStore{
		NextID: 3,
		Projects: []TodoProject{
			{
				Name: "Général",
				Items: []TodoItem{
					{ID: 1, Text: "Découvrir ApeOS (Super+A / Super+F1)", Priority: 2, Tags: "#apeos"},
				},
			},
			{Name: "CyberSec", Items: []TodoItem{}},
			{Name: "Dev", Items: []TodoItem{}},
		},
	}
}

func loadTodos() TodoStore {
	b, err := os.ReadFile(todoPath())
	if err != nil {
		return defaultTodoStore()
	}
	var st TodoStore
	if err := json.Unmarshal(b, &st); err != nil || len(st.Projects) == 0 {
		return defaultTodoStore()
	}
	if st.NextID < 1 {
		maxID := 0
		for _, p := range st.Projects {
			for _, it := range p.Items {
				if it.ID > maxID {
					maxID = it.ID
				}
			}
		}
		st.NextID = maxID + 1
	}
	return st
}

func saveTodos(st TodoStore) {
	p := todoPath()
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(p, b, 0o600)
}

func sanitizeTodoText(s string) string {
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

func projectProgress(p TodoProject) (done, total int) {
	total = len(p.Items)
	for _, it := range p.Items {
		if it.Done {
			done++
		}
	}
	return
}

func priorityBadge(prio int) string {
	switch prio {
	case 1:
		return fgRed + aBold + "● P1" + aReset
	case 3:
		return fgTaupe + "● P3" + aReset
	default:
		return fgOrange + "● P2" + aReset
	}
}

func sortTodoItems(items []TodoItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Done != items[j].Done {
			return !items[i].Done
		}
		pi, pj := items[i].Priority, items[j].Priority
		if pi == 0 {
			pi = 2
		}
		if pj == 0 {
			pj = 2
		}
		if pi != pj {
			return pi < pj
		}
		return items[i].ID < items[j].ID
	})
}

func cmdTodo(args []string) {
	if len(args) == 0 {
		runTodoTUI()
		return
	}
	st := loadTodos()
	switch args[0] {
	case "list", "ls":
		for _, p := range st.Projects {
			done, total := projectProgress(p)
			fmt.Printf("\n%s%s [%d/%d]%s\n", fgMauve+aBold, p.Name, done, total, aReset)
			if len(p.Items) == 0 {
				fmt.Printf("  %s(vide)%s\n", fgTaupe, aReset)
				continue
			}
			sortTodoItems(p.Items)
			for _, it := range p.Items {
				mark := "[ ]"
				col := fgCream
				if it.Done {
					mark = "[✓]"
					col = fgTaupe
				}
				extra := ""
				if it.Due != "" {
					extra += " " + fgPeach + "(" + it.Due + ")" + aReset
				}
				if it.Tags != "" {
					extra += " " + fgSage + it.Tags + aReset
				}
				fmt.Printf("  %s#%-3d%s %s %s %s%s%s%s\n", fgTaupe, it.ID, aReset, priorityBadge(it.Priority), mark, col, it.Text, aReset, extra)
			}
		}
	case "add":
		if len(args) < 2 {
			fmt.Println("Usage: apeos todo add <texte> [projet]")
			return
		}
		text := sanitizeTodoText(strings.Join(args[1:], " "))
		if text == "" {
			return
		}
		it := TodoItem{ID: st.NextID, Text: text, Priority: 2}
		st.NextID++
		st.Projects[0].Items = append(st.Projects[0].Items, it)
		saveTodos(st)
		fmt.Printf("Ajouté #%d dans %s : %s\n", it.ID, st.Projects[0].Name, it.Text)
	case "done", "toggle":
		if len(args) < 2 {
			fmt.Println("Usage: apeos todo done <id>")
			return
		}
		id, err := strconv.Atoi(args[1])
		if err != nil {
			fmt.Println("ID invalide")
			return
		}
		for pi := range st.Projects {
			for ii := range st.Projects[pi].Items {
				if st.Projects[pi].Items[ii].ID == id {
					st.Projects[pi].Items[ii].Done = !st.Projects[pi].Items[ii].Done
					saveTodos(st)
					fmt.Printf("Tâche #%d mise à jour.\n", id)
					return
				}
			}
		}
		fmt.Printf("Tâche #%d introuvable.\n", id)
	case "del", "rm":
		if len(args) < 2 {
			fmt.Println("Usage: apeos todo del <id>")
			return
		}
		id, err := strconv.Atoi(args[1])
		if err != nil {
			fmt.Println("ID invalide")
			return
		}
		for pi := range st.Projects {
			items := st.Projects[pi].Items
			for ii, it := range items {
				if it.ID == id {
					st.Projects[pi].Items = append(items[:ii], items[ii+1:]...)
					saveTodos(st)
					fmt.Printf("Tâche #%d supprimée.\n", id)
					return
				}
			}
		}
		fmt.Printf("Tâche #%d introuvable.\n", id)
	default:
		runTodoTUI()
	}
}

func runTodoTUI() {
	setRawMode(true)
	fmt.Print(aHideCur)
	defer func() {
		fmt.Print(aShowCur + aReset + aClear)
		setRawMode(false)
	}()

	st := loadTodos()
	focusRight := true // false = projets (gauche), true = tâches (droite)
	projIdx := 0
	itemIdx := 0
	filter := ""
	status := "Tab/←→ Panneau • [a] Ajouter • [Space] Cocher • [u] Priorité • [s] Date • [d] Suppr • [/] Filtrer • [q] Quitter"

	for {
		if projIdx >= len(st.Projects) {
			projIdx = len(st.Projects) - 1
		}
		if projIdx < 0 {
			projIdx = 0
		}
		curProj := &st.Projects[projIdx]
		sortTodoItems(curProj.Items)

		// Liste filtrée des indices d'items
		visible := make([]int, 0, len(curProj.Items))
		lowFilter := strings.ToLower(filter)
		for i, it := range curProj.Items {
			if lowFilter == "" ||
				strings.Contains(strings.ToLower(it.Text), lowFilter) ||
				strings.Contains(strings.ToLower(it.Tags), lowFilter) {
				visible = append(visible, i)
			}
		}
		if itemIdx >= len(visible) {
			itemIdx = len(visible) - 1
		}
		if itemIdx < 0 {
			itemIdx = 0
		}

		fmt.Print(aClear)
		doneAll, totalAll := 0, 0
		for _, p := range st.Projects {
			d, t := projectProgress(p)
			doneAll += d
			totalAll += t
		}
		fmt.Printf("  %s APEOS TODO %s  %s%s%s  %s(%d/%d terminées)%s",
			bgMauve+fgDark+aBold, aReset,
			fgPeach+aBold, curProj.Name, aReset,
			fgTaupe, doneAll, totalAll, aReset)
		if filter != "" {
			fmt.Printf("  %s[filtre: %s]%s", fgOrange, filter, aReset)
		}
		fmt.Printf("\n  %s%s%s\n", fgMauve, strings.Repeat("─", 78), aReset)

		// Rendu 2 colonnes (Projets à gauche | Tâches à droite) comme dooit
		leftTitle := fgTaupe + fmt.Sprintf("%-20s", " PROJETS") + aReset
		rightTitle := fgTaupe + "TÂCHES — " + curProj.Name + aReset
		if !focusRight {
			leftTitle = fgOrange + aBold + fmt.Sprintf("%-20s", " ▸ PROJETS") + aReset
		} else {
			rightTitle = fgOrange + aBold + "▸ TÂCHES — " + curProj.Name + aReset
		}
		fmt.Printf("  %s %s│%s %s\n", leftTitle, fgTaupe, aReset, rightTitle)
		fmt.Printf("  %s%s┼%s%s\n", fgTaupe, strings.Repeat("─", 21), strings.Repeat("─", 56), aReset)

		maxRows := len(st.Projects)
		if len(visible) > maxRows {
			maxRows = len(visible)
		}
		if maxRows < 10 {
			maxRows = 10
		}
		if maxRows > 18 {
			maxRows = 18
		}

		today := time.Now().Format("2006-01-02")
		for row := 0; row < maxRows; row++ {
			// Colonne gauche : Projets (largeur fixe 20 colonnes visibles)
			leftCell := strings.Repeat(" ", 20)
			if row < len(st.Projects) {
				p := st.Projects[row]
				d, t := projectProgress(p)
				label := fmt.Sprintf("%-12s %2d/%-2d", truncateStr(p.Name, 12), d, t)
				if row == projIdx {
					if !focusRight {
						leftCell = bgOrange + fgDark + aBold + " " + label + " " + aReset
					} else {
						leftCell = bgSel + fgCream + aBold + " " + label + " " + aReset
					}
				} else {
					leftCell = fgTaupe + " " + label + " " + aReset
				}
			}

			// Colonne droite : Tâches
			rightCell := ""
			if row == 0 && len(visible) == 0 {
				rightCell = fgTaupe + "  (aucune tâche — appuie sur [a] pour en ajouter)" + aReset
			} else if row < len(visible) {
				it := curProj.Items[visible[row]]
				check := fgOrange + "[ ]" + aReset
				txtCol := fgCream
				if it.Done {
					check = fgSage + "[✓]" + aReset
					txtCol = fgTaupe
				}
				meta := ""
				if it.Due != "" {
					dueCol := fgPeach
					if !it.Done && it.Due < today {
						dueCol = fgRed + aBold
					}
					meta += " " + dueCol + "󰃭 " + it.Due + aReset
				}
				if it.Tags != "" {
					meta += " " + fgMauve + it.Tags + aReset
				}
				line := fmt.Sprintf("%s %s %s%s%s%s", check, priorityBadge(it.Priority), txtCol, truncateStr(it.Text, 38), aReset, meta)
				if focusRight && row == itemIdx {
					rightCell = bgSel + " ▸ " + line + " " + aReset
				} else {
					rightCell = "   " + line
				}
			}

			fmt.Printf("  %s %s│%s %s\n", leftCell, fgTaupe, aReset, rightCell)
		}

		fmt.Printf("\n  %s%s%s\n", fgMauve, strings.Repeat("─", 78), aReset)
		fmt.Printf("  %s%s%s\n", fgTaupe, status, aReset)

		k := readKey()
		switch k {
		case "q", "ESC":
			if filter != "" && k == "ESC" {
				filter = ""
				status = "Filtre effacé."
				continue
			}
			return
		case "TAB":
			focusRight = !focusRight
		case "LEFT", "h":
			focusRight = false
		case "RIGHT", "l":
			focusRight = true
		case "UP", "k":
			if !focusRight {
				if projIdx > 0 {
					projIdx--
					itemIdx = 0
				}
			} else if itemIdx > 0 {
				itemIdx--
			}
		case "DOWN", "j":
			if !focusRight {
				if projIdx < len(st.Projects)-1 {
					projIdx++
					itemIdx = 0
				}
			} else if itemIdx < len(visible)-1 {
				itemIdx++
			}
		case " ", "x", "ENTER":
			if !focusRight {
				focusRight = true
			} else if len(visible) > 0 {
				idx := visible[itemIdx]
				curProj.Items[idx].Done = !curProj.Items[idx].Done
				saveTodos(st)
				status = "Statut mis à jour."
			}
		case "a":
			if !focusRight {
				name := sanitizeTodoText(promptLine("Nouveau projet", ""))
				if name != "" {
					st.Projects = append(st.Projects, TodoProject{Name: name})
					projIdx = len(st.Projects) - 1
					itemIdx = 0
					saveTodos(st)
					status = "Projet créé : " + name
				}
			} else {
				text := sanitizeTodoText(promptLine("Nouvelle tâche", ""))
				if text != "" {
					tags := sanitizeTodoText(promptLine("Tags (ex: #cyber #dev, optionnel)", ""))
					it := TodoItem{ID: st.NextID, Text: text, Priority: 2, Tags: tags}
					st.NextID++
					curProj.Items = append(curProj.Items, it)
					saveTodos(st)
					status = "Tâche ajoutée."
				}
			}
		case "e":
			if !focusRight {
				name := sanitizeTodoText(promptLine("Renommer le projet", curProj.Name))
				if name != "" {
					curProj.Name = name
					saveTodos(st)
					status = "Projet renommé."
				}
			} else if len(visible) > 0 {
				idx := visible[itemIdx]
				curProj.Items[idx].Text = sanitizeTodoText(promptLine("Modifier la tâche", curProj.Items[idx].Text))
				curProj.Items[idx].Tags = sanitizeTodoText(promptLine("Tags", curProj.Items[idx].Tags))
				saveTodos(st)
				status = "Tâche modifiée."
			}
		case "u":
			if focusRight && len(visible) > 0 {
				idx := visible[itemIdx]
				p := curProj.Items[idx].Priority
				if p <= 1 {
					p = 2
				} else if p == 2 {
					p = 3
				} else {
					p = 1
				}
				curProj.Items[idx].Priority = p
				saveTodos(st)
				status = fmt.Sprintf("Priorité → P%d", p)
			}
		case "s":
			if focusRight && len(visible) > 0 {
				idx := visible[itemIdx]
				curDue := curProj.Items[idx].Due
				if curDue == "" {
					curDue = today
				}
				due := strings.TrimSpace(promptLine("Échéance YYYY-MM-DD (vide ou '-' pour effacer)", curDue))
				if due == "-" {
					curProj.Items[idx].Due = ""
				} else if due != "" {
					curProj.Items[idx].Due = due
				}
				saveTodos(st)
				status = "Échéance mise à jour."
			}
		case "d":
			if !focusRight {
				if len(st.Projects) > 1 {
					removed := st.Projects[projIdx].Name
					st.Projects = append(st.Projects[:projIdx], st.Projects[projIdx+1:]...)
					if projIdx >= len(st.Projects) {
						projIdx = len(st.Projects) - 1
					}
					saveTodos(st)
					status = "Projet supprimé : " + removed
				} else {
					status = "Impossible de supprimer le dernier projet."
				}
			} else if len(visible) > 0 {
				idx := visible[itemIdx]
				curProj.Items = append(curProj.Items[:idx], curProj.Items[idx+1:]...)
				saveTodos(st)
				status = "Tâche supprimée."
			}
		case "/":
			f := promptLine("Filtrer les tâches (vide pour tout afficher)", filter)
			if f == "-" {
				filter = ""
			} else {
				filter = f
			}
			itemIdx = 0
		}
	}
}

func truncateStr(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}
