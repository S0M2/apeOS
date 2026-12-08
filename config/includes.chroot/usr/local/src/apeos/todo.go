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

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
		NextID: 2,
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

// extractInlineTags sépare "Ma tâche #cyber #dev" en ("Ma tâche", "#cyber #dev").
func extractInlineTags(raw string) (string, string) {
	words := strings.Fields(raw)
	var textParts, tagParts []string
	for _, w := range words {
		if strings.HasPrefix(w, "#") && len(w) > 1 {
			tagParts = append(tagParts, w)
		} else {
			textParts = append(textParts, w)
		}
	}
	return sanitizeTodoText(strings.Join(textParts, " ")), sanitizeTodoText(strings.Join(tagParts, " "))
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

func priorityLabel(prio int) string {
	switch prio {
	case 1:
		return sDanger.Render("P1")
	case 3:
		return sMuted.Render("P3")
	default:
		return sAccent.Render("P2")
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

// --- CLI ---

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
			fmt.Printf("\n%s %s\n", sIdentity.Render(p.Name), sMuted.Render(fmt.Sprintf("[%d/%d]", done, total)))
			if len(p.Items) == 0 {
				fmt.Println("  " + sMuted.Render("(vide)"))
				continue
			}
			sortTodoItems(p.Items)
			for _, it := range p.Items {
				mark := sAccent.Render("○")
				txt := sText.Render(it.Text)
				if it.Done {
					mark = sSuccess.Render("●")
					txt = sMuted.Render(it.Text)
				}
				extra := ""
				if it.Due != "" {
					extra += " " + sPeach.Render(it.Due)
				}
				if it.Tags != "" {
					extra += " " + sIdentity.Render(it.Tags)
				}
				fmt.Printf("  %s %s %s %s%s\n", sMuted.Render(fmt.Sprintf("#%-3d", it.ID)), priorityLabel(it.Priority), mark, txt, extra)
			}
		}
	case "add":
		if len(args) < 2 {
			fmt.Println("Usage: apeos todo add <texte> [#tags]")
			return
		}
		text, tags := extractInlineTags(strings.Join(args[1:], " "))
		if text == "" {
			return
		}
		it := TodoItem{ID: st.NextID, Text: text, Priority: 2, Tags: tags}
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

// --- Bubble Tea TUI ---

type todoInputMode int

const (
	inputNone todoInputMode = iota
	inputNewProject
	inputRenameProject
	inputNewTask
	inputEditTask
	inputDueDate
	inputFilter
)

type todoModel struct {
	store      TodoStore
	width      int
	height     int
	focusRight bool
	projIdx    int
	itemIdx    int
	filter     string
	status     string
	mode       todoInputMode
	input      textinput.Model
	inputTitle string
}

func newTodoModel() todoModel {
	return todoModel{
		store:      loadTodos(),
		width:      100,
		height:     30,
		focusRight: true,
		status:     "Prêt",
	}
}

func (m todoModel) Init() tea.Cmd { return nil }

func (m todoModel) visibleItems() []int {
	if m.projIdx < 0 || m.projIdx >= len(m.store.Projects) {
		return nil
	}
	cur := &m.store.Projects[m.projIdx]
	sortTodoItems(cur.Items)
	low := strings.ToLower(m.filter)
	out := make([]int, 0, len(cur.Items))
	for i, it := range cur.Items {
		if low == "" ||
			strings.Contains(strings.ToLower(it.Text), low) ||
			strings.Contains(strings.ToLower(it.Tags), low) {
			out = append(out, i)
		}
	}
	return out
}

func (m *todoModel) clamp() {
	if len(m.store.Projects) == 0 {
		m.store = defaultTodoStore()
	}
	if m.projIdx >= len(m.store.Projects) {
		m.projIdx = len(m.store.Projects) - 1
	}
	if m.projIdx < 0 {
		m.projIdx = 0
	}
	vis := m.visibleItems()
	if m.itemIdx >= len(vis) {
		m.itemIdx = len(vis) - 1
	}
	if m.itemIdx < 0 {
		m.itemIdx = 0
	}
}

func (m todoModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.MouseMsg:
		if m.mode != inputNone {
			return m, nil
		}
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			if m.focusRight && m.itemIdx > 0 {
				m.itemIdx--
			} else if !m.focusRight && m.projIdx > 0 {
				m.projIdx--
				m.itemIdx = 0
			}
		case tea.MouseButtonWheelDown:
			vis := m.visibleItems()
			if m.focusRight && m.itemIdx < len(vis)-1 {
				m.itemIdx++
			} else if !m.focusRight && m.projIdx < len(m.store.Projects)-1 {
				m.projIdx++
				m.itemIdx = 0
			}
		}
		return m, nil

	case tea.KeyMsg:
		// Mode saisie modale actif
		if m.mode != inputNone {
			switch msg.String() {
			case "esc":
				m.mode = inputNone
				m.status = "Annulé"
				return m, nil
			case "enter":
				val := strings.TrimSpace(m.input.Value())
				cur := &m.store.Projects[m.projIdx]
				vis := m.visibleItems()
				switch m.mode {
				case inputNewProject:
					if name := sanitizeTodoText(val); name != "" {
						m.store.Projects = append(m.store.Projects, TodoProject{Name: name})
						m.projIdx = len(m.store.Projects) - 1
						m.itemIdx = 0
						saveTodos(m.store)
						m.status = "Projet créé"
					}
				case inputRenameProject:
					if name := sanitizeTodoText(val); name != "" {
						cur.Name = name
						saveTodos(m.store)
						m.status = "Projet renommé"
					}
				case inputNewTask:
					text, tags := extractInlineTags(val)
					if text != "" {
						cur.Items = append(cur.Items, TodoItem{
							ID:       m.store.NextID,
							Text:     text,
							Priority: 2,
							Tags:     tags,
						})
						m.store.NextID++
						saveTodos(m.store)
						m.status = "Tâche ajoutée"
					}
				case inputEditTask:
					if len(vis) > 0 && m.itemIdx < len(vis) {
						text, tags := extractInlineTags(val)
						if text != "" {
							idx := vis[m.itemIdx]
							cur.Items[idx].Text = text
							cur.Items[idx].Tags = tags
							saveTodos(m.store)
							m.status = "Tâche modifiée"
						}
					}
				case inputDueDate:
					if len(vis) > 0 && m.itemIdx < len(vis) {
						idx := vis[m.itemIdx]
						if val == "" || val == "-" {
							cur.Items[idx].Due = ""
						} else {
							cur.Items[idx].Due = val
						}
						saveTodos(m.store)
						m.status = "Échéance mise à jour"
					}
				case inputFilter:
					m.filter = val
					m.itemIdx = 0
					if val == "" {
						m.status = "Filtre effacé"
					} else {
						m.status = "Filtre : " + val
					}
				}
				m.mode = inputNone
				m.clamp()
				return m, nil
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}

		// Navigation normale
		vis := m.visibleItems()
		cur := &m.store.Projects[m.projIdx]

		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "esc":
			if m.filter != "" {
				m.filter = ""
				m.itemIdx = 0
				m.status = "Filtre effacé"
				return m, nil
			}
			return m, tea.Quit
		case "tab":
			m.focusRight = !m.focusRight
		case "left", "h":
			m.focusRight = false
		case "right", "l":
			m.focusRight = true
		case "up", "k":
			if !m.focusRight {
				if m.projIdx > 0 {
					m.projIdx--
					m.itemIdx = 0
				}
			} else if m.itemIdx > 0 {
				m.itemIdx--
			}
		case "down", "j":
			if !m.focusRight {
				if m.projIdx < len(m.store.Projects)-1 {
					m.projIdx++
					m.itemIdx = 0
				}
			} else if m.itemIdx < len(vis)-1 {
				m.itemIdx++
			}
		case " ", "x", "enter":
			if !m.focusRight {
				m.focusRight = true
			} else if len(vis) > 0 {
				idx := vis[m.itemIdx]
				cur.Items[idx].Done = !cur.Items[idx].Done
				saveTodos(m.store)
				m.status = "Statut mis à jour"
			}
		case "a":
			if !m.focusRight {
				m.mode = inputNewProject
				m.inputTitle = "Nouveau projet"
				m.input = newTextInput("ex: Homelab, Audit, Cours...", "")
			} else {
				m.mode = inputNewTask
				m.inputTitle = "Nouvelle tâche (ajoute #tag si besoin)"
				m.input = newTextInput("ex: Configurer WireGuard #cyber", "")
			}
			return m, textinput.Blink
		case "e":
			if !m.focusRight {
				m.mode = inputRenameProject
				m.inputTitle = "Renommer le projet"
				m.input = newTextInput("Nom du projet", cur.Name)
				return m, textinput.Blink
			} else if len(vis) > 0 {
				it := cur.Items[vis[m.itemIdx]]
				full := it.Text
				if it.Tags != "" {
					full += " " + it.Tags
				}
				m.mode = inputEditTask
				m.inputTitle = "Modifier la tâche"
				m.input = newTextInput("Tâche #tag", full)
				return m, textinput.Blink
			}
		case "u":
			if m.focusRight && len(vis) > 0 {
				idx := vis[m.itemIdx]
				p := cur.Items[idx].Priority
				if p <= 1 {
					p = 2
				} else if p == 2 {
					p = 3
				} else {
					p = 1
				}
				cur.Items[idx].Priority = p
				saveTodos(m.store)
				m.status = fmt.Sprintf("Priorité P%d", p)
			}
		case "s":
			if m.focusRight && len(vis) > 0 {
				it := cur.Items[vis[m.itemIdx]]
				def := it.Due
				if def == "" {
					def = time.Now().Format("2006-01-02")
				}
				m.mode = inputDueDate
				m.inputTitle = "Échéance (YYYY-MM-DD, vide pour effacer)"
				m.input = newTextInput("YYYY-MM-DD", def)
				return m, textinput.Blink
			}
		case "d":
			if !m.focusRight {
				if len(m.store.Projects) > 1 {
					m.store.Projects = append(m.store.Projects[:m.projIdx], m.store.Projects[m.projIdx+1:]...)
					m.clamp()
					saveTodos(m.store)
					m.status = "Projet supprimé"
				} else {
					m.status = "Dernier projet conservé"
				}
			} else if len(vis) > 0 {
				idx := vis[m.itemIdx]
				cur.Items = append(cur.Items[:idx], cur.Items[idx+1:]...)
				m.clamp()
				saveTodos(m.store)
				m.status = "Tâche supprimée"
			}
		case "/":
			m.mode = inputFilter
			m.inputTitle = "Filtrer les tâches (vide pour tout afficher)"
			m.input = newTextInput("mot-clé ou #tag", m.filter)
			return m, textinput.Blink
		}
	}
	m.clamp()
	return m, nil
}

func (m todoModel) View() string {
	w, h := m.width, m.height
	if w < 50 {
		w = 50
	}
	if h < 14 {
		h = 14
	}
	if m.mode != inputNone {
		modal := renderInputModal(m.inputTitle, m.input, w)
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, modal)
	}

	cur := m.store.Projects[m.projIdx]
	vis := m.visibleItems()
	doneAll, totalAll := 0, 0
	for _, p := range m.store.Projects {
		d, t := projectProgress(p)
		doneAll += d
		totalAll += t
	}
	curDone, curTotal := projectProgress(cur)

	// Header
	sub := cur.Name
	if m.filter != "" {
		sub += "  " + sAccent.Render("/"+m.filter)
	}
	header := renderHeaderBar("APEOS TODO", sub, renderProgress(doneAll, totalAll, 10), w-2)

	// Dimensions des 2 panneaux
	leftW := w * 27 / 100
	if leftW < 24 {
		leftW = 24
	}
	if leftW > 34 {
		leftW = 34
	}
	rightW := w - leftW - 3
	panelH := h - 4
	bodyH := panelH - 4 // bordures + titre + séparateur

	// Panneau gauche : Projets
	leftInner := leftW - 4
	lTitle := sTitleInactive.Render(fmt.Sprintf("Projets (%d)", len(m.store.Projects)))
	if !m.focusRight {
		lTitle = sTitleActive.Render(fmt.Sprintf("Projets (%d)", len(m.store.Projects)))
	}
	var lRows []string
	lRows = append(lRows, lTitle, sRule.Render(strings.Repeat("─", leftInner)))
	for i, p := range m.store.Projects {
		d, t := projectProgress(p)
		cnt := fmt.Sprintf("%d/%d", d, t)
		nameW := leftInner - len(cnt) - 3
		if nameW < 6 {
			nameW = 6
		}
		row := fmt.Sprintf(" %-*s %s ", nameW, truncateStr(p.Name, nameW), cnt)
		if i == m.projIdx {
			if !m.focusRight {
				lRows = append(lRows, sSelectedAccent.Width(leftInner).Render(row))
			} else {
				lRows = append(lRows, sSelectedRow.Width(leftInner).Render(row))
			}
		} else {
			lRows = append(lRows, sMuted.Render(row))
		}
	}
	for len(lRows) < panelH-4 {
		lRows = append(lRows, "")
	}
	lRows = append(lRows, sRule.Render(strings.Repeat("─", leftInner)))
	lRows = append(lRows, renderProgress(curDone, curTotal, leftInner-6))
	leftPane := panelStyle(leftW, panelH, !m.focusRight).Render(strings.Join(lRows, "\n"))

	// Panneau droit : Tâches
	rightInner := rightW - 4
	rTitleText := fmt.Sprintf("Tâches · %s (%d/%d)", cur.Name, curDone, curTotal)
	rTitle := sTitleInactive.Render(rTitleText)
	if m.focusRight {
		rTitle = sTitleActive.Render(rTitleText)
	}
	var rRows []string
	rRows = append(rRows, rTitle, sRule.Render(strings.Repeat("─", rightInner)))

	today := time.Now().Format("2006-01-02")
	if len(vis) == 0 {
		rRows = append(rRows, "", sMuted.Render("  Aucune tâche — appuie sur ")+sAccent.Render("a")+sMuted.Render(" pour en créer une."))
	} else {
		start := 0
		if m.itemIdx >= bodyH && bodyH > 0 {
			start = m.itemIdx - bodyH + 1
		}
		for row := start; row < len(vis) && len(rRows) < panelH-2; row++ {
			it := cur.Items[vis[row]]
			mark := sAccent.Render("○")
			txtStyle := sText
			if it.Done {
				mark = sSuccess.Render("●")
				txtStyle = sMuted
			}
			meta := ""
			if it.Due != "" {
				ds := sPeach
				if !it.Done && it.Due < today {
					ds = sDanger
				}
				meta += "  " + ds.Render(it.Due)
			}
			if it.Tags != "" {
				meta += "  " + sIdentity.Render(it.Tags)
			}
			maxTxt := rightInner - 12 - lipgloss.Width(meta)
			if maxTxt < 12 {
				maxTxt = 12
			}
			content := fmt.Sprintf("%s  %s  %s%s", mark, priorityLabel(it.Priority), txtStyle.Render(truncateStr(it.Text, maxTxt)), meta)
			if m.focusRight && row == m.itemIdx {
				rRows = append(rRows, sSelectedRow.Width(rightInner).Render(" ▸ "+content))
			} else {
				rRows = append(rRows, "   "+content)
			}
		}
	}
	rightPane := panelStyle(rightW, panelH, m.focusRight).Render(strings.Join(rRows, "\n"))

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
	footer := renderFooterBar([][2]string{
		{"tab", "panneau"}, {"a", "ajouter"}, {"space", "cocher"},
		{"e", "éditer"}, {"u", "priorité"}, {"s", "date"},
		{"d", "suppr"}, {"/", "filtrer"}, {"q", "quitter"},
	}, m.status, w-2)

	return lipgloss.NewStyle().Padding(0, 1).Render(header + "\n" + body + "\n" + footer)
}

func runTodoTUI() {
	p := tea.NewProgram(newTodoModel(), tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, _ = p.Run()
}
