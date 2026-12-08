package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	cBG0      = lipgloss.Color("#131016")
	cBG2      = lipgloss.Color("#2f2738")
	cFG0      = lipgloss.Color("#f3ece7")
	cFG1      = lipgloss.Color("#9e919b")
	cAccent   = lipgloss.Color("#ff7a3d")
	cIdentity = lipgloss.Color("#be7ef2")
	cSuccess  = lipgloss.Color("#7bc496")
	cDanger   = lipgloss.Color("#f25f5c")

	sBadge       = lipgloss.NewStyle().Background(cIdentity).Foreground(cBG0).Bold(true).Padding(0, 1)
	sTabActive   = lipgloss.NewStyle().Background(cAccent).Foreground(cBG0).Bold(true).Padding(0, 1)
	sTabInactive = lipgloss.NewStyle().Foreground(cFG1).Padding(0, 1)
	sTitle       = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sText        = lipgloss.NewStyle().Foreground(cFG0)
	sMuted       = lipgloss.NewStyle().Foreground(cFG1)
	sAccent      = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sOk          = lipgloss.NewStyle().Foreground(cSuccess).Bold(true)
	sDanger      = lipgloss.NewStyle().Foreground(cDanger).Bold(true)
	sRule        = lipgloss.NewStyle().Foreground(cBG2)
	sSel         = lipgloss.NewStyle().Background(cBG2).Foreground(cFG0).Bold(true)
)

type audioNode struct {
	ID      string
	Name    string
	Vol     int // 0..150
	Muted   bool
	Default bool
}

var (
	reNodeLine = regexp.MustCompile(`^\s*[│├└─\s]*(\*)?\s*(\d+)\.\s+(.+?)\s+\[vol:\s*([0-9.]+)(\s+MUTED)?\]`)
	reStream   = regexp.MustCompile(`^\s*[│├└─\s]*(\d+)\.\s+(.+?)\s*$`)
)

func fetchAudioNodes() (sinks, sources, streams []audioNode, err error) {
	out, err := exec.Command("wpctl", "status").Output()
	if err != nil {
		return nil, nil, nil, err
	}
	section := ""
	inAudio := false
	for _, line := range strings.Split(string(out), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "Audio") {
			inAudio = true
			continue
		}
		if strings.HasPrefix(trim, "Video") || strings.HasPrefix(trim, "Settings") {
			inAudio = false
			continue
		}
		if !inAudio {
			continue
		}
		switch {
		case strings.Contains(trim, "Sinks:"):
			section = "sinks"
			continue
		case strings.Contains(trim, "Sources:"):
			section = "sources"
			continue
		case strings.Contains(trim, "Streams:"):
			section = "streams"
			continue
		case strings.Contains(trim, "Devices:") || strings.Contains(trim, "Filters:"):
			section = ""
			continue
		}
		if m := reNodeLine.FindStringSubmatch(line); m != nil {
			f, _ := strconv.ParseFloat(m[4], 64)
			nd := audioNode{
				ID:      m[2],
				Name:    strings.TrimSpace(m[3]),
				Vol:     int(f*100 + 0.5),
				Muted:   m[5] != "",
				Default: m[1] == "*",
			}
			switch section {
			case "sinks":
				sinks = append(sinks, nd)
			case "sources":
				sources = append(sources, nd)
			}
		} else if section == "streams" {
			if m := reStream.FindStringSubmatch(line); m != nil && !strings.Contains(m[2], ">") {
				vol, muted := getNodeVol(m[1])
				streams = append(streams, audioNode{ID: m[1], Name: strings.TrimSpace(m[2]), Vol: vol, Muted: muted})
			}
		}
	}
	return sinks, sources, streams, nil
}

func getNodeVol(id string) (int, bool) {
	out, err := exec.Command("wpctl", "get-volume", id).Output()
	if err != nil {
		return 100, false
	}
	s := string(out)
	muted := strings.Contains(s, "MUTED")
	fields := strings.Fields(s)
	if len(fields) >= 2 {
		if f, err := strconv.ParseFloat(fields[1], 64); err == nil {
			return int(f*100 + 0.5), muted
		}
	}
	return 100, muted
}

type tickMsg time.Time

func tickCmd() tea.Cmd { return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) }) }

type model struct {
	width, height          int
	tab, idx               int
	sinks, sources, streams []audioNode
	status                 string
}

func newModel() model {
	m := model{width: 96, height: 24, status: "PipeWire / WirePlumber"}
	m.refresh()
	return m
}

func (m *model) refresh() {
	s, src, st, err := fetchAudioNodes()
	if err != nil {
		m.status = "wpctl indisponible (PipeWire requis sous Linux)"
		return
	}
	m.sinks, m.sources, m.streams = s, src, st
}

func (m model) currentList() []audioNode {
	switch m.tab {
	case 1:
		return m.sources
	case 2:
		return m.streams
	default:
		return m.sinks
	}
}

func (m model) Init() tea.Cmd { return tickCmd() }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		m.refresh()
		return m, tickCmd()
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		list := m.currentList()
		if m.idx >= len(list) && len(list) > 0 {
			m.idx = len(list) - 1
		}
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			return m, tea.Quit
		case "1", "2", "3":
			m.tab = int(msg.String()[0] - '1')
			m.idx = 0
		case "tab":
			m.tab = (m.tab + 1) % 3
			m.idx = 0
		case "up", "k":
			if m.idx > 0 {
				m.idx--
			}
		case "down", "j":
			if m.idx < len(list)-1 {
				m.idx++
			}
		case "right", "l", "+":
			if len(list) > 0 {
				_ = exec.Command("wpctl", "set-volume", "-l", "1.5", list[m.idx].ID, "5%+").Run()
				m.refresh()
			}
		case "left", "h", "-":
			if len(list) > 0 {
				_ = exec.Command("wpctl", "set-volume", list[m.idx].ID, "5%-").Run()
				m.refresh()
			}
		case "m":
			if len(list) > 0 {
				_ = exec.Command("wpctl", "set-mute", list[m.idx].ID, "toggle").Run()
				m.refresh()
			}
		case " ", "enter":
			if len(list) > 0 && m.tab < 2 {
				_ = exec.Command("wpctl", "set-default", list[m.idx].ID).Run()
				m.status = "Par défaut : " + list[m.idx].Name
				m.refresh()
			}
		}
	}
	return m, nil
}

func renderSlider(vol int, muted bool, width int) string {
	if width < 10 {
		width = 10
	}
	clamped := vol
	if clamped > 100 {
		clamped = 100
	}
	filled := (clamped * width) / 100
	col := sAccent
	if muted {
		col = sMuted
	}
	bar := col.Render(strings.Repeat("━", filled)) + sRule.Render(strings.Repeat("─", width-filled))
	pct := fmt.Sprintf("%3d%%", vol)
	if muted {
		return bar + " " + sDanger.Render("MUTE")
	}
	return bar + " " + sText.Render(pct)
}

func (m model) View() string {
	w, h := m.width, m.height
	if w < 64 {
		w = 64
	}
	if h < 14 {
		h = 14
	}
	fullW := w - 2
	panelH := h - 4
	innerW := fullW - 4

	tabs := []string{"1 Sorties", "2 Entrées", "3 Applications"}
	var tViews []string
	for i, t := range tabs {
		if i == m.tab {
			tViews = append(tViews, sTabActive.Render(t))
		} else {
			tViews = append(tViews, sTabInactive.Render(t))
		}
	}
	header := sBadge.Render("APEAUDIO") + "  " + strings.Join(tViews, " ")

	list := m.currentList()
	rows := []string{sTitle.Render(tabs[m.tab][2:]), sRule.Render(strings.Repeat("─", innerW)), ""}
	if len(list) == 0 {
		rows = append(rows, sMuted.Render("  Aucun périphérique actif ("+m.status+")."))
	} else {
		sliderW := 24
		nameW := innerW - sliderW - 14
		if nameW < 14 {
			nameW = 14
		}
		for i, nd := range list {
			star := "  "
			if nd.Default {
				star = sOk.Render("★ ")
			}
			nm := nd.Name
			if len([]rune(nm)) > nameW {
				nm = string([]rune(nm)[:nameW-1]) + "…"
			}
			line := fmt.Sprintf("%s%-*s  %s", star, nameW, nm, renderSlider(nd.Vol, nd.Muted, sliderW))
			if i == m.idx {
				rows = append(rows, sSel.Width(innerW).Render("▸ "+line))
			} else {
				rows = append(rows, "  "+line)
			}
		}
	}

	pane := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Width(fullW - 2).Height(panelH - 2).Padding(0, 1).Render(strings.Join(rows, "\n"))
	footer := sAccent.Render("←→") + " " + sMuted.Render("volume ±5% · ") +
		sAccent.Render("m") + " " + sMuted.Render("mute · ") +
		sAccent.Render("space") + " " + sMuted.Render("par défaut · ") +
		sAccent.Render("1..3") + " " + sMuted.Render("onglets · ") +
		sAccent.Render("q") + " " + sMuted.Render("quitter")
	return lipgloss.NewStyle().Padding(0, 1).Render(header + "\n" + pane + "\n" + footer)
}

func main() {
	p := tea.NewProgram(newModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
