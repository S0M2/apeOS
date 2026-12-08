package main

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Palette Dusk Gibbon
var (
	cBG0      = lipgloss.Color("#131016")
	cBG1      = lipgloss.Color("#1d1822")
	cBG2      = lipgloss.Color("#2f2738")
	cFG0      = lipgloss.Color("#f3ece7")
	cFG1      = lipgloss.Color("#9e919b")
	cAccent   = lipgloss.Color("#ff7a3d")
	cIdentity = lipgloss.Color("#be7ef2")
	cPeach    = lipgloss.Color("#f5a97f")
	cSuccess  = lipgloss.Color("#7bc496")
	cDanger   = lipgloss.Color("#f25f5c")

	sBadge       = lipgloss.NewStyle().Background(cIdentity).Foreground(cBG0).Bold(true).Padding(0, 1)
	sTabActive   = lipgloss.NewStyle().Background(cAccent).Foreground(cBG0).Bold(true).Padding(0, 1)
	sTabInactive = lipgloss.NewStyle().Foreground(cFG1).Padding(0, 1)
	sTitleActive = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sTitleDim    = lipgloss.NewStyle().Foreground(cFG1).Bold(true)
	sText        = lipgloss.NewStyle().Foreground(cFG0)
	sMuted       = lipgloss.NewStyle().Foreground(cFG1)
	sAccent      = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sIdentity    = lipgloss.NewStyle().Foreground(cIdentity).Bold(true)
	sPeach       = lipgloss.NewStyle().Foreground(cPeach)
	sSuccess     = lipgloss.NewStyle().Foreground(cSuccess)
	sRule        = lipgloss.NewStyle().Foreground(cBG2)
	sSelRow      = lipgloss.NewStyle().Background(cBG2).Foreground(cFG0).Bold(true)
	sSelAccent   = lipgloss.NewStyle().Background(cAccent).Foreground(cBG0).Bold(true)
)

func panelStyle(w, h int, active bool) lipgloss.Style {
	col := cBG2
	if active {
		col = cAccent
	}
	if w < 10 {
		w = 10
	}
	if h < 5 {
		h = 5
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(col).
		Width(w - 2).
		Height(h - 2).
		Padding(0, 1)
}

func openBrowser(url string) {
	if url == "" {
		return
	}
	if runtime.GOOS == "darwin" {
		_ = exec.Command("open", url).Start()
		return
	}
	_ = exec.Command("xdg-open", url).Start()
}

type syncMsg struct {
	feedID string
	res    FetchResult
	err    error
}

func syncFeedCmd(f Feed) tea.Cmd {
	return func() tea.Msg {
		res, err := fetchFeed(f)
		return syncMsg{feedID: f.ID, res: res, err: err}
	}
}

type modalState int

const (
	modNone modalState = iota
	modReader
	modAddName
	modAddURL
	modSearch
)

type model struct {
	db     *DB
	width  int
	height int

	filterMode int // 0=Tous, 1=Non lus, 2=Favoris
	focusRight bool
	feedIdx    int // 0=Tous, 1..N=feeds
	artIdx     int
	search     string

	reader    viewport.Model
	readerArt Article

	syncing int
	spin    spinner.Model

	mod       modalState
	modTitle  string
	input     textinput.Model
	pendingNm string
	status    string
}

func newModel(db *DB) model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = sAccent
	feeds := db.ListFeeds()
	return model{
		db:         db,
		width:      118,
		height:     34,
		focusRight: true,
		reader:     viewport.New(90, 24),
		syncing:    len(feeds),
		spin:       sp,
		status:     "Synchronisation...",
	}
}

func (m model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spin.Tick}
	for _, f := range m.db.ListFeeds() {
		cmds = append(cmds, syncFeedCmd(f))
	}
	return tea.Batch(cmds...)
}

func (m model) selectedFeedID() string {
	feeds := m.db.ListFeeds()
	if m.feedIdx <= 0 || m.feedIdx > len(feeds) {
		return ""
	}
	return feeds[m.feedIdx-1].ID
}

func (m model) currentArticles() []Article {
	return m.db.ListArticles(m.selectedFeedID(), m.filterMode, m.search)
}

func (m *model) openReader(a Article) {
	m.db.SetRead(a.ID, true)
	a.Read = true
	m.readerArt = a
	m.mod = modReader
	rw := m.width - 10
	if rw > 96 {
		rw = 96
	}
	if rw < 40 {
		rw = 40
	}
	m.reader.Width = rw
	m.reader.Height = m.height - 9
	m.reader.GotoTop()

	meta := fmt.Sprintf("%s  ·  %s  ·  %s", a.FeedName, relTime(a.PublishedAt), a.Link)
	body := wrapText(a.Body, rw-2)
	if body == "" {
		body = "(Pas de résumé dans le flux — appuie sur [o] pour ouvrir dans le navigateur.)"
	}
	content := sTitleActive.Render(a.Title) + "\n" + sMuted.Render(meta) + "\n" + sRule.Render(strings.Repeat("─", rw)) + "\n\n" + sText.Render(body)
	m.reader.SetContent(content)
}

func wrapText(s string, width int) string {
	if width < 20 {
		return s
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := words[0]
		for _, w := range words[1:] {
			if len([]rune(line))+1+len([]rune(w)) > width {
				out = append(out, line)
				line = w
			} else {
				line += " " + w
			}
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func newInput(placeholder, val string) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.SetValue(val)
	ti.Focus()
	ti.CharLimit = 240
	ti.Prompt = "❯ "
	ti.PromptStyle = sAccent
	ti.TextStyle = sText
	ti.PlaceholderStyle = sMuted
	ti.Cursor.Style = sAccent
	return ti
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case syncMsg:
		if m.syncing > 0 {
			m.syncing--
		}
		for _, f := range m.db.ListFeeds() {
			if f.ID == msg.feedID {
				if msg.err != nil {
					f.LastError = msg.err.Error()
					m.status = fmt.Sprintf("Erreur %s : %s", f.Name, msg.err.Error())
				} else {
					if !msg.res.NotModified {
						added := m.db.UpsertArticles(f, msg.res.Articles)
						f.ETag = msg.res.ETag
						f.LastModified = msg.res.LastModified
						if added > 0 {
							m.status = fmt.Sprintf("%s : +%d nouveaux articles", f.Name, added)
						}
					}
					f.LastSync = time.Now().Format("15:04")
					f.LastError = ""
				}
				_ = m.db.UpsertFeed(f)
				break
			}
		}
		if m.syncing == 0 && m.status == "Synchronisation..." {
			m.status = "À jour (" + time.Now().Format("15:04") + ")"
		}
		return m, nil

	case tea.MouseMsg:
		if m.mod == modReader {
			var cmd tea.Cmd
			m.reader, cmd = m.reader.Update(msg)
			return m, cmd
		}
		if m.mod != modNone {
			return m, nil
		}
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			if m.focusRight && m.artIdx > 0 {
				m.artIdx--
			} else if !m.focusRight && m.feedIdx > 0 {
				m.feedIdx--
				m.artIdx = 0
			}
		case tea.MouseButtonWheelDown:
			if m.focusRight {
				if arts := m.currentArticles(); m.artIdx < len(arts)-1 {
					m.artIdx++
				}
			} else if feeds := m.db.ListFeeds(); m.feedIdx < len(feeds) {
				m.feedIdx++
				m.artIdx = 0
			}
		}
		return m, nil

	case tea.KeyMsg:
		if m.mod == modReader {
			switch msg.String() {
			case "esc", "q":
				m.mod = modNone
				return m, nil
			case "o":
				openBrowser(m.readerArt.Link)
				m.status = "Ouvert dans le navigateur"
				return m, nil
			case "s":
				m.db.ToggleStar(m.readerArt.ID)
				m.readerArt.Starred = !m.readerArt.Starred
				m.status = "Favori basculé"
				return m, nil
			case "m":
				m.readerArt.Read = !m.readerArt.Read
				m.db.SetRead(m.readerArt.ID, m.readerArt.Read)
				return m, nil
			}
			var cmd tea.Cmd
			m.reader, cmd = m.reader.Update(msg)
			return m, cmd
		}

		if m.mod != modNone {
			switch msg.String() {
			case "esc":
				m.mod = modNone
				return m, nil
			case "enter":
				val := strings.TrimSpace(m.input.Value())
				switch m.mod {
				case modAddName:
					if val != "" {
						m.pendingNm = val
						m.mod = modAddURL
						m.modTitle = "URL du flux RSS ou Atom"
						m.input = newInput("https://.../feed.xml", "")
						return m, textinput.Blink
					}
				case modAddURL:
					if val != "" {
						f := Feed{ID: hashID(val), Name: m.pendingNm, Category: "Perso", URL: val}
						_ = m.db.UpsertFeed(f)
						m.mod = modNone
						m.syncing++
						m.status = "Synchronisation de " + f.Name + "..."
						return m, syncFeedCmd(f)
					}
				case modSearch:
					m.search = val
					m.artIdx = 0
					m.status = "Filtre : " + val
				}
				m.mod = modNone
				return m, nil
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}

		feeds := m.db.ListFeeds()
		arts := m.currentArticles()
		if m.artIdx >= len(arts) && len(arts) > 0 {
			m.artIdx = len(arts) - 1
		}

		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "esc":
			if m.search != "" {
				m.search = ""
				m.status = "Filtre effacé"
				return m, nil
			}
			return m, tea.Quit
		case "1", "2", "3":
			m.filterMode = int(msg.String()[0] - '1')
			m.artIdx = 0
		case "tab":
			m.focusRight = !m.focusRight
		case "left", "h":
			m.focusRight = false
		case "right", "l":
			m.focusRight = true
		case "up", "k":
			if !m.focusRight && m.feedIdx > 0 {
				m.feedIdx--
				m.artIdx = 0
			} else if m.focusRight && m.artIdx > 0 {
				m.artIdx--
			}
		case "down", "j":
			if !m.focusRight && m.feedIdx < len(feeds) {
				m.feedIdx++
				m.artIdx = 0
			} else if m.focusRight && m.artIdx < len(arts)-1 {
				m.artIdx++
			}
		case "enter":
			if !m.focusRight {
				m.focusRight = true
			} else if len(arts) > 0 {
				m.openReader(arts[m.artIdx])
			}
		case "o":
			if len(arts) > 0 {
				m.db.SetRead(arts[m.artIdx].ID, true)
				openBrowser(arts[m.artIdx].Link)
				m.status = "Ouvert dans le navigateur"
			}
		case "s":
			if len(arts) > 0 {
				m.db.ToggleStar(arts[m.artIdx].ID)
				m.status = "Favori basculé"
			}
		case "m":
			if len(arts) > 0 {
				a := arts[m.artIdx]
				m.db.SetRead(a.ID, !a.Read)
			}
		case "M":
			m.db.MarkFeedAllRead(m.selectedFeedID())
			m.status = "Tout marqué comme lu"
		case "a":
			m.mod = modAddName
			m.modTitle = "Nom du flux RSS / Atom"
			m.input = newInput("ex: Korben, CERT-FR, Reddit netsec...", "")
			return m, textinput.Blink
		case "d":
			if !m.focusRight && m.feedIdx > 0 && m.feedIdx <= len(feeds) {
				f := feeds[m.feedIdx-1]
				_ = m.db.DeleteFeed(f.ID)
				m.feedIdx = 0
				m.status = "Flux supprimé : " + f.Name
			}
		case "/":
			m.mod = modSearch
			m.modTitle = "Filtrer les articles (vide pour effacer)"
			m.input = newInput("CVE, Rust, Linux...", m.search)
			return m, textinput.Blink
		case "r":
			var cmds []tea.Cmd
			for _, f := range feeds {
				m.syncing++
				cmds = append(cmds, syncFeedCmd(f))
			}
			if len(cmds) > 0 {
				m.status = "Synchronisation..."
				return m, tea.Batch(cmds...)
			}
		}
	}
	return m, nil
}

func (m model) View() string {
	w, h := m.width, m.height
	if w < 64 {
		w = 64
	}
	if h < 18 {
		h = 18
	}

	if m.mod == modReader {
		boxW := m.reader.Width + 6
		foot := sAccent.Render("↑↓") + " " + sMuted.Render("défiler · ") +
			sAccent.Render("o") + " " + sMuted.Render("ouvrir navigateur · ") +
			sAccent.Render("s") + " " + sMuted.Render("favori · ") +
			sAccent.Render("m") + " " + sMuted.Render("lu/non lu · ") +
			sAccent.Render("esc") + " " + sMuted.Render("retour")
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Background(cBG1).Padding(1, 2).Width(boxW).Render(m.reader.View() + "\n\n" + foot)
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
	}

	if m.mod != modNone {
		boxW := w - 12
		if boxW > 70 {
			boxW = 70
		}
		m.input.Width = boxW - 8
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Background(cBG1).Padding(1, 2).Width(boxW).
			Render(sIdentity.Render(m.modTitle) + "\n\n" + m.input.View() + "\n\n" + sMuted.Render("Enter valider · Esc annuler"))
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
	}

	// En-tête
	tabs := []string{"1 Tous", "2 Non lus", "3 Favoris"}
	var tabViews []string
	for i, t := range tabs {
		if i == m.filterMode {
			tabViews = append(tabViews, sTabActive.Render(t))
		} else {
			tabViews = append(tabViews, sTabInactive.Render(t))
		}
	}
	leftHead := sBadge.Render("APEFEED") + "  " + strings.Join(tabViews, " ")
	if m.search != "" {
		leftHead += "  " + sAccent.Render("/"+m.search)
	}
	rightHead := sMuted.Render(fmt.Sprintf("%d non lus", m.db.TotalUnread()))
	if m.syncing > 0 {
		rightHead = m.spin.View() + sMuted.Render("sync  ") + rightHead
	}
	fullW := w - 2
	gap := fullW - lipgloss.Width(leftHead) - lipgloss.Width(rightHead)
	if gap < 1 {
		gap = 1
	}
	header := leftHead + strings.Repeat(" ", gap) + rightHead

	panelH := h - 4
	leftW := 26
	rightW := fullW - leftW - 1
	feeds := m.db.ListFeeds()
	arts := m.currentArticles()

	// Panneau gauche : Flux
	lInner := leftW - 4
	lTitle := sTitleDim.Render(fmt.Sprintf("Flux (%d)", len(feeds)))
	if !m.focusRight {
		lTitle = sTitleActive.Render(fmt.Sprintf("Flux (%d)", len(feeds)))
	}
	lRows := []string{lTitle, sRule.Render(strings.Repeat("─", lInner))}
	allLine := fmt.Sprintf(" %-*s %3d ", lInner-6, "Tous", m.db.TotalUnread())
	if m.feedIdx == 0 {
		if !m.focusRight {
			lRows = append(lRows, sSelAccent.Width(lInner).Render(allLine))
		} else {
			lRows = append(lRows, sSelRow.Width(lInner).Render(allLine))
		}
	} else {
		lRows = append(lRows, sMuted.Render(allLine))
	}
	for i, f := range feeds {
		line := fmt.Sprintf(" %-*s %3d ", lInner-6, truncateStr(f.Name, lInner-6), f.UnreadCount)
		if m.feedIdx == i+1 {
			if !m.focusRight {
				lRows = append(lRows, sSelAccent.Width(lInner).Render(line))
			} else {
				lRows = append(lRows, sSelRow.Width(lInner).Render(line))
			}
		} else if f.UnreadCount > 0 {
			lRows = append(lRows, sText.Render(line))
		} else {
			lRows = append(lRows, sMuted.Render(line))
		}
	}
	leftPane := panelStyle(leftW, panelH, !m.focusRight).Render(strings.Join(lRows, "\n"))

	// Panneau droit : Liste d'articles (haut) + Aperçu propre (bas)
	rInner := rightW - 4
	feedTitle := "Tous les flux"
	if m.feedIdx > 0 && m.feedIdx <= len(feeds) {
		feedTitle = feeds[m.feedIdx-1].Name
	}
	rTitle := sTitleDim.Render(feedTitle)
	if m.focusRight {
		rTitle = sTitleActive.Render(feedTitle)
	}
	listH := (panelH - 6) * 55 / 100
	if listH < 5 {
		listH = 5
	}
	rRows := []string{rTitle, sRule.Render(strings.Repeat("─", rInner))}

	if len(arts) == 0 {
		rRows = append(rRows, "", sMuted.Render("  Aucun article — appuie sur r pour synchroniser."))
	} else {
		start := 0
		if m.artIdx >= listH {
			start = m.artIdx - listH + 1
		}
		for i := start; i < len(arts) && len(rRows) < listH+2; i++ {
			a := arts[i]
			dot := sAccent.Render("●")
			st := sText
			if a.Read {
				dot = sMuted.Render("○")
				st = sMuted
			}
			star := " "
			if a.Starred {
				star = sPeach.Render("★")
			}
			tm := relTime(a.PublishedAt)
			maxT := rInner - 13 - len([]rune(tm))
			if maxT < 12 {
				maxT = 12
			}
			tTrunc := truncateStr(a.Title, maxT)
			pad := rInner - 7 - len([]rune(tTrunc)) - len([]rune(tm))
			if pad < 1 {
				pad = 1
			}
			line := fmt.Sprintf("%s%s %s%s%s", dot, star, st.Render(tTrunc), strings.Repeat(" ", pad), sMuted.Render(tm))
			if m.focusRight && i == m.artIdx {
				rRows = append(rRows, sSelRow.Width(rInner).Render("▸ "+line))
			} else {
				rRows = append(rRows, "  "+line)
			}
		}

		// Aperçu de l'article sélectionné
		cur := arts[m.artIdx]
		rRows = append(rRows, sRule.Render(strings.Repeat("─", rInner)))
		rRows = append(rRows, sIdentity.Render(truncateStr(cur.Title, rInner)))
		rRows = append(rRows, sMuted.Render(truncateStr(cur.FeedName+" · "+relTime(cur.PublishedAt)+" · "+cur.Link, rInner)))
		rRows = append(rRows, "")
		previewLines := strings.Split(wrapText(cur.Body, rInner), "\n")
		for _, pl := range previewLines {
			if len(rRows) >= panelH-2 {
				break
			}
			rRows = append(rRows, sText.Render(pl))
		}
	}
	rightPane := panelStyle(rightW, panelH, m.focusRight).Render(strings.Join(rRows, "\n"))

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
	hints := [][2]string{{"enter", "lire"}, {"o", "ouvrir"}, {"s", "favori"}, {"m", "lu"}, {"M", "tout lu"}, {"a", "flux"}, {"r", "sync"}, {"/", "filtrer"}, {"q", "quitter"}}
	var hParts []string
	for _, hi := range hints {
		hParts = append(hParts, sAccent.Render(hi[0])+" "+sMuted.Render(hi[1]))
	}
	footL := strings.Join(hParts, sMuted.Render(" · "))
	footR := sSuccess.Render("• ") + sMuted.Render(m.status)
	fGap := fullW - lipgloss.Width(footL) - lipgloss.Width(footR)
	if fGap < 2 {
		fGap = 2
	}
	footer := footL + strings.Repeat(" ", fGap) + footR

	return lipgloss.NewStyle().Padding(0, 1).Render(header + "\n" + body + "\n" + footer)
}
