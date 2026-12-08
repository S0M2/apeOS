package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var frMonths = [...]string{
	"", "Janvier", "Février", "Mars", "Avril", "Mai", "Juin",
	"Juillet", "Août", "Septembre", "Octobre", "Novembre", "Décembre",
}

var frDaysShort = [...]string{"Dim", "Lun", "Mar", "Mer", "Jeu", "Ven", "Sam"}
var frWeekdays = [...]string{"Dimanche", "Lundi", "Mardi", "Mercredi", "Jeudi", "Vendredi", "Samedi"}

var feedPalette = []string{"#7bc496", "#be7ef2", "#ff7a3d", "#f5a97f", "#7bc4c4"}

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

type syncFeedMsg struct {
	feedID string
	res    FeedFetchResult
	err    error
}

func syncFeedCmd(feed CalFeed) tea.Cmd {
	return func() tea.Msg {
		res, err := fetchAndParseFeed(feed)
		return syncFeedMsg{feedID: feed.ID, res: res, err: err}
	}
}

type overlayMode int

const (
	ovNone overlayMode = iota
	ovDay
	ovAddEvent
	ovEditEvent
	ovAddDayTask
	ovAddTask
	ovEditTask
	ovAddSubtask
	ovAddProject
	ovRenameProject
	ovSearch
	ovFeeds
	ovFeedName
	ovFeedURL
	ovHelp
)

type tuiModel struct {
	db  *DB
	cfg AppConfig

	width  int
	height int
	tab    int // 0=Agenda, 1=Tâches

	// Agenda
	weekView    bool
	selDate     time.Time
	dayIdx      int
	returnToDay bool
	editEventID string
	weekScroll  int

	// Tâches
	todoRight   bool
	projIdx     int
	taskIdx     int
	hideDone    bool
	sortMode    int // 0=priorité, 1=échéance, 2=A-Z
	expandedID  string
	subParentID string

	// Abonnements .ics (modale [f])
	feedIdx int
	syncing int
	spin    spinner.Model

	// Modale active
	ov        overlayMode
	ovTitle   string
	input     textinput.Model
	searchIdx int
	pendingNm string

	// Vim gg & multi-fenêtre SQLite
	lastKey     string
	lastDataVer int64
	status      string
}

func newTUIModel(db *DB, cfg AppConfig) tuiModel {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = sAccent

	enabledFeeds := 0
	for _, f := range db.ListFeeds() {
		if f.Enabled {
			enabledFeeds++
		}
	}
	return tuiModel{
		db:          db,
		cfg:         cfg,
		width:       118,
		height:      34,
		tab:         0,
		weekView:    cfg.DefaultView != "month",
		selDate:     today,
		todoRight:   true,
		hideDone:    cfg.HideDone,
		syncing:     enabledFeeds,
		spin:        sp,
		lastDataVer: db.DataVersion(),
		status:      "? aide",
	}
}

func (m tuiModel) Init() tea.Cmd {
	cmds := []tea.Cmd{tickCmd(), m.spin.Tick}
	for _, f := range m.db.ListFeeds() {
		if f.Enabled {
			cmds = append(cmds, syncFeedCmd(f))
		}
	}
	return tea.Batch(cmds...)
}

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case tickMsg:
		// Rechargement temps réel si CLI ou daemon a modifié SQLite
		if v := m.db.DataVersion(); v != m.lastDataVer {
			m.lastDataVer = v
		}
		return m, tickCmd()

	case syncFeedMsg:
		if m.syncing > 0 {
			m.syncing--
		}
		for _, f := range m.db.ListFeeds() {
			if f.ID == msg.feedID {
				if msg.err != nil {
					f.LastError = msg.err.Error()
					m.status = fmt.Sprintf("Hors-ligne (%s) : cache conservé", f.Name)
				} else {
					if !msg.res.NotModified {
						changes, _ := m.db.ReplaceFeedEvents(f.ID, msg.res.Events)
						for _, ch := range changes {
							sendDesktopNotification("ApePlan — "+f.Name, ch)
						}
						f.EventCount = len(msg.res.Events)
						f.ETag = msg.res.ETag
						f.LastModified = msg.res.LastModified
						m.status = fmt.Sprintf("%s synchronisé (%d)", f.Name, f.EventCount)
					} else {
						m.status = fmt.Sprintf("%s à jour (cache 304)", f.Name)
					}
					f.LastSync = time.Now().Format("15:04")
					f.LastSyncUnix = time.Now().Unix()
					f.LastError = ""
				}
				_ = m.db.UpsertFeed(f)
				break
			}
		}
		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		if m.ov != ovNone {
			return m.handleOverlay(msg)
		}

		ks := msg.String()
		// Vim gg
		if ks == "g" && m.lastKey == "g" {
			m.lastKey = ""
			m.jumpTop()
			return m, nil
		}
		m.lastKey = ks

		switch ks {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "G":
			m.jumpBottom()
			return m, nil
		case "1", "2":
			m.tab = int(ks[0] - '1')
			return m, nil
		case "?":
			m.ov = ovHelp
			return m, nil
		case "ctrl+p", "/":
			m.ov = ovSearch
			m.ovTitle = "Rechercher"
			m.input = newTextInput("mot-clé, #tag, salle ou date...", "")
			m.searchIdx = 0
			return m, textinput.Blink
		case "f":
			m.ov = ovFeeds
			m.feedIdx = 0
			return m, nil
		case "ctrl+z":
			if msgTxt, ok := m.db.Undo(); ok {
				m.status = msgTxt
			} else {
				m.status = "Rien à annuler"
			}
			return m, nil
		case "ctrl+y":
			if msgTxt, ok := m.db.Redo(); ok {
				m.status = msgTxt
			} else {
				m.status = "Rien à rétablir"
			}
			return m, nil
		}

		switch m.tab {
		case 0:
			return m.handleAgenda(msg)
		case 1:
			return m.handleTasks(msg)
		}
	}
	return m, nil
}

func (m *tuiModel) jumpTop() {
	if m.tab == 1 {
		if m.todoRight {
			m.taskIdx = 0
		} else {
			m.projIdx = 0
		}
	} else {
		m.weekScroll = 0
	}
}

func (m *tuiModel) jumpBottom() {
	if m.tab == 1 {
		if m.todoRight {
			tasks := m.currentTasks()
			if len(tasks) > 0 {
				m.taskIdx = len(tasks) - 1
			}
		} else {
			projs := m.db.Projects()
			if len(projs) > 0 {
				m.projIdx = len(projs) - 1
			}
		}
	}
}

func (m tuiModel) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.ov != ovNone {
		return m, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if m.tab == 0 && m.weekScroll > 0 {
			m.weekScroll--
		} else if m.tab == 1 && m.todoRight && m.taskIdx > 0 {
			m.taskIdx--
		}
	case tea.MouseButtonWheelDown:
		if m.tab == 0 {
			m.weekScroll++
		} else if m.tab == 1 && m.todoRight {
			if tasks := m.currentTasks(); m.taskIdx < len(tasks)-1 {
				m.taskIdx++
			}
		}
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		// Clic sur les onglets ligne 0
		if msg.Y == 0 {
			if msg.X >= 10 && msg.X <= 22 {
				m.tab = 0
			} else if msg.X > 22 && msg.X <= 36 {
				m.tab = 1
			}
			return m, nil
		}
		// Clic sur une colonne de la Vue Semaine -> sélectionne ce jour
		if m.tab == 0 && m.weekView && msg.Y >= 2 && msg.Y < m.height-2 {
			numCols := 7
			startDay := m.weekStartDay()
			if m.width < 94 {
				numCols = 3
				startDay = m.selDate.AddDate(0, 0, -1)
			}
			colW := (m.width - 2) / numCols
			if colW > 0 {
				idx := (msg.X - 1) / colW
				if idx >= 0 && idx < numCols {
					clicked := startDay.AddDate(0, 0, idx)
					if clicked.Format("2006-01-02") == m.selDate.Format("2006-01-02") {
						m.ov = ovDay
						m.dayIdx = 0
					} else {
						m.selDate = clicked
					}
				}
			}
		}
		// Clic dans l'onglet Tâches
		if m.tab == 1 && msg.Y >= 4 && msg.Y < m.height-2 {
			if msg.X < 28 {
				m.todoRight = false
				pIdx := msg.Y - 4
				if projs := m.db.Projects(); pIdx >= 0 && pIdx < len(projs) {
					m.projIdx = pIdx
					m.taskIdx = 0
				}
			} else {
				m.todoRight = true
				tIdx := msg.Y - 5
				if tasks := m.currentTasks(); tIdx >= 0 && tIdx < len(tasks) {
					m.taskIdx = tIdx
				}
			}
		}
	}
	return m, nil
}

func (m tuiModel) weekStartDay() time.Time {
	offset := (int(m.selDate.Weekday()) + 6) % 7
	if m.cfg.WeekStart == "sunday" {
		offset = int(m.selDate.Weekday())
	}
	return m.selDate.AddDate(0, 0, -offset)
}

func (m tuiModel) handleOverlay(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.ov == ovHelp {
		m.ov = ovNone
		return m, nil
	}

	if m.ov == ovFeeds {
		feeds := m.db.ListFeeds()
		if m.feedIdx >= len(feeds) && len(feeds) > 0 {
			m.feedIdx = len(feeds) - 1
		}
		switch msg.String() {
		case "esc", "q", "f":
			m.ov = ovNone
		case "up", "k":
			if m.feedIdx > 0 {
				m.feedIdx--
			}
		case "down", "j":
			if m.feedIdx < len(feeds)-1 {
				m.feedIdx++
			}
		case "a":
			m.ov = ovFeedName
			m.ovTitle = "Nom du calendrier (ex: ecole, perso, vdirsyncer)"
			m.input = newTextInput("ecole", "")
			return m, textinput.Blink
		case "c":
			if len(feeds) > 0 {
				f := feeds[m.feedIdx]
				nextCol := feedPalette[0]
				for i, c := range feedPalette {
					if c == f.Color {
						nextCol = feedPalette[(i+1)%len(feedPalette)]
						break
					}
				}
				f.Color = nextCol
				_ = m.db.UpsertFeed(f)
				m.status = "Couleur changée"
			}
		case " ":
			if len(feeds) > 0 {
				f := feeds[m.feedIdx]
				f.Enabled = !f.Enabled
				_ = m.db.UpsertFeed(f)
			}
		case "d":
			if len(feeds) > 0 {
				_ = m.db.DeleteFeed(feeds[m.feedIdx].ID)
				m.status = "Abonnement supprimé"
			}
		case "r":
			var cmds []tea.Cmd
			for _, f := range feeds {
				if f.Enabled {
					m.syncing++
					cmds = append(cmds, syncFeedCmd(f))
				}
			}
			if len(cmds) > 0 {
				m.status = "Synchronisation..."
				return m, tea.Batch(cmds...)
			}
		}
		return m, nil
	}

	if m.ov == ovSearch {
		hits := m.db.FuzzySearch(m.input.Value(), 10)
		switch msg.String() {
		case "esc":
			m.ov = ovNone
			return m, nil
		case "up", "ctrl+k":
			if m.searchIdx > 0 {
				m.searchIdx--
			}
			return m, nil
		case "down", "ctrl+j":
			if m.searchIdx < len(hits)-1 {
				m.searchIdx++
			}
			return m, nil
		case "enter":
			if len(hits) > 0 && m.searchIdx < len(hits) {
				chosen := hits[m.searchIdx]
				m.ov = ovNone
				if chosen.Type == "event" || chosen.Type == "reminder" {
					if t, err := time.ParseInLocation("2006-01-02", chosen.DueDate, time.Local); err == nil {
						m.selDate = t
					}
					m.tab = 0
				} else {
					m.tab = 1
				}
				m.status = chosen.Title
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		m.searchIdx = 0
		return m, cmd
	}

	if m.ov == ovDay {
		ds := m.selDate.Format("2006-01-02")
		evs := m.db.EventsOnDate(ds)
		tds := m.db.TasksOnDate(ds)
		all := append(append([]Item{}, evs...), tds...)
		if m.dayIdx >= len(all) && len(all) > 0 {
			m.dayIdx = len(all) - 1
		}
		if m.dayIdx < 0 {
			m.dayIdx = 0
		}
		switch msg.String() {
		case "esc", "q":
			m.ov = ovNone
			m.returnToDay = false
		case "left", "h":
			m.selDate = m.selDate.AddDate(0, 0, -1)
			m.dayIdx = 0
		case "right", "l":
			m.selDate = m.selDate.AddDate(0, 0, 1)
			m.dayIdx = 0
		case "shift+left", "H":
			if len(all) > 0 && all[m.dayIdx].FeedID == "" {
				it := all[m.dayIdx]
				m.shiftItemByDays(&it, -1)
				m.status = "Décalé à la veille"
			}
		case "shift+right", "L":
			if len(all) > 0 && all[m.dayIdx].FeedID == "" {
				it := all[m.dayIdx]
				m.shiftItemByDays(&it, 1)
				m.status = "Décalé au lendemain"
			}
		case "up", "k":
			if m.dayIdx > 0 {
				m.dayIdx--
			}
		case "down", "j":
			if m.dayIdx < len(all)-1 {
				m.dayIdx++
			}
		case "a":
			m.returnToDay = true
			m.ov = ovAddEvent
			m.ovTitle = "Nouveau RDV le " + m.selDate.Format("02/01") + " (ex: 14h dentiste #santé)"
			m.input = newTextInput("14h Rendez-vous", "")
			return m, textinput.Blink
		case "t":
			m.returnToDay = true
			m.ov = ovAddDayTask
			m.ovTitle = "Nouvelle tâche le " + m.selDate.Format("02/01") + " (ex: Rendre TP !1 #ecole)"
			m.input = newTextInput("Tâche...", "")
			return m, textinput.Blink
		case "e":
			if len(all) > 0 && all[m.dayIdx].FeedID == "" {
				it := all[m.dayIdx]
				m.returnToDay = true
				m.editEventID = it.ID
				cur := it.Title
				if it.StartAt != "" {
					if st, err := time.Parse(time.RFC3339, it.StartAt); err == nil {
						cur = st.In(time.Local).Format("15:04") + " " + cur
					}
				}
				if it.Tags != "" {
					cur += " " + it.Tags
				}
				m.ov = ovEditEvent
				m.ovTitle = "Modifier (ex: 15h30 Dentiste #santé)"
				m.input = newTextInput("Titre...", cur)
				return m, textinput.Blink
			}
		case "r":
			if len(all) > 0 && all[m.dayIdx].Type == "event" {
				it := all[m.dayIdx]
				switch it.RemindBeforeMin {
				case 15:
					it.RemindBeforeMin = 60
				case 60:
					it.RemindBeforeMin = 1440
				default:
					it.RemindBeforeMin = 15
				}
				_ = m.db.SaveItem(&it)
				m.status = fmt.Sprintf("Rappel : %d min avant", it.RemindBeforeMin)
			}
		case "y":
			if len(all) > 0 {
				it := all[m.dayIdx]
				txt := fmt.Sprintf("%s %s", formatEventTime(it), it.Title)
				if it.Location != "" {
					txt += " (" + it.Location + ")"
				}
				if copyToClipboard(txt) {
					m.status = "Copié : " + truncateStr(txt, 30)
				}
			}
		case " ", "enter":
			if len(all) > 0 && all[m.dayIdx].Type == "task" {
				it := all[m.dayIdx]
				m.status = m.db.ToggleTaskDone(&it)
			}
		case "d":
			if len(all) > 0 {
				it := all[m.dayIdx]
				if it.FeedID != "" {
					m.status = "Événement .ics en lecture seule"
				} else {
					_ = m.db.DeleteItem(it.ID)
					m.status = "Supprimé (Ctrl+Z annuler)"
				}
			}
		}
		return m, nil
	}

	// Modales texte simples
	switch msg.String() {
	case "esc":
		if m.returnToDay {
			m.ov = ovDay
			m.returnToDay = false
		} else {
			m.ov = ovNone
		}
		return m, nil
	case "enter":
		val := strings.TrimSpace(m.input.Value())
		if val != "" {
			switch m.ov {
			case ovAddEvent:
				it := parseQuickCapture(val, m.selDate)
				it.Type = "event"
				if it.DueDate == "" {
					it.DueDate = m.selDate.Format("2006-01-02")
				}
				if it.RemindBeforeMin == 0 {
					it.RemindBeforeMin = m.cfg.DefaultRemindMin
				}
				_ = m.db.SaveItem(&it)
				m.status = "Rendez-vous ajouté"
			case ovEditEvent:
				if old, err := m.db.GetItem(m.editEventID); err == nil {
					parsed := parseQuickCapture(val, m.selDate)
					old.Title = parsed.Title
					old.Tags = parsed.Tags
					if parsed.StartAt != "" {
						old.StartAt = parsed.StartAt
						old.EndAt = parsed.EndAt
						old.AllDay = false
					}
					_ = m.db.SaveItem(old)
					m.status = "Modifié"
				}
			case ovAddDayTask:
				it := parseQuickCapture(val, m.selDate)
				it.Type = "task"
				it.DueDate = m.selDate.Format("2006-01-02")
				_ = m.db.SaveItem(&it)
				m.status = "Tâche ajoutée"
			case ovAddTask:
				it := parseQuickCapture(val, time.Now())
				it.Type = "task"
				projs := m.db.Projects()
				if m.projIdx < len(projs) {
					it.Project = projs[m.projIdx]
				}
				_ = m.db.SaveItem(&it)
				m.status = "Tâche ajoutée"
			case ovEditTask:
				tasks := m.currentTasks()
				if m.taskIdx < len(tasks) {
					it := tasks[m.taskIdx]
					parsed := parseQuickCapture(val, time.Now())
					it.Title = parsed.Title
					it.Tags = parsed.Tags
					if parsed.DueDate != "" {
						it.DueDate = parsed.DueDate
					}
					_ = m.db.SaveItem(&it)
					m.status = "Tâche modifiée"
				}
			case ovAddSubtask:
				sub := &Item{ParentID: m.subParentID, Type: "task", Title: sanitizeText(val)}
				_ = m.db.SaveItem(sub)
				m.status = "Sous-tâche ajoutée"
			case ovAddProject:
				it := &Item{Type: "task", Title: "Première tâche", Project: sanitizeText(val)}
				_ = m.db.SaveItem(it)
				m.status = "Projet créé"
			case ovRenameProject:
				projs := m.db.Projects()
				if m.projIdx < len(projs) {
					_ = m.db.RenameProject(projs[m.projIdx], sanitizeText(val))
					m.status = "Projet renommé"
				}
			case ovFeedName:
				m.pendingNm = sanitizeText(val)
				m.ov = ovFeedURL
				m.ovTitle = "URL .ics / webcal:// ou chemin dossier vdirsyncer"
				m.input = newTextInput("https://.../calendar.ics", "")
				return m, textinput.Blink
			case ovFeedURL:
				if u := normalizeICSURL(val); u != "" {
					f := CalFeed{ID: newULID(), Name: m.pendingNm, URL: u, Enabled: true, Color: "#7bc496"}
					_ = m.db.UpsertFeed(f)
					m.ov = ovFeeds
					m.syncing++
					m.status = "Synchronisation de " + f.Name + "..."
					return m, syncFeedCmd(f)
				}
			}
		}
		if m.returnToDay {
			m.ov = ovDay
			m.returnToDay = false
		} else {
			m.ov = ovNone
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *tuiModel) shiftItemByDays(it *Item, delta int) {
	if it.DueDate != "" {
		if t, err := time.ParseInLocation("2006-01-02", it.DueDate, time.Local); err == nil {
			it.DueDate = t.AddDate(0, 0, delta).Format("2006-01-02")
		}
	}
	if it.StartAt != "" {
		if t, err := time.Parse(time.RFC3339, it.StartAt); err == nil {
			it.StartAt = t.AddDate(0, 0, delta).Format(time.RFC3339)
		}
	}
	if it.EndAt != "" {
		if t, err := time.Parse(time.RFC3339, it.EndAt); err == nil {
			it.EndAt = t.AddDate(0, 0, delta).Format(time.RFC3339)
		}
	}
	_ = m.db.SaveItem(it)
}

func (m tuiModel) handleAgenda(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.ov = ovDay
		m.dayIdx = 0
	case "w":
		m.weekView = !m.weekView
	case "left", "h":
		m.selDate = m.selDate.AddDate(0, 0, -1)
	case "right", "l":
		m.selDate = m.selDate.AddDate(0, 0, 1)
	case "up", "k":
		m.selDate = m.selDate.AddDate(0, 0, -7)
	case "down", "j":
		m.selDate = m.selDate.AddDate(0, 0, 7)
	case "[":
		if m.weekView {
			m.selDate = m.selDate.AddDate(0, 0, -7)
		} else {
			m.selDate = m.selDate.AddDate(0, -1, 0)
		}
	case "]":
		if m.weekView {
			m.selDate = m.selDate.AddDate(0, 0, 7)
		} else {
			m.selDate = m.selDate.AddDate(0, 1, 0)
		}
	case "t":
		now := time.Now()
		m.selDate = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	case "a":
		m.ov = ovAddEvent
		m.ovTitle = "Nouveau RDV le " + m.selDate.Format("02/01") + " (ex: 14h dentiste #santé)"
		m.input = newTextInput("14h Rendez-vous", "")
		return m, textinput.Blink
	case "r":
		var cmds []tea.Cmd
		for _, f := range m.db.ListFeeds() {
			if f.Enabled {
				m.syncing++
				cmds = append(cmds, syncFeedCmd(f))
			}
		}
		if len(cmds) > 0 {
			m.status = "Synchronisation..."
			return m, tea.Batch(cmds...)
		}
	}
	return m, nil
}

func (m tuiModel) currentTasks() []Item {
	projs := m.db.Projects()
	if m.projIdx >= len(projs) {
		m.projIdx = 0
	}
	q := `WHERE type='task' AND parent_id='' AND status!='archived' AND project=?`
	if m.hideDone {
		q += ` AND status='open'`
	}
	tasks := m.db.ListItems(q, projs[m.projIdx])
	sort.SliceStable(tasks, func(i, j int) bool {
		if tasks[i].Status != tasks[j].Status {
			return tasks[i].Status == "open"
		}
		switch m.sortMode {
		case 1: // date d'échéance
			di, dj := tasks[i].DueDate, tasks[j].DueDate
			if di == "" {
				di = "9999-99-99"
			}
			if dj == "" {
				dj = "9999-99-99"
			}
			if di != dj {
				return di < dj
			}
		case 2: // A-Z
			return strings.ToLower(tasks[i].Title) < strings.ToLower(tasks[j].Title)
		}
		if tasks[i].Priority != tasks[j].Priority {
			return tasks[i].Priority < tasks[j].Priority
		}
		return tasks[i].ID < tasks[j].ID
	})
	return tasks
}

func (m tuiModel) handleTasks(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	projs := m.db.Projects()
	tasks := m.currentTasks()
	if m.taskIdx >= len(tasks) && len(tasks) > 0 {
		m.taskIdx = len(tasks) - 1
	}
	switch msg.String() {
	case "tab":
		m.todoRight = !m.todoRight
	case "left", "h":
		m.todoRight = false
	case "right", "l":
		m.todoRight = true
	case "up", "k":
		if !m.todoRight && m.projIdx > 0 {
			m.projIdx--
			m.taskIdx = 0
		} else if m.todoRight && m.taskIdx > 0 {
			m.taskIdx--
		}
	case "down", "j":
		if !m.todoRight && m.projIdx < len(projs)-1 {
			m.projIdx++
			m.taskIdx = 0
		} else if m.todoRight && m.taskIdx < len(tasks)-1 {
			m.taskIdx++
		}
	case " ":
		if !m.todoRight {
			m.todoRight = true
		} else if len(tasks) > 0 {
			it := tasks[m.taskIdx]
			m.status = m.db.ToggleTaskDone(&it)
		}
	case "enter":
		if !m.todoRight {
			m.todoRight = true
		} else if len(tasks) > 0 {
			// Déplier / replier les sous-tâches
			id := tasks[m.taskIdx].ID
			if m.expandedID == id {
				m.expandedID = ""
			} else {
				m.expandedID = id
			}
		}
	case "s":
		if m.todoRight && len(tasks) > 0 {
			m.subParentID = tasks[m.taskIdx].ID
			m.expandedID = m.subParentID
			m.ov = ovAddSubtask
			m.ovTitle = "Nouvelle sous-tâche"
			m.input = newTextInput("Sous-étape...", "")
			return m, textinput.Blink
		}
	case "a":
		if !m.todoRight {
			m.ov = ovAddProject
			m.ovTitle = "Nouveau projet"
			m.input = newTextInput("ex: École, Perso, Cyber", "")
		} else {
			m.ov = ovAddTask
			m.ovTitle = "Nouvelle tâche (ex: vendredi rendre TP !1 #ecole)"
			m.input = newTextInput("Tâche...", "")
		}
		return m, textinput.Blink
	case "e":
		if !m.todoRight && m.projIdx < len(projs) && projs[m.projIdx] != "Général" {
			m.ov = ovRenameProject
			m.ovTitle = "Renommer le projet " + projs[m.projIdx]
			m.input = newTextInput("Nouveau nom", projs[m.projIdx])
			return m, textinput.Blink
		} else if m.todoRight && len(tasks) > 0 {
			it := tasks[m.taskIdx]
			cur := it.Title
			if it.DueDate != "" {
				cur += " " + it.DueDate
			}
			if it.Tags != "" {
				cur += " " + it.Tags
			}
			m.ov = ovEditTask
			m.ovTitle = "Modifier la tâche"
			m.input = newTextInput("Tâche...", cur)
			return m, textinput.Blink
		}
	case "u":
		if m.todoRight && len(tasks) > 0 {
			it := tasks[m.taskIdx]
			it.Priority = (it.Priority % 3) + 1
			_ = m.db.SaveItem(&it)
		}
	case "+":
		// Reporter en 1 touche à demain
		if m.todoRight && len(tasks) > 0 {
			it := tasks[m.taskIdx]
			it.DueDate = time.Now().AddDate(0, 0, 1).Format("2006-01-02")
			_ = m.db.SaveItem(&it)
			m.status = "Reportée à demain"
		}
	case "m":
		// Déplacer vers le projet suivant
		if m.todoRight && len(tasks) > 0 && len(projs) > 1 {
			it := tasks[m.taskIdx]
			nextP := projs[(m.projIdx+1)%len(projs)]
			it.Project = nextP
			_ = m.db.SaveItem(&it)
			m.status = "Déplacée → " + nextP
		}
	case "o":
		m.sortMode = (m.sortMode + 1) % 3
		names := []string{"Priorité", "Échéance", "A–Z"}
		m.status = "Tri : " + names[m.sortMode]
	case "H":
		m.hideDone = !m.hideDone
		if m.hideDone {
			m.status = "Tâches terminées masquées"
		} else {
			m.status = "Toutes les tâches affichées"
		}
	case "y":
		if m.todoRight && len(tasks) > 0 && copyToClipboard(tasks[m.taskIdx].Title) {
			m.status = "Tâche copiée"
		}
	case "d":
		if !m.todoRight && m.projIdx < len(projs) && projs[m.projIdx] != "Général" {
			_ = m.db.DeleteProject(projs[m.projIdx])
			m.projIdx = 0
			m.status = "Projet supprimé (tâches déplacées dans Général)"
		} else if m.todoRight && len(tasks) > 0 {
			_ = m.db.DeleteItem(tasks[m.taskIdx].ID)
			m.status = "Supprimé (Ctrl+Z annuler)"
		}
	}
	return m, nil
}

// --- Rendu sobre & aéré ---

func (m tuiModel) View() string {
	w, h := m.width, m.height
	if w < 64 {
		w = 64
	}
	if h < 18 {
		h = 18
	}

	if m.ov == ovHelp {
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, m.renderHelpModal(w))
	}
	if m.ov == ovDay {
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, m.renderDayModal(w, h))
	}
	if m.ov == ovFeeds {
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, m.renderFeedsModal(w))
	}
	if m.ov == ovSearch {
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, m.renderSearchModal(w))
	}
	if m.ov != ovNone {
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, renderModal(m.ovTitle, m.input, w))
	}

	// Barre du haut : 2 onglets + numéro de semaine S49 + Pomodoro si actif
	tabLabels := []string{"1 Agenda", "2 Tâches"}
	var tabs []string
	for i, lbl := range tabLabels {
		if i == m.tab {
			tabs = append(tabs, sTabActive.Render(lbl))
		} else {
			tabs = append(tabs, sTabInactive.Render(lbl))
		}
	}
	leftHead := sBadge.Render("APEPLAN") + "  " + strings.Join(tabs, " ")

	_, isoWeek := m.selDate.ISOWeek()
	var rightParts []string
	if m.syncing > 0 {
		rightParts = append(rightParts, m.spin.View()+sMuted.Render("sync"))
	}
	rightParts = append(rightParts, sMuted.Render(fmt.Sprintf("S%02d · %s %d", isoWeek, frMonths[m.selDate.Month()], m.selDate.Year())))
	rightHead := strings.Join(rightParts, "  ")

	fullW := w - 2
	gap := fullW - lipgloss.Width(leftHead) - lipgloss.Width(rightHead)
	if gap < 1 {
		gap = 1
	}
	header := leftHead + strings.Repeat(" ", gap) + rightHead
	panelH := h - 4

	var body string
	var hints [][2]string
	switch m.tab {
	case 0:
		if m.weekView {
			body = m.viewWeek(fullW, panelH)
			hints = [][2]string{{"←→", "jour"}, {"enter", "ouvrir"}, {"[/]", "sem."}, {"w", "mois"}, {"t", "auj."}, {"f", "flux .ics"}, {"?", "aide"}}
		} else {
			body = m.viewMonth(fullW, panelH)
			hints = [][2]string{{"←→↑↓", "jour"}, {"enter", "ouvrir"}, {"[/]", "mois"}, {"w", "semaine"}, {"t", "auj."}, {"f", "flux .ics"}, {"?", "aide"}}
		}
	case 1:
		body = m.viewTasks(fullW, panelH)
		hints = [][2]string{{"a", "ajouter"}, {"space", "cocher"}, {"+", "demain"}, {"o", "tri"}, {"H", "masquer"}, {"s", "sous-tâche"}, {"?", "aide"}}
	}

	footer := renderFooter(hints, m.status, fullW)
	return lipgloss.NewStyle().Padding(0, 1).Render(header + "\n" + body + "\n" + footer)
}

func (m tuiModel) viewWeek(fullW, panelH int) string {
	now := time.Now()
	todayStr := now.Format("2006-01-02")
	nowHM := now.Format("15:04")
	selStr := m.selDate.Format("2006-01-02")
	feedCols := m.db.FeedColorMap()

	// Layout adaptatif : 3 jours (Hier · Auj · Demain) sur terminal étroit (< 94 cols)
	numCols := 7
	startDay := m.weekStartDay()
	if fullW < 92 {
		numCols = 3
		startDay = m.selDate.AddDate(0, 0, -1)
	}

	colW := (fullW - (numCols - 1)) / numCols
	if colW < 12 {
		colW = 12
	}
	innerW := colW - 4

	cols := make([]string, 0, numCols)
	for i := 0; i < numCols; i++ {
		day := startDay.AddDate(0, 0, i)
		ds := day.Format("2006-01-02")
		isSel := ds == selStr
		isToday := ds == todayStr

		headTxt := fmt.Sprintf("%s %02d", frDaysShort[day.Weekday()], day.Day())
		var head string
		switch {
		case isSel:
			head = sTitleActive.Render(headTxt)
		case isToday:
			head = sIdentity.Render(headTxt)
		default:
			head = sMuted.Render(headTxt)
		}

		rows := []string{head, sRule.Render(strings.Repeat("─", innerW))}
		evs := m.db.EventsOnDate(ds)
		tds := m.db.TasksOnDate(ds)
		conflicts := detectConflicts(evs)
		nowInserted := false

		if len(evs) == 0 && len(tds) == 0 {
			rows = append(rows, "", sMuted.Render("—"))
		} else {
			for _, ev := range evs {
				tm := formatEventTime(ev)
				shortTm := tm
				if len(shortTm) > 5 {
					shortTm = shortTm[:5]
				}
				// Ligne "Maintenant" dans la colonne d'aujourd'hui
				if isToday && !nowInserted && !ev.AllDay && shortTm > nowHM {
					rows = append(rows, sAccent.Render("── "+nowHM+" ──"))
					nowInserted = true
				}
				barCol := feedColor(feedCols, ev, conflicts[ev.ID])
				bar := lipgloss.NewStyle().Foreground(lipgloss.Color(barCol)).Render("┃")
				tmView := sPeach.Render(shortTm)
				if conflicts[ev.ID] {
					tmView = sDanger.Render(shortTm + " !")
				}
				rows = append(rows,
					bar+" "+tmView,
					bar+" "+sText.Render(truncateStr(ev.Title, innerW-2)),
				)
				if ev.Location != "" {
					rows = append(rows, bar+" "+sMuted.Render(truncateStr(ev.Location, innerW-2)))
				}
				rows = append(rows, "")
			}
			if isToday && !nowInserted && len(evs) > 0 {
				rows = append(rows, sAccent.Render("── "+nowHM+" ──"))
			}
		}

		// Tâches toujours séparées visuellement sous filet mauve [ ] / [✓]
		if len(tds) > 0 {
			sep := "─ tâches "
			rem := innerW - len([]rune(sep))
			if rem < 0 {
				rem = 0
			}
			rows = append(rows, sIdentity.Render(sep)+sRule.Render(strings.Repeat("─", rem)))
			for _, td := range tds {
				box := sIdentity.Render("[ ]")
				st := sText
				if td.Status == "done" {
					box = sSuccess.Render("[✓]")
					st = sMuted
				}
				rows = append(rows, box+" "+st.Render(truncateStr(td.Title, innerW-4)))
			}
		}

		cols = append(cols, panelStyle(colW, panelH, isSel).Render(strings.Join(rows, "\n")))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cols...)
}

func feedColor(feedCols map[string]string, ev Item, conflict bool) string {
	if conflict {
		return "#f25f5c"
	}
	if ev.FeedID == "" {
		return "#f5a97f"
	}
	if c, ok := feedCols[ev.FeedID]; ok && c != "" {
		return c
	}
	return "#7bc496"
}

func (m tuiModel) viewMonth(fullW, panelH int) string {
	todayStr := time.Now().Format("2006-01-02")
	selStr := m.selDate.Format("2006-01-02")
	leftW := 36
	rightW := fullW - leftW - 1

	y, mo, _ := m.selDate.Date()
	first := time.Date(y, mo, 1, 0, 0, 0, 0, time.Local)
	daysInMonth := first.AddDate(0, 1, -1).Day()
	startCol := (int(first.Weekday()) + 6) % 7

	calLines := []string{
		sTitleActive.Render(fmt.Sprintf("%s %d", frMonths[mo], y)),
		sRule.Render(strings.Repeat("─", leftW-4)),
		sMuted.Render(" Lu  Ma  Me  Je  Ve  Sa  Di"),
	}
	var week strings.Builder
	for i := 0; i < startCol; i++ {
		week.WriteString("    ")
	}
	col := startCol
	for d := 1; d <= daysInMonth; d++ {
		ds := fmt.Sprintf("%04d-%02d-%02d", y, mo, d)
		hasEv := len(m.db.EventsOnDate(ds)) > 0
		hasTd := len(m.db.TasksOnDate(ds)) > 0
		dot := " "
		if hasEv {
			dot = sSuccess.Render("·")
		} else if hasTd {
			dot = sIdentity.Render("·")
		}
		num := fmt.Sprintf("%2d", d)
		switch {
		case ds == selStr:
			week.WriteString(" " + sCalSelected.Render(num) + dot)
		case ds == todayStr:
			week.WriteString(" " + sCalToday.Render(num) + dot)
		case hasEv || hasTd:
			week.WriteString(" " + sCalBusy.Render(num) + dot)
		default:
			week.WriteString(" " + sCalNormal.Render(num) + dot)
		}
		col++
		if col == 7 {
			calLines = append(calLines, week.String())
			week.Reset()
			col = 0
		}
	}
	if col > 0 {
		calLines = append(calLines, week.String())
	}
	leftPane := panelStyle(leftW, panelH, true).Render(strings.Join(calLines, "\n"))

	rInner := rightW - 4
	evs := m.db.EventsOnDate(selStr)
	tds := m.db.TasksOnDate(selStr)
	rLines := []string{
		sTitleActive.Render(fmt.Sprintf("%s %d %s", frWeekdays[m.selDate.Weekday()], m.selDate.Day(), frMonths[m.selDate.Month()])),
		sRule.Render(strings.Repeat("─", rInner)),
		"",
	}
	if len(evs) == 0 && len(tds) == 0 {
		rLines = append(rLines, sMuted.Render("  Journée libre — [enter] ouvrir ou [a] ajouter."))
	} else {
		for _, ev := range evs {
			rLines = append(rLines, fmt.Sprintf("  %s %s  %s", sSuccess.Render("┃"), sPeach.Render(fmt.Sprintf("%-11s", formatEventTime(ev))), sText.Render(truncateStr(ev.Title, rInner-20))))
		}
		if len(evs) > 0 && len(tds) > 0 {
			rLines = append(rLines, "")
		}
		for _, td := range tds {
			box := sIdentity.Render("[ ]")
			if td.Status == "done" {
				box = sSuccess.Render("[✓]")
			}
			rLines = append(rLines, fmt.Sprintf("  %s %s  %s", box, priorityLabel(td.Priority), sText.Render(truncateStr(td.Title, rInner-16))))
		}
	}
	rightPane := panelStyle(rightW, panelH, false).Render(strings.Join(rLines, "\n"))
	return lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
}

func (m tuiModel) viewTasks(fullW, panelH int) string {
	projs := m.db.Projects()
	tasks := m.currentTasks()
	leftW := 26
	rightW := fullW - leftW - 1
	lInner := leftW - 4

	lTitle := sTitleInactive.Render("Projets")
	if !m.todoRight {
		lTitle = sTitleActive.Render("Projets")
	}
	lRows := []string{lTitle, sRule.Render(strings.Repeat("─", lInner))}
	for i, p := range projs {
		row := fmt.Sprintf(" %-*s ", lInner-2, truncateStr(p, lInner-2))
		if i == m.projIdx {
			if !m.todoRight {
				lRows = append(lRows, sSelAccent.Width(lInner).Render(row))
			} else {
				lRows = append(lRows, sSelRow.Width(lInner).Render(row))
			}
		} else {
			lRows = append(lRows, sMuted.Render(row))
		}
	}
	leftPane := panelStyle(leftW, panelH, !m.todoRight).Render(strings.Join(lRows, "\n"))

	rInner := rightW - 4
	sortLabels := []string{"prio", "date", "A-Z"}
	rTitleTxt := fmt.Sprintf("%s  (%s)", projs[m.projIdx], sortLabels[m.sortMode])
	rTitle := sTitleInactive.Render(rTitleTxt)
	if m.todoRight {
		rTitle = sTitleActive.Render(rTitleTxt)
	}
	rRows := []string{rTitle, sRule.Render(strings.Repeat("─", rInner)), ""}
	if len(tasks) == 0 {
		rRows = append(rRows, sMuted.Render("  Aucune tâche — appuie sur a pour en ajouter."))
	} else {
		for i, it := range tasks {
			box := sIdentity.Render("[ ]")
			st := sText
			if it.Status == "done" {
				box = sSuccess.Render("[✓]")
				st = sMuted
			}
			meta := ""
			if ov := overdueLabel(it.DueDate, it.Status == "done"); ov != "" {
				if strings.HasPrefix(ov, "retard") {
					meta += "  " + sDanger.Render(ov)
				} else {
					meta += "  " + sPeach.Render(ov)
				}
			} else if it.DueDate != "" {
				meta += "  " + sMuted.Render(it.DueDate)
			}
			if it.Tags != "" {
				meta += "  " + sIdentity.Render(it.Tags)
			}
			if it.TimeSpentSec >= 60 {
				meta += "  " + sMuted.Render(fmt.Sprintf("%dm", it.TimeSpentSec/60))
			}
			subs := m.db.Subtasks(it.ID)
			if len(subs) > 0 {
				dSub := 0
				for _, sb := range subs {
					if sb.Status == "done" {
						dSub++
					}
				}
				meta += "  " + sMuted.Render(fmt.Sprintf("(%d/%d)", dSub, len(subs)))
			}
			maxTxt := rInner - 14 - lipgloss.Width(meta)
			if maxTxt < 12 {
				maxTxt = 12
			}
			line := fmt.Sprintf("%s %s  %s%s", box, priorityLabel(it.Priority), st.Render(truncateStr(it.Title, maxTxt)), meta)
			if m.todoRight && i == m.taskIdx {
				rRows = append(rRows, sSelRow.Width(rInner).Render("▸ "+line))
			} else {
				rRows = append(rRows, "  "+line)
			}
			if m.expandedID == it.ID {
				for _, sb := range subs {
					sbox := sMuted.Render("└ [ ]")
					if sb.Status == "done" {
						sbox = sSuccess.Render("└ [✓]")
					}
					rRows = append(rRows, "    "+sbox+" "+sText.Render(truncateStr(sb.Title, rInner-12)))
				}
			}
		}
	}
	rightPane := panelStyle(rightW, panelH, m.todoRight).Render(strings.Join(rRows, "\n"))
	return lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
}

func (m tuiModel) renderDayModal(w, h int) string {
	boxW := w - 10
	if boxW > 88 {
		boxW = 88
	}
	if boxW < 64 {
		boxW = 64
	}
	innerW := boxW - 6
	ds := m.selDate.Format("2006-01-02")
	title := fmt.Sprintf("%s %d %s %d", frWeekdays[m.selDate.Weekday()], m.selDate.Day(), frMonths[m.selDate.Month()], m.selDate.Year())
	feedCols := m.db.FeedColorMap()

	evs := m.db.EventsOnDate(ds)
	tds := m.db.TasksOnDate(ds)
	conflicts := detectConflicts(evs)

	rows := []string{
		sTitleActive.Render(title),
		sRule.Render(strings.Repeat("─", innerW)),
		"",
		sPeach.Render("┃ RENDEZ-VOUS"),
	}

	idx := 0
	if len(evs) == 0 {
		rows = append(rows, sMuted.Render("  Aucun rendez-vous — [a] ajouter"))
	} else {
		for _, ev := range evs {
			barCol := feedColor(feedCols, ev, conflicts[ev.ID])
			bar := lipgloss.NewStyle().Foreground(lipgloss.Color(barCol)).Render("┃")
			srcTxt := "local"
			srcCol := sPeach
			if ev.FeedName != "" {
				srcTxt = ev.FeedName
				srcCol = lipgloss.NewStyle().Foreground(lipgloss.Color(barCol))
			}
			tm := fmt.Sprintf("%-11s", formatEventTime(ev))
			locTxt := ""
			if ev.Location != "" {
				locTxt = " · " + truncateStr(ev.Location, 14)
			}
			maxTitle := innerW - 4 - 11 - 2 - len([]rune(locTxt)) - 2 - len([]rune(srcTxt))
			if maxTitle < 12 {
				maxTitle = 12
			}
			tTrunc := truncateStr(ev.Title, maxTitle)
			if idx == m.dayIdx {
				plain := fmt.Sprintf("▸ %s  %s%s  %s", tm, tTrunc, locTxt, srcTxt)
				rows = append(rows, sSelRow.Width(innerW).Render(truncateStr(plain, innerW)))
			} else {
				rows = append(rows, fmt.Sprintf("%s %s  %s%s  %s",
					bar, sPeach.Render(tm), sText.Render(tTrunc), sMuted.Render(locTxt), srcCol.Render(srcTxt)))
			}
			idx++
		}
	}

	rows = append(rows, "", sIdentity.Render("[ ] TÂCHES À FAIRE"))
	if len(tds) == 0 {
		rows = append(rows, sMuted.Render("  Aucune tâche — [t] ajouter"))
	} else {
		for _, td := range tds {
			box := sIdentity.Render("[ ]")
			st := sText
			if td.Status == "done" {
				box = sSuccess.Render("[✓]")
				st = sMuted
			}
			tags := ""
			if td.Tags != "" {
				tags = "  " + sIdentity.Render(td.Tags)
			}
			maxTitle := innerW - 14 - len([]rune(td.Tags))
			if maxTitle < 12 {
				maxTitle = 12
			}
			line := fmt.Sprintf("%s %s  %s%s", box, priorityLabel(td.Priority), st.Render(truncateStr(td.Title, maxTitle)), tags)
			if idx == m.dayIdx {
				rows = append(rows, sSelRow.Width(innerW).Render("▸ "+line))
			} else {
				rows = append(rows, "  "+line)
			}
			idx++
		}
	}

	rows = append(rows,
		"",
		sRule.Render(strings.Repeat("─", innerW)),
		sAccent.Render("a")+" "+sMuted.Render("rdv · ")+
			sAccent.Render("t")+" "+sMuted.Render("tâche · ")+
			sAccent.Render("e")+" "+sMuted.Render("éditer · ")+
			sAccent.Render("r")+" "+sMuted.Render("rappel · ")+
			sAccent.Render("y")+" "+sMuted.Render("copier · ")+
			sAccent.Render("d")+" "+sMuted.Render("suppr · ")+
			sAccent.Render("esc")+" "+sMuted.Render("retour"),
	)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cAccent).
		Background(cBG1).
		Padding(1, 2).
		Width(boxW).
		Render(strings.Join(rows, "\n"))
}

func (m tuiModel) renderFeedsModal(w int) string {
	boxW := w - 10
	if boxW > 86 {
		boxW = 86
	}
	innerW := boxW - 6
	feeds := m.db.ListFeeds()
	rows := []string{
		sIdentity.Render("Abonnements Calendrier (.ics / webcal:// / dossier vdirsyncer)"),
		sRule.Render(strings.Repeat("─", innerW)),
		"",
	}
	if len(feeds) == 0 {
		rows = append(rows, sMuted.Render("  Aucun abonnement — appuie sur a pour en ajouter."))
	} else {
		for i, f := range feeds {
			dot := lipgloss.NewStyle().Foreground(lipgloss.Color(f.Color)).Render("●")
			st := sSuccess.Render("actif")
			if !f.Enabled {
				st = sMuted.Render("off  ")
			}
			if f.LastError != "" {
				st = sDanger.Render("cache")
			}
			age := f.LastSync
			if f.LastSyncUnix > 0 {
				mins := int(time.Since(time.Unix(f.LastSyncUnix, 0)).Minutes())
				if mins >= 60 {
					age = fmt.Sprintf("%dh", mins/60)
				} else if mins > 0 {
					age = fmt.Sprintf("%dm", mins)
				}
			}
			line := fmt.Sprintf("%s %-14s %s %3d  %-5s %s", dot, truncateStr(f.Name, 14), st, f.EventCount, age, sMuted.Render(truncateStr(f.URL, innerW-40)))
			if i == m.feedIdx {
				rows = append(rows, sSelRow.Width(innerW).Render("▸ "+line))
			} else {
				rows = append(rows, "  "+line)
			}
		}
	}
	rows = append(rows, "", sMuted.Render("a ajouter · r sync · c couleur · space on/off · d suppr · esc fermer"))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Background(cBG1).Padding(1, 2).Width(boxW).Render(strings.Join(rows, "\n"))
}

func highlightFuzzy(text, query string) string {
	if query == "" {
		return sText.Render(text)
	}
	ql := []rune(strings.ToLower(query))
	qi := 0
	var sb strings.Builder
	for _, r := range text {
		if qi < len(ql) && strings.ToLower(string(r)) == string(ql[qi]) {
			sb.WriteString(sAccent.Render(string(r)))
			qi++
		} else {
			sb.WriteString(sText.Render(string(r)))
		}
	}
	return sb.String()
}

func (m tuiModel) renderSearchModal(w int) string {
	boxW := w - 12
	if boxW > 78 {
		boxW = 78
	}
	m.input.Width = boxW - 8
	q := m.input.Value()
	hits := m.db.FuzzySearch(q, 10)
	var rows []string
	for i, it := range hits {
		tTrunc := truncateStr(it.Title, 42)
		if i == m.searchIdx {
			rows = append(rows, sSelRow.Width(boxW-6).Render(fmt.Sprintf("▸ %-6s  %-42s  %s", it.Type, tTrunc, it.DueDate)))
		} else {
			rows = append(rows, fmt.Sprintf("  %s  %s  %s", sMuted.Render(fmt.Sprintf("%-6s", it.Type)), highlightFuzzy(tTrunc, q), sPeach.Render(it.DueDate)))
		}
	}
	if len(rows) == 0 {
		rows = append(rows, sMuted.Render("  Aucun résultat"))
	}
	content := sIdentity.Render("Rechercher (Ctrl+P)") + "\n\n" + m.input.View() + "\n" + sRule.Render(strings.Repeat("─", boxW-6)) + "\n" + strings.Join(rows, "\n")
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Background(cBG1).Padding(1, 2).Width(boxW).Render(content)
}

func (m tuiModel) renderHelpModal(w int) string {
	boxW := w - 14
	if boxW > 74 {
		boxW = 74
	}
	rows := []string{
		sTitleActive.Render("Raccourcis ApePlan"),
		sRule.Render(strings.Repeat("─", boxW-6)),
		"",
		sAccent.Render("1 / 2") + "          " + sText.Render("Agenda / Tâches"),
		sAccent.Render("Enter") + "          " + sText.Render("Ouvrir la Fiche du Jour (ou déplier sous-tâches)"),
		sAccent.Render("w") + "              " + sText.Render("Basculer Vue Semaine ↔ Vue Mois"),
		sAccent.Render("[ / ] / t") + "      " + sText.Render("Semaine/Mois préc.-suiv. / Aujourd'hui"),
		sAccent.Render("a / e / d") + "      " + sText.Render("Ajouter / Éditer / Supprimer"),
		sAccent.Render("Shift+← / →") + "    " + sText.Render("Décaler un RDV local d'un jour (Fiche du Jour)"),
		sAccent.Render("+ / m / s") + "      " + sText.Render("Reporter à demain / Changer projet / Sous-tâche"),
		sAccent.Render("o / H") + "          " + sText.Render("Trier / Masquer les tâches terminées"),
		sAccent.Render("f / / / y") + "      " + sText.Render("Flux .ics / Recherche Ctrl+P / Copier"),
		sAccent.Render("Ctrl+Z / Ctrl+Y") + " " + sText.Render("Annuler / Rétablir (50 niveaux)"),
		sAccent.Render("gg / G") + "         " + sText.Render("Haut / Bas de liste"),
		"",
		sMuted.Render("Appuie sur n'importe quelle touche pour fermer"),
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Background(cBG1).Padding(1, 2).Width(boxW).Render(strings.Join(rows, "\n"))
}
