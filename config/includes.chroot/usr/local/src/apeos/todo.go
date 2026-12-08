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
	fmt.Print(aAltOn + aHideCur)
	defer func() {
		fmt.Print(aShowCur + aReset + aAltOff)
		setRawMode(false)
	}()

	st := loadTodos()
	focusRight := true
	projIdx := 0
	itemIdx := 0
	filter := ""
	status := "Prêt"

	for {
		w, h := termSize()
		if projIdx >= len(st.Projects) {
			projIdx = len(st.Projects) - 1
		}
		if projIdx < 0 {
			projIdx = 0
		}
		curProj := &st.Projects[projIdx]
		sortTodoItems(curProj.Items)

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

		doneAll, totalAll := 0, 0
		for _, p := range st.Projects {
			d, t := projectProgress(p)
			doneAll += d
			totalAll += t
		}
		curDone, curTotal := projectProgress(*curProj)

		// Layout responsive plein écran
		leftW := w * 28 / 100
		if leftW < 26 {
			leftW = 26
		}
		if leftW > 36 {
			leftW = 36
		}
		rightW := w - leftW - 3 // 1 marge gauche, 1 gap milieu, 1 marge droite
		if rightW < 30 {
			rightW = 30
		}
		panelH := h - 4 // top bar (1) + spacer (1) + status (1) + keybar (1)
		if panelH < 8 {
			panelH = 8
		}
		bodyH := panelH - 2

		// Contenu panneau gauche (Projets)
		leftInner := leftW - 4
		leftLines := make([]string, 0, bodyH)
		for i, p := range st.Projects {
			d, t := projectProgress(p)
			cnt := fmt.Sprintf("%d/%d", d, t)
			nameW := leftInner - len(cnt) - 3
			if nameW < 6 {
				nameW = 6
			}
			label := fmt.Sprintf(" %-*s %s ", nameW, truncateStr(p.Name, nameW), cnt)
			if i == projIdx {
				if !focusRight {
					leftLines = append(leftLines, bgOrange+fgDark+aBold+label+aReset)
				} else {
					leftLines = append(leftLines, bgSel+fgCream+aBold+label+aReset)
				}
			} else {
				leftLines = append(leftLines, fgTaupe+label+aReset)
			}
		}
		for len(leftLines) < bodyH-2 {
			leftLines = append(leftLines, "")
		}
		leftLines = append(leftLines, fgBorder+strings.Repeat("─", leftInner)+aReset)
		leftLines = append(leftLines, renderProgressBar(curDone, curTotal, leftInner-7))

		// Contenu panneau droit (Tâches) avec scroll auto
		rightInner := rightW - 4
		rightLines := make([]string, 0, bodyH)
		today := time.Now().Format("2006-01-02")
		if len(visible) == 0 {
			rightLines = append(rightLines, "")
			rightLines = append(rightLines, "  "+fgTaupe+"Aucune tâche dans ce projet."+aReset)
			rightLines = append(rightLines, "  "+fgTaupe+"Appuie sur "+fgOrange+aBold+"[a]"+aReset+fgTaupe+" pour créer ta première tâche."+aReset)
		} else {
			start := 0
			if itemIdx >= bodyH {
				start = itemIdx - bodyH + 1
			}
			for row := start; row < len(visible) && len(rightLines) < bodyH; row++ {
				it := curProj.Items[visible[row]]
				check := fgOrange + "○" + aReset
				txtCol := fgCream
				if it.Done {
					check = fgSage + "●" + aReset
					txtCol = fgTaupe
				}
				meta := ""
				if it.Due != "" {
					dueCol := fgPeach
					if !it.Done && it.Due < today {
						dueCol = fgRed + aBold
					}
					meta += "  " + dueCol + "󰃭 " + it.Due + aReset
				}
				if it.Tags != "" {
					meta += "  " + fgMauve + it.Tags + aReset
				}
				maxTxt := rightInner - 14 - visWidth(meta)
				if maxTxt < 12 {
					maxTxt = 12
				}
				line := fmt.Sprintf("%s  %s  %s%s%s%s", check, priorityBadge(it.Priority), txtCol, truncateStr(it.Text, maxTxt), aReset, meta)
				if focusRight && row == itemIdx {
					rightLines = append(rightLines, bgSel+padRight(" ▸ "+line, rightInner)+aReset)
				} else {
					rightLines = append(rightLines, "   "+line)
				}
			}
		}

		// Assemblage de la frame complète dans un seul buffer (zéro clignotement)
		var frame strings.Builder
		frame.WriteString(aHome)

		rightTop := fmt.Sprintf("%s%d/%d%s  %s", fgTaupe, doneAll, totalAll, aReset+bgVelvet, renderProgressBar(doneAll, totalAll, 10))
		subtitle := curProj.Name
		if filter != "" {
			subtitle += "  " + fgOrange + "[filtre: " + filter + "]" + aReset + bgVelvet
		}
		frame.WriteString(renderTopBar("APEOS TODO", subtitle, rightTop, w) + "\n\n")

		leftBox := drawBox(fmt.Sprintf("Projets (%d)", len(st.Projects)), leftLines, leftW, panelH, !focusRight)
		rightBox := drawBox(fmt.Sprintf("Tâches · %s (%d/%d)", curProj.Name, curDone, curTotal), rightLines, rightW, panelH, focusRight)
		for _, row := range joinHorizontal(leftBox, rightBox, 1) {
			frame.WriteString(" " + row + "\n")
		}

		// Ligne de statut + barre de raccourcis épinglée en bas
		statusLine := fmt.Sprintf(" %s●%s %s%s%s", fgSage, aReset, fgTaupe, status, aReset)
		frame.WriteString(padRight(statusLine, w) + "\n")
		frame.WriteString(renderKeyBar([][2]string{
			{"Tab", "Panneau"}, {"a", "Ajouter"}, {"Space", "Cocher"},
			{"e", "Éditer"}, {"u", "Priorité"}, {"s", "Date"},
			{"d", "Suppr"}, {"/", "Filtrer"}, {"q", "Quitter"},
		}, w))
		frame.WriteString(aClrEnd)
		fmt.Print(frame.String())

		k := readKey()
		switch k {
		case "q", "ESC":
			if filter != "" && k == "ESC" {
				filter = ""
				status = "Filtre effacé"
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
				status = "Statut mis à jour"
			}
		case "a":
			if !focusRight {
				name := sanitizeTodoText(promptInBar("Nouveau projet", "", w, h))
				if name != "" {
					st.Projects = append(st.Projects, TodoProject{Name: name})
					projIdx = len(st.Projects) - 1
					itemIdx = 0
					saveTodos(st)
					status = "Projet créé : " + name
				}
			} else {
				text := sanitizeTodoText(promptInBar("Nouvelle tâche", "", w, h))
				if text != "" {
					tags := sanitizeTodoText(promptInBar("Tags (#cyber #dev, optionnel)", "", w, h))
					it := TodoItem{ID: st.NextID, Text: text, Priority: 2, Tags: tags}
					st.NextID++
					curProj.Items = append(curProj.Items, it)
					saveTodos(st)
					status = "Tâche ajoutée"
				}
			}
		case "e":
			if !focusRight {
				name := sanitizeTodoText(promptInBar("Renommer le projet", curProj.Name, w, h))
				if name != "" {
					curProj.Name = name
					saveTodos(st)
					status = "Projet renommé"
				}
			} else if len(visible) > 0 {
				idx := visible[itemIdx]
				curProj.Items[idx].Text = sanitizeTodoText(promptInBar("Modifier la tâche", curProj.Items[idx].Text, w, h))
				curProj.Items[idx].Tags = sanitizeTodoText(promptInBar("Tags", curProj.Items[idx].Tags, w, h))
				saveTodos(st)
				status = "Tâche modifiée"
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
				due := strings.TrimSpace(promptInBar("Échéance YYYY-MM-DD ('-' pour effacer)", curDue, w, h))
				if due == "-" {
					curProj.Items[idx].Due = ""
				} else if due != "" {
					curProj.Items[idx].Due = due
				}
				saveTodos(st)
				status = "Échéance mise à jour"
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
					status = "Impossible de supprimer le dernier projet"
				}
			} else if len(visible) > 0 {
				idx := visible[itemIdx]
				curProj.Items = append(curProj.Items[:idx], curProj.Items[idx+1:]...)
				saveTodos(st)
				status = "Tâche supprimée"
			}
		case "/":
			f := promptInBar("Filtrer ('-' pour effacer)", filter, w, h)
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
