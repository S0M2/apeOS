package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Palette Dusk Gibbon
var (
	colBg      = lipgloss.Color("#131016")
	colSurface = lipgloss.Color("#1d1822")
	colBorder  = lipgloss.Color("#2f2738")
	colText    = lipgloss.Color("#f3ece7")
	colMuted   = lipgloss.Color("#9e919b")
	colAccent  = lipgloss.Color("#ff7a3d")
	colLav     = lipgloss.Color("#be7ef2")
	colPeach   = lipgloss.Color("#f5a97f")
	colGreen   = lipgloss.Color("#7bc496")
	colRed     = lipgloss.Color("#f25f5c")
)

var (
	titleStyle     = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	mutedStyle     = lipgloss.NewStyle().Foreground(colMuted)
	greenStyle     = lipgloss.NewStyle().Foreground(colGreen)
	redStyle       = lipgloss.NewStyle().Foreground(colRed)
	peachStyle     = lipgloss.NewStyle().Foreground(colPeach)
	lavStyle       = lipgloss.NewStyle().Foreground(colLav)
	tabActiveStyle = lipgloss.NewStyle().Foreground(colBg).Background(colAccent).Bold(true).Padding(0, 1)
	tabIdleStyle   = lipgloss.NewStyle().Foreground(colMuted).Padding(0, 1)
	rowSelStyle    = lipgloss.NewStyle().Background(colSurface).Foreground(colText).Bold(true)
	boxStyle       = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colBorder).Padding(1, 2)
)

type tabKind int

const (
	tabProcs tabKind = iota
	tabServices
)

type procItem struct {
	PID  int
	CPU  float64
	Mem  float64
	Name string
}

type svcItem struct {
	Unit   string
	Active string
	Sub    string
	Desc   string
}

type sysStats struct {
	MemUsedMB  int
	MemTotalMB int
	LoadAvg    string
}

type refreshMsg struct {
	stats    sysStats
	procs    []procItem
	services []svcItem
}

type logsLoadedMsg struct {
	unit string
	body string
	err  error
}

type actionDoneMsg struct {
	msg string
	err error
}

type tickMsg time.Time

type model struct {
	width   int
	height  int
	tab     tabKind
	cursor  int
	sortMem bool

	hasSystemd bool
	stats      sysStats
	procs      []procItem
	services   []svcItem

	filtering   bool
	filterInput textinput.Model

	showLogs bool
	logsUnit string
	logsVP   viewport.Model

	status string
	errMsg string
}

func newModel() model {
	fi := textinput.New()
	fi.Placeholder = "Filtrer..."
	fi.CharLimit = 64
	fi.Width = 34

	_, err := exec.LookPath("systemctl")
	return model{
		tab:         tabProcs,
		hasSystemd:  err == nil,
		filterInput: fi,
		logsVP:      viewport.New(76, 16),
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(loadSnapshotCmd(m.hasSystemd), tickCmd())
}

func tickCmd() tea.Cmd {
	return tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// --- Collecte système ---

func readSysStats() sysStats {
	var st sysStats
	if runtime.GOOS == "linux" {
		if b, err := os.ReadFile("/proc/meminfo"); err == nil {
			var totalKB, availKB int
			for _, line := range strings.Split(string(b), "\n") {
				f := strings.Fields(line)
				if len(f) < 2 {
					continue
				}
				switch f[0] {
				case "MemTotal:":
					totalKB, _ = strconv.Atoi(f[1])
				case "MemAvailable:":
					availKB, _ = strconv.Atoi(f[1])
				}
			}
			if totalKB > 0 {
				st.MemTotalMB = totalKB / 1024
				st.MemUsedMB = (totalKB - availKB) / 1024
			}
		}
		if b, err := os.ReadFile("/proc/loadavg"); err == nil {
			f := strings.Fields(string(b))
			if len(f) >= 3 {
				st.LoadAvg = f[0] + " " + f[1] + " " + f[2]
			}
		}
		return st
	}
	// Fallback macOS
	if out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output(); err == nil {
		s := strings.Trim(strings.TrimSpace(string(out)), "{}")
		st.LoadAvg = strings.TrimSpace(s)
	}
	return st
}

func readProcs() []procItem {
	var cmd *exec.Cmd
	if runtime.GOOS == "linux" {
		cmd = exec.Command("ps", "-eo", "pid,pcpu,pmem,comm", "--no-headers")
	} else {
		cmd = exec.Command("ps", "-eo", "pid,pcpu,pmem,comm")
	}
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var procs []procItem
	for i, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if runtime.GOOS != "linux" && i == 0 {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		cpu, _ := strconv.ParseFloat(strings.ReplaceAll(f[1], ",", "."), 64)
		mem, _ := strconv.ParseFloat(strings.ReplaceAll(f[2], ",", "."), 64)
		name := strings.Join(f[3:], " ")
		if idx := strings.LastIndex(name, "/"); idx >= 0 && idx < len(name)-1 {
			name = name[idx+1:]
		}
		procs = append(procs, procItem{PID: pid, CPU: cpu, Mem: mem, Name: name})
	}
	return procs
}

func readServices() []svcItem {
	out, err := exec.Command("systemctl", "list-units", "--type=service", "--all", "--no-pager", "--no-legend", "--plain").Output()
	if err != nil {
		return nil
	}
	var res []svcItem
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		unit := strings.TrimSuffix(f[0], ".service")
		active := f[2]
		sub := f[3]
		desc := ""
		if len(f) > 4 {
			desc = strings.Join(f[4:], " ")
		}
		res = append(res, svcItem{Unit: unit, Active: active, Sub: sub, Desc: desc})
	}
	sort.Slice(res, func(i, j int) bool {
		rank := func(s svcItem) int {
			switch s.Active {
			case "failed":
				return 0
			case "active":
				return 1
			default:
				return 2
			}
		}
		ri, rj := rank(res[i]), rank(res[j])
		if ri != rj {
			return ri < rj
		}
		return res[i].Unit < res[j].Unit
	})
	return res
}

func loadSnapshotCmd(hasSystemd bool) tea.Cmd {
	return func() tea.Msg {
		var svcs []svcItem
		if hasSystemd {
			svcs = readServices()
		}
		return refreshMsg{
			stats:    readSysStats(),
			procs:    readProcs(),
			services: svcs,
		}
	}
}

func killProcCmd(pid int, name string, force bool) tea.Cmd {
	return func() tea.Msg {
		sig := syscall.SIGTERM
		label := "SIGTERM"
		if force {
			sig = syscall.SIGKILL
			label = "SIGKILL"
		}
		if err := syscall.Kill(pid, sig); err != nil {
			return actionDoneMsg{err: err}
		}
		return actionDoneMsg{msg: fmt.Sprintf("%s envoyé à %s (%d)", label, name, pid)}
	}
}

func systemctlCmd(action, unit string) tea.Cmd {
	return func() tea.Msg {
		out, err := exec.Command("systemctl", action, unit+".service").CombinedOutput()
		if err != nil {
			// Essai avec pkexec si permission refusée
			out2, err2 := exec.Command("pkexec", "systemctl", action, unit+".service").CombinedOutput()
			if err2 != nil {
				msg := strings.TrimSpace(string(out2))
				if msg == "" {
					msg = strings.TrimSpace(string(out))
				}
				return actionDoneMsg{err: fmt.Errorf("%s", msg)}
			}
		}
		return actionDoneMsg{msg: fmt.Sprintf("%s : %s", action, unit)}
	}
}

func loadJournalCmd(unit string) tea.Cmd {
	return func() tea.Msg {
		out, err := exec.Command("journalctl", "-u", unit+".service", "-n", "80", "--no-pager").CombinedOutput()
		if err != nil {
			return logsLoadedMsg{unit: unit, err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
		}
		body := strings.TrimRight(string(out), "\n")
		if body == "" {
			body = "(aucun journal)"
		}
		return logsLoadedMsg{unit: unit, body: body}
	}
}

// --- Filtres & helpers ---

func (m model) filteredProcs() []procItem {
	q := strings.ToLower(strings.TrimSpace(m.filterInput.Value()))
	var out []procItem
	for _, p := range m.procs {
		if q == "" || strings.Contains(strings.ToLower(p.Name), q) || strings.Contains(strconv.Itoa(p.PID), q) {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if m.sortMem {
			if out[i].Mem != out[j].Mem {
				return out[i].Mem > out[j].Mem
			}
			return out[i].CPU > out[j].CPU
		}
		if out[i].CPU != out[j].CPU {
			return out[i].CPU > out[j].CPU
		}
		return out[i].Mem > out[j].Mem
	})
	return out
}

func (m model) filteredServices() []svcItem {
	q := strings.ToLower(strings.TrimSpace(m.filterInput.Value()))
	if q == "" {
		return m.services
	}
	var out []svcItem
	for _, s := range m.services {
		if strings.Contains(strings.ToLower(s.Unit), q) ||
			strings.Contains(strings.ToLower(s.Desc), q) ||
			strings.Contains(strings.ToLower(s.Active), q) {
			out = append(out, s)
		}
	}
	return out
}

func (m model) currentLen() int {
	if m.tab == tabProcs {
		return len(m.filteredProcs())
	}
	return len(m.filteredServices())
}

func (m *model) clampCursor() {
	n := m.currentLen()
	if n == 0 {
		m.cursor = 0
		return
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

// --- Update ---

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		w := m.width - 10
		if w < 40 {
			w = 40
		}
		if w > 100 {
			w = 100
		}
		h := m.height - 10
		if h < 8 {
			h = 8
		}
		m.logsVP.Width = w
		m.logsVP.Height = h
		return m, nil

	case tickMsg:
		if m.showLogs {
			return m, tickCmd()
		}
		return m, tea.Batch(loadSnapshotCmd(m.hasSystemd), tickCmd())

	case refreshMsg:
		m.stats = msg.stats
		m.procs = msg.procs
		m.services = msg.services
		m.clampCursor()
		return m, nil

	case logsLoadedMsg:
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.showLogs = true
		m.logsUnit = msg.unit
		m.logsVP.SetContent(msg.body)
		m.logsVP.GotoBottom()
		return m, nil

	case actionDoneMsg:
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			m.status = ""
		} else {
			m.errMsg = ""
			m.status = msg.msg + " (" + time.Now().Format("15:04") + ")"
		}
		return m, loadSnapshotCmd(m.hasSystemd)

	case tea.KeyMsg:
		if m.showLogs {
			switch msg.String() {
			case "esc", "q", "l":
				m.showLogs = false
				return m, nil
			case "r":
				return m, loadJournalCmd(m.logsUnit)
			}
			var cmd tea.Cmd
			m.logsVP, cmd = m.logsVP.Update(msg)
			return m, cmd
		}

		if m.filtering {
			switch msg.String() {
			case "esc":
				m.filtering = false
				m.filterInput.SetValue("")
				m.filterInput.Blur()
				m.clampCursor()
				return m, nil
			case "enter":
				m.filtering = false
				m.filterInput.Blur()
				m.clampCursor()
				return m, nil
			}
			var cmd tea.Cmd
			m.filterInput, cmd = m.filterInput.Update(msg)
			m.clampCursor()
			return m, cmd
		}

		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "1":
			m.tab = tabProcs
			m.cursor = 0
			m.errMsg = ""
			return m, nil
		case "2":
			m.tab = tabServices
			m.cursor = 0
			m.errMsg = ""
			return m, nil
		case "tab":
			m.tab = (m.tab + 1) % 2
			m.cursor = 0
			m.errMsg = ""
			return m, nil
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		case "down", "j":
			if m.cursor < m.currentLen()-1 {
				m.cursor++
			}
			return m, nil
		case "/":
			m.filtering = true
			m.filterInput.Focus()
			return m, textinput.Blink
		case "c":
			if m.tab == tabProcs {
				m.sortMem = false
				return m, nil
			}
		case "m":
			if m.tab == tabProcs {
				m.sortMem = true
				return m, nil
			}
		case "x":
			if m.tab == tabProcs {
				ps := m.filteredProcs()
				if m.cursor < len(ps) {
					p := ps[m.cursor]
					return m, killProcCmd(p.PID, p.Name, false)
				}
			}
		case "X":
			if m.tab == tabProcs {
				ps := m.filteredProcs()
				if m.cursor < len(ps) {
					p := ps[m.cursor]
					return m, killProcCmd(p.PID, p.Name, true)
				}
			}
		case "s":
			if m.tab == tabServices && m.hasSystemd {
				svcs := m.filteredServices()
				if m.cursor < len(svcs) {
					sv := svcs[m.cursor]
					act := "start"
					if sv.Active == "active" {
						act = "stop"
					}
					return m, systemctlCmd(act, sv.Unit)
				}
			}
		case "R":
			if m.tab == tabServices && m.hasSystemd {
				svcs := m.filteredServices()
				if m.cursor < len(svcs) {
					return m, systemctlCmd("restart", svcs[m.cursor].Unit)
				}
			}
		case "enter", "l":
			if m.tab == tabServices && m.hasSystemd {
				svcs := m.filteredServices()
				if m.cursor < len(svcs) {
					return m, loadJournalCmd(svcs[m.cursor].Unit)
				}
			}
		case "r":
			return m, loadSnapshotCmd(m.hasSystemd)
		}
	}
	return m, nil
}

// --- View ---

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

func memBar(used, total, width int) string {
	if total <= 0 {
		return ""
	}
	pct := float64(used) / float64(total)
	if pct > 1 {
		pct = 1
	}
	filled := int(pct * float64(width))
	bar := strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
	col := greenStyle
	if pct > 0.85 {
		col = redStyle
	} else if pct > 0.65 {
		col = peachStyle
	}
	return col.Render(bar) + mutedStyle.Render(fmt.Sprintf(" %d/%d MiB", used, total))
}

func (m model) View() string {
	w := m.width
	if w < 64 {
		w = 84
	}
	h := m.height
	if h < 18 {
		h = 24
	}
	innerW := w - 6
	if innerW > 102 {
		innerW = 102
	}

	if m.showLogs {
		header := titleStyle.Render("apemon") + "   " + lavStyle.Render("Journal : "+m.logsUnit)
		help := mutedStyle.Render("↑/↓ défiler  •  r actualiser  •  Esc retour")
		return lipgloss.NewStyle().Padding(1, 2).Render(
			header + "\n\n" + boxStyle.Width(innerW).Render(m.logsVP.View()) + "\n\n" + help,
		)
	}

	t1, t2 := tabIdleStyle.Render("1 Processus"), tabIdleStyle.Render("2 Services")
	if m.tab == tabProcs {
		t1 = tabActiveStyle.Render("1 Processus")
	} else {
		t2 = tabActiveStyle.Render("2 Services")
	}

	meta := ""
	if m.stats.MemTotalMB > 0 {
		meta += "   RAM " + memBar(m.stats.MemUsedMB, m.stats.MemTotalMB, 12)
	}
	if m.stats.LoadAvg != "" {
		meta += "   " + mutedStyle.Render("Load "+m.stats.LoadAvg)
	}

	header := titleStyle.Render("apemon") + "   " + t1 + " " + t2 + meta

	maxRows := h - 9
	if maxRows < 6 {
		maxRows = 6
	}

	var body string
	if m.tab == tabProcs {
		body = m.viewProcs(innerW, maxRows)
	} else {
		body = m.viewServices(innerW, maxRows)
	}

	var statusLine string
	if m.errMsg != "" {
		statusLine = redStyle.Render("Erreur : " + truncate(m.errMsg, innerW-10))
	} else if m.status != "" {
		statusLine = greenStyle.Render(m.status)
	}

	var help string
	if m.tab == tabProcs {
		help = "↑/↓ naviguer  •  c tri CPU  •  m tri RAM  •  / filtrer  •  x SIGTERM  •  X SIGKILL  •  1/2 onglets  •  q quitter"
	} else {
		help = "↑/↓ naviguer  •  / filtrer  •  s start/stop  •  R restart  •  Entrée/l journal  •  1/2 onglets  •  q quitter"
	}

	content := header + "\n\n" + boxStyle.Width(innerW).Render(body) + "\n"
	if statusLine != "" {
		content += "\n" + statusLine
	}
	content += "\n" + mutedStyle.Render(help)

	return lipgloss.NewStyle().Padding(1, 2).Render(content)
}

func (m model) viewProcs(w, maxRows int) string {
	var lines []string
	if m.filtering || m.filterInput.Value() != "" {
		lines = append(lines, lavStyle.Render("/ ")+m.filterInput.View(), "")
		maxRows -= 2
	}

	ps := m.filteredProcs()
	if len(ps) == 0 {
		lines = append(lines, mutedStyle.Render("Aucun processus correspondant."))
		return strings.Join(lines, "\n")
	}

	cpuH, memH := "CPU%", "MEM%"
	if m.sortMem {
		memH = "MEM%▼"
	} else {
		cpuH = "CPU%▼"
	}
	lines = append(lines, mutedStyle.Render(fmt.Sprintf(" %-8s  %-8s  %-8s  %s", "PID", cpuH, memH, "COMMANDE")))
	maxRows--
	if maxRows < 3 {
		maxRows = 3
	}

	start := 0
	if m.cursor >= maxRows {
		start = m.cursor - maxRows + 1
	}
	end := start + maxRows
	if end > len(ps) {
		end = len(ps)
	}

	for i := start; i < end; i++ {
		p := ps[i]
		cpuCol := greenStyle
		if p.CPU >= 50 {
			cpuCol = redStyle
		} else if p.CPU >= 15 {
			cpuCol = peachStyle
		}
		row := fmt.Sprintf(" %-8d  %s  %s  %s",
			p.PID,
			cpuCol.Render(fmt.Sprintf("%6.1f%% ", p.CPU)),
			lavStyle.Render(fmt.Sprintf("%6.1f%% ", p.Mem)),
			truncate(p.Name, w-34),
		)
		if i == m.cursor {
			row = rowSelStyle.Width(w - 4).Render(row)
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n")
}

func (m model) viewServices(w, maxRows int) string {
	if !m.hasSystemd {
		return mutedStyle.Render("systemctl non disponible sur cette machine (Linux / systemd requis).")
	}

	var lines []string
	if m.filtering || m.filterInput.Value() != "" {
		lines = append(lines, lavStyle.Render("/ ")+m.filterInput.View(), "")
		maxRows -= 2
	}

	svcs := m.filteredServices()
	if len(svcs) == 0 {
		lines = append(lines, mutedStyle.Render("Aucun service trouvé."))
		return strings.Join(lines, "\n")
	}

	lines = append(lines, mutedStyle.Render(fmt.Sprintf("    %-28s  %-10s  %s", "SERVICE", "ÉTAT", "DESCRIPTION")))
	maxRows--
	if maxRows < 3 {
		maxRows = 3
	}

	start := 0
	if m.cursor >= maxRows {
		start = m.cursor - maxRows + 1
	}
	end := start + maxRows
	if end > len(svcs) {
		end = len(svcs)
	}

	for i := start; i < end; i++ {
		s := svcs[i]
		dot := mutedStyle.Render("○")
		st := mutedStyle.Render(fmt.Sprintf("%-10s", s.Active))
		switch s.Active {
		case "active":
			dot = greenStyle.Render("●")
			st = greenStyle.Render(fmt.Sprintf("%-10s", s.Active))
		case "failed":
			dot = redStyle.Render("✕")
			st = redStyle.Render(fmt.Sprintf("%-10s", s.Active))
		}
		descMax := w - 48
		if descMax < 12 {
			descMax = 12
		}
		row := fmt.Sprintf(" %s  %-28s  %s  %s",
			dot,
			truncate(s.Unit, 28),
			st,
			mutedStyle.Render(truncate(s.Desc, descMax)),
		)
		if i == m.cursor {
			row = rowSelStyle.Width(w - 4).Render(row)
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n")
}

func main() {
	p := tea.NewProgram(newModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "apemon: %v\n", err)
		os.Exit(1)
	}
}
