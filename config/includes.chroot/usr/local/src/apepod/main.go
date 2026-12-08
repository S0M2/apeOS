package main

import (
	"fmt"
	"os"
	"os/exec"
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
	textStyle      = lipgloss.NewStyle().Foreground(colText)
	greenStyle     = lipgloss.NewStyle().Foreground(colGreen)
	redStyle       = lipgloss.NewStyle().Foreground(colRed)
	peachStyle     = lipgloss.NewStyle().Foreground(colPeach)
	lavStyle       = lipgloss.NewStyle().Foreground(colLav)
	tabActiveStyle = lipgloss.NewStyle().Foreground(colBg).Background(colAccent).Bold(true).Padding(0, 1)
	tabIdleStyle   = lipgloss.NewStyle().Foreground(colMuted).Padding(0, 1)
	rowSelStyle    = lipgloss.NewStyle().Background(colSurface).Foreground(colText).Bold(true)
	boxStyle       = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colBorder).Padding(1, 2)
	modalStyle     = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colAccent).Background(colBg).Padding(1, 2)
)

type tabKind int

const (
	tabContainers tabKind = iota
	tabImages
)

type containerItem struct {
	ID      string
	Name    string
	Image   string
	Status  string
	Ports   string
	Running bool
}

type imageItem struct {
	ID   string
	Repo string
	Tag  string
	Size string
}

type dataLoadedMsg struct {
	containers []containerItem
	images     []imageItem
	err        error
}

type logsLoadedMsg struct {
	title string
	body  string
	err   error
}

type actionDoneMsg struct {
	msg string
	err error
}

type execDoneMsg struct {
	err error
}

type model struct {
	width   int
	height  int
	engine  string
	tab     tabKind
	cursor  int
	loading bool
	spin    spinner.Model
	status  string
	errMsg  string

	containers []containerItem
	images     []imageItem

	// Vue logs
	showLogs  bool
	logsTitle string
	logsVP    viewport.Model

	// Modale pull image
	pullModal bool
	pullInput textinput.Model
}

func detectEngine() string {
	if _, err := exec.LookPath("podman"); err == nil {
		return "podman"
	}
	if _, err := exec.LookPath("docker"); err == nil {
		return "docker"
	}
	return ""
}

func newModel() model {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = lipgloss.NewStyle().Foreground(colAccent)

	pi := textinput.New()
	pi.Placeholder = "ex: alpine:latest ou debian:trixie"
	pi.CharLimit = 128
	pi.Width = 38

	eng := detectEngine()
	return model{
		engine:    eng,
		tab:       tabContainers,
		loading:   eng != "",
		spin:      sp,
		pullInput: pi,
		logsVP:    viewport.New(76, 16),
	}
}

func (m model) Init() tea.Cmd {
	if m.engine == "" {
		return nil
	}
	return tea.Batch(m.spin.Tick, loadDataCmd(m.engine))
}

func loadDataCmd(engine string) tea.Cmd {
	return func() tea.Msg {
		cOut, cErr := exec.Command(engine, "ps", "-a", "--format", "{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}").CombinedOutput()
		if cErr != nil {
			return dataLoadedMsg{err: fmt.Errorf("%s", strings.TrimSpace(string(cOut)))}
		}
		var containers []containerItem
		for _, line := range strings.Split(strings.TrimSpace(string(cOut)), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			parts := strings.Split(line, "\t")
			for len(parts) < 5 {
				parts = append(parts, "")
			}
			st := strings.TrimSpace(parts[3])
			containers = append(containers, containerItem{
				ID:      strings.TrimSpace(parts[0]),
				Name:    strings.TrimSpace(parts[1]),
				Image:   strings.TrimSpace(parts[2]),
				Status:  st,
				Ports:   strings.TrimSpace(parts[4]),
				Running: strings.HasPrefix(strings.ToLower(st), "up"),
			})
		}

		iOut, _ := exec.Command(engine, "images", "--format", "{{.ID}}\t{{.Repository}}\t{{.Tag}}\t{{.Size}}").Output()
		var images []imageItem
		for _, line := range strings.Split(strings.TrimSpace(string(iOut)), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			parts := strings.Split(line, "\t")
			for len(parts) < 4 {
				parts = append(parts, "")
			}
			images = append(images, imageItem{
				ID:   strings.TrimSpace(parts[0]),
				Repo: strings.TrimSpace(parts[1]),
				Tag:  strings.TrimSpace(parts[2]),
				Size: strings.TrimSpace(parts[3]),
			})
		}

		return dataLoadedMsg{containers: containers, images: images}
	}
}

func containerActionCmd(engine, action, id, label string) tea.Cmd {
	return func() tea.Msg {
		args := []string{action, id}
		if action == "rm-force" {
			args = []string{"rm", "-f", id}
		}
		out, err := exec.Command(engine, args...).CombinedOutput()
		if err != nil {
			return actionDoneMsg{err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
		}
		return actionDoneMsg{msg: label}
	}
}

func loadLogsCmd(engine, id, name string) tea.Cmd {
	return func() tea.Msg {
		out, err := exec.Command(engine, "logs", "--tail", "120", id).CombinedOutput()
		if err != nil {
			return logsLoadedMsg{title: name, err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
		}
		body := strings.TrimRight(string(out), "\n")
		if body == "" {
			body = "(aucun log)"
		}
		return logsLoadedMsg{title: name, body: body}
	}
}

func pullImageCmd(engine, ref string) tea.Cmd {
	return func() tea.Msg {
		out, err := exec.Command(engine, "pull", ref).CombinedOutput()
		if err != nil {
			return actionDoneMsg{err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
		}
		return actionDoneMsg{msg: "Image téléchargée : " + ref}
	}
}

func (m model) currentLen() int {
	if m.tab == tabContainers {
		return len(m.containers)
	}
	return len(m.images)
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

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case dataLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		} else {
			m.containers = msg.containers
			m.images = msg.images
			m.errMsg = ""
		}
		m.clampCursor()
		return m, nil

	case logsLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.showLogs = true
		m.logsTitle = msg.title
		m.logsVP.SetContent(msg.body)
		m.logsVP.GotoBottom()
		return m, nil

	case actionDoneMsg:
		m.loading = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			m.status = ""
		} else {
			m.errMsg = ""
			m.status = msg.msg + " (" + time.Now().Format("15:04") + ")"
		}
		return m, loadDataCmd(m.engine)

	case execDoneMsg:
		if msg.err != nil {
			m.errMsg = "Shell terminé : " + msg.err.Error()
		}
		return m, loadDataCmd(m.engine)

	case tea.KeyMsg:
		if m.pullModal {
			switch msg.String() {
			case "esc":
				m.pullModal = false
				m.pullInput.SetValue("")
				return m, nil
			case "enter":
				ref := strings.TrimSpace(m.pullInput.Value())
				m.pullModal = false
				m.pullInput.SetValue("")
				if ref == "" {
					return m, nil
				}
				m.loading = true
				m.status = "Téléchargement de " + ref + "..."
				m.errMsg = ""
				return m, pullImageCmd(m.engine, ref)
			}
			var cmd tea.Cmd
			m.pullInput, cmd = m.pullInput.Update(msg)
			return m, cmd
		}

		if m.showLogs {
			switch msg.String() {
			case "esc", "q", "l":
				m.showLogs = false
				return m, nil
			case "r":
				if m.cursor < len(m.containers) {
					c := m.containers[m.cursor]
					m.loading = true
					return m, loadLogsCmd(m.engine, c.ID, c.Name)
				}
			}
			var cmd tea.Cmd
			m.logsVP, cmd = m.logsVP.Update(msg)
			return m, cmd
		}

		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "1":
			m.tab = tabContainers
			m.cursor = 0
			return m, nil
		case "2":
			m.tab = tabImages
			m.cursor = 0
			return m, nil
		case "tab":
			m.tab = (m.tab + 1) % 2
			m.cursor = 0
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
		case "r":
			if m.engine == "" {
				return m, nil
			}
			m.loading = true
			m.errMsg = ""
			return m, loadDataCmd(m.engine)
		case "p":
			if m.engine != "" && m.tab == tabImages {
				m.pullModal = true
				m.pullInput.SetValue("")
				m.pullInput.Focus()
				return m, textinput.Blink
			}
		case "s":
			if m.engine != "" && m.tab == tabContainers && m.cursor < len(m.containers) {
				c := m.containers[m.cursor]
				m.loading = true
				if c.Running {
					m.status = "Arrêt de " + c.Name + "..."
					return m, containerActionCmd(m.engine, "stop", c.ID, "Arrêté : "+c.Name)
				}
				m.status = "Démarrage de " + c.Name + "..."
				return m, containerActionCmd(m.engine, "start", c.ID, "Démarré : "+c.Name)
			}
		case "R":
			if m.engine != "" && m.tab == tabContainers && m.cursor < len(m.containers) {
				c := m.containers[m.cursor]
				m.loading = true
				m.status = "Redémarrage de " + c.Name + "..."
				return m, containerActionCmd(m.engine, "restart", c.ID, "Redémarré : "+c.Name)
			}
		case "l":
			if m.engine != "" && m.tab == tabContainers && m.cursor < len(m.containers) {
				c := m.containers[m.cursor]
				m.loading = true
				return m, loadLogsCmd(m.engine, c.ID, c.Name)
			}
		case "enter", "x":
			if m.engine != "" && m.tab == tabContainers && m.cursor < len(m.containers) {
				c := m.containers[m.cursor]
				if !c.Running {
					m.errMsg = "Le conteneur doit être démarré (s) avant d'ouvrir un shell."
					return m, nil
				}
				cmd := exec.Command(m.engine, "exec", "-it", c.ID, "/bin/sh")
				return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
					return execDoneMsg{err: err}
				})
			}
		case "d":
			if m.engine == "" {
				return m, nil
			}
			if m.tab == tabContainers && m.cursor < len(m.containers) {
				c := m.containers[m.cursor]
				m.loading = true
				return m, containerActionCmd(m.engine, "rm", c.ID, "Supprimé : "+c.Name)
			}
			if m.tab == tabImages && m.cursor < len(m.images) {
				im := m.images[m.cursor]
				m.loading = true
				return m, containerActionCmd(m.engine, "rmi", im.ID, "Image supprimée : "+im.Repo)
			}
		case "D":
			if m.engine != "" && m.tab == tabContainers && m.cursor < len(m.containers) {
				c := m.containers[m.cursor]
				m.loading = true
				return m, containerActionCmd(m.engine, "rm-force", c.ID, "Supprimé (force) : "+c.Name)
			}
		}
	}
	return m, nil
}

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
		header := titleStyle.Render("apepod") + "   " + lavStyle.Render("Logs : "+m.logsTitle)
		help := mutedStyle.Render("↑/↓ défiler  •  r actualiser  •  Esc retour")
		return lipgloss.NewStyle().Padding(1, 2).Render(
			header + "\n\n" + boxStyle.Width(innerW).Render(m.logsVP.View()) + "\n\n" + help,
		)
	}

	t1, t2 := tabIdleStyle.Render("1 Conteneurs"), tabIdleStyle.Render("2 Images")
	if m.tab == tabContainers {
		t1 = tabActiveStyle.Render("1 Conteneurs")
	} else {
		t2 = tabActiveStyle.Render("2 Images")
	}

	engLabel := mutedStyle.Render("(" + m.engine + ")")
	if m.engine == "" {
		engLabel = redStyle.Render("(absent)")
	}
	spinStr := ""
	if m.loading {
		spinStr = "  " + m.spin.View()
	}
	header := titleStyle.Render("apepod") + " " + engLabel + "   " + t1 + " " + t2 + spinStr

	maxRows := h - 9
	if maxRows < 6 {
		maxRows = 6
	}

	var body string
	if m.engine == "" {
		body = mutedStyle.Render("Podman (ou Docker) introuvable sur cette machine.")
	} else if m.tab == tabContainers {
		body = m.viewContainers(innerW, maxRows)
	} else {
		body = m.viewImages(innerW, maxRows)
	}

	var statusLine string
	if m.errMsg != "" {
		statusLine = redStyle.Render("Erreur : " + truncate(m.errMsg, innerW-10))
	} else if m.status != "" {
		statusLine = greenStyle.Render(m.status)
	}

	var help string
	if m.tab == tabContainers {
		help = "↑/↓ naviguer  •  s start/stop  •  R restart  •  l logs  •  Entrée shell  •  d/D rm  •  r maj  •  q quitter"
	} else {
		help = "↑/↓ naviguer  •  p pull image  •  d supprimer  •  r actualiser  •  1/2 onglets  •  q quitter"
	}

	content := header + "\n\n" + boxStyle.Width(innerW).Render(body) + "\n"
	if statusLine != "" {
		content += "\n" + statusLine
	}
	content += "\n" + mutedStyle.Render(help)

	if m.pullModal {
		modal := modalStyle.Width(48).Render(
			titleStyle.Render("Télécharger une image") + "\n\n" +
				m.pullInput.View() + "\n\n" +
				mutedStyle.Render("Entrée lancer  •  Esc annuler"),
		)
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, modal)
	}

	return lipgloss.NewStyle().Padding(1, 2).Render(content)
}

func (m model) viewContainers(w, maxRows int) string {
	if len(m.containers) == 0 {
		return mutedStyle.Render("Aucun conteneur. Lancez-en un avec podman run ou téléchargez une image (2).")
	}

	head := mutedStyle.Render(fmt.Sprintf("    %-20s  %-24s  %-22s  %s", "NOM", "IMAGE", "ÉTAT", "PORTS"))
	lines := []string{head}
	maxRows--
	if maxRows < 3 {
		maxRows = 3
	}

	start := 0
	if m.cursor >= maxRows {
		start = m.cursor - maxRows + 1
	}
	end := start + maxRows
	if end > len(m.containers) {
		end = len(m.containers)
	}

	for i := start; i < end; i++ {
		c := m.containers[i]
		dot := mutedStyle.Render("○")
		st := mutedStyle.Render(truncate(c.Status, 22))
		if c.Running {
			dot = greenStyle.Render("●")
			st = greenStyle.Render(truncate(c.Status, 22))
		}
		ports := c.Ports
		if ports == "" {
			ports = "—"
		}
		row := fmt.Sprintf(" %s  %-20s  %-24s  %-22s  %s",
			dot,
			truncate(c.Name, 20),
			lavStyle.Render(fmt.Sprintf("%-24s", truncate(c.Image, 24))),
			st,
			mutedStyle.Render(truncate(ports, 18)),
		)
		if i == m.cursor {
			row = rowSelStyle.Width(w - 4).Render(row)
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n")
}

func (m model) viewImages(w, maxRows int) string {
	if len(m.images) == 0 {
		return mutedStyle.Render("Aucune image locale. Appuyez sur p pour en télécharger une.")
	}

	head := mutedStyle.Render(fmt.Sprintf(" %-36s  %-16s  %-12s  %s", "DÉPÔT", "TAG", "TAILLE", "ID"))
	lines := []string{head}
	maxRows--
	if maxRows < 3 {
		maxRows = 3
	}

	start := 0
	if m.cursor >= maxRows {
		start = m.cursor - maxRows + 1
	}
	end := start + maxRows
	if end > len(m.images) {
		end = len(m.images)
	}

	for i := start; i < end; i++ {
		im := m.images[i]
		row := fmt.Sprintf(" %-36s  %-16s  %-12s  %s",
			truncate(im.Repo, 36),
			peachStyle.Render(fmt.Sprintf("%-16s", truncate(im.Tag, 16))),
			greenStyle.Render(fmt.Sprintf("%-12s", truncate(im.Size, 12))),
			mutedStyle.Render(truncate(im.ID, 12)),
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
		fmt.Fprintf(os.Stderr, "apepod: %v\n", err)
		os.Exit(1)
	}
}
