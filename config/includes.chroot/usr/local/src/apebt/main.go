package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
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
	titleStyle  = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	mutedStyle  = lipgloss.NewStyle().Foreground(colMuted)
	greenStyle  = lipgloss.NewStyle().Foreground(colGreen)
	redStyle    = lipgloss.NewStyle().Foreground(colRed)
	peachStyle  = lipgloss.NewStyle().Foreground(colPeach)
	lavStyle    = lipgloss.NewStyle().Foreground(colLav)
	pillOn      = lipgloss.NewStyle().Foreground(colBg).Background(colGreen).Bold(true).Padding(0, 1)
	pillOff     = lipgloss.NewStyle().Foreground(colBg).Background(colRed).Bold(true).Padding(0, 1)
	rowSelStyle = lipgloss.NewStyle().Background(colSurface).Foreground(colText).Bold(true)
	boxStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colBorder).Padding(1, 2)
)

type btDevice struct {
	MAC       string
	Name      string
	Connected bool
	Paired    bool
	Trusted   bool
	Battery   int // -1 si inconnu
}

type stateLoadedMsg struct {
	powered bool
	devices []btDevice
	err     error
}

type actionDoneMsg struct {
	msg string
	err error
}

type scanDoneMsg struct {
	err error
}

type tickMsg time.Time

type model struct {
	width    int
	height   int
	hasBT    bool
	powered  bool
	scanning bool
	busy     bool
	devices  []btDevice
	cursor   int
	spin     spinner.Model
	status   string
	errMsg   string
}

func newModel() model {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = lipgloss.NewStyle().Foreground(colAccent)

	_, err := exec.LookPath("bluetoothctl")
	return model{
		hasBT: err == nil,
		busy:  err == nil,
		spin:  sp,
	}
}

func (m model) Init() tea.Cmd {
	if !m.hasBT {
		return nil
	}
	return tea.Batch(m.spin.Tick, loadBTStateCmd(), tickRefresh())
}

func tickRefresh() tea.Cmd {
	return tea.Tick(3*time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// --- Commandes bluetoothctl ---

var batteryRe = regexp.MustCompile(`\((\d+)\)`)

func loadBTStateCmd() tea.Cmd {
	return func() tea.Msg {
		if _, err := exec.LookPath("bluetoothctl"); err != nil {
			return stateLoadedMsg{err: fmt.Errorf("bluetoothctl introuvable (BlueZ requis sur Linux)")}
		}

		powered := false
		if out, err := exec.Command("bluetoothctl", "show").Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if strings.Contains(line, "Powered: yes") {
					powered = true
					break
				}
			}
		}

		out, err := exec.Command("bluetoothctl", "devices").Output()
		if err != nil {
			return stateLoadedMsg{powered: powered, err: err}
		}

		var devs []btDevice
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if !strings.HasPrefix(line, "Device ") {
				continue
			}
			parts := strings.SplitN(strings.TrimPrefix(line, "Device "), " ", 2)
			if len(parts) < 2 {
				continue
			}
			mac := strings.TrimSpace(parts[0])
			name := strings.TrimSpace(parts[1])
			d := btDevice{MAC: mac, Name: name, Battery: -1}

			if infoOut, err := exec.Command("bluetoothctl", "info", mac).Output(); err == nil {
				for _, il := range strings.Split(string(infoOut), "\n") {
					il = strings.TrimSpace(il)
					switch {
					case strings.HasPrefix(il, "Connected: yes"):
						d.Connected = true
					case strings.HasPrefix(il, "Paired: yes"):
						d.Paired = true
					case strings.HasPrefix(il, "Trusted: yes"):
						d.Trusted = true
					case strings.HasPrefix(il, "Battery Percentage:"):
						if m := batteryRe.FindStringSubmatch(il); len(m) == 2 {
							if v, err := strconv.Atoi(m[1]); err == nil {
								d.Battery = v
							}
						}
					}
				}
			}
			devs = append(devs, d)
		}

		sort.Slice(devs, func(i, j int) bool {
			if devs[i].Connected != devs[j].Connected {
				return devs[i].Connected
			}
			if devs[i].Paired != devs[j].Paired {
				return devs[i].Paired
			}
			return strings.ToLower(devs[i].Name) < strings.ToLower(devs[j].Name)
		})

		return stateLoadedMsg{powered: powered, devices: devs}
	}
}

func togglePowerCmd(currentlyOn bool) tea.Cmd {
	return func() tea.Msg {
		arg := "on"
		label := "Bluetooth activé"
		if currentlyOn {
			arg = "off"
			label = "Bluetooth désactivé"
		}
		out, err := exec.Command("bluetoothctl", "power", arg).CombinedOutput()
		if err != nil {
			return actionDoneMsg{err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
		}
		return actionDoneMsg{msg: label}
	}
}

func scanCmd() tea.Cmd {
	return func() tea.Msg {
		cmd := exec.Command("bluetoothctl", "--timeout", "10", "scan", "on")
		err := cmd.Run()
		return scanDoneMsg{err: err}
	}
}

func toggleConnectCmd(d btDevice) tea.Cmd {
	return func() tea.Msg {
		if d.Connected {
			out, err := exec.Command("bluetoothctl", "disconnect", d.MAC).CombinedOutput()
			if err != nil {
				return actionDoneMsg{err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
			}
			return actionDoneMsg{msg: "Déconnecté : " + d.Name}
		}
		if !d.Paired {
			if out, err := exec.Command("bluetoothctl", "pair", d.MAC).CombinedOutput(); err != nil {
				return actionDoneMsg{err: fmt.Errorf("appairage : %s", strings.TrimSpace(string(out)))}
			}
		}
		out, err := exec.Command("bluetoothctl", "connect", d.MAC).CombinedOutput()
		if err != nil {
			return actionDoneMsg{err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
		}
		return actionDoneMsg{msg: "Connecté : " + d.Name}
	}
}

func toggleTrustCmd(d btDevice) tea.Cmd {
	return func() tea.Msg {
		sub := "trust"
		label := "Fiable : " + d.Name
		if d.Trusted {
			sub = "untrust"
			label = "Non fiable : " + d.Name
		}
		out, err := exec.Command("bluetoothctl", sub, d.MAC).CombinedOutput()
		if err != nil {
			return actionDoneMsg{err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
		}
		return actionDoneMsg{msg: label}
	}
}

func removeDeviceCmd(d btDevice) tea.Cmd {
	return func() tea.Msg {
		out, err := exec.Command("bluetoothctl", "remove", d.MAC).CombinedOutput()
		if err != nil {
			return actionDoneMsg{err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
		}
		return actionDoneMsg{msg: "Supprimé : " + d.Name}
	}
}

// --- Update ---

func (m *model) clampCursor() {
	if len(m.devices) == 0 {
		m.cursor = 0
		return
	}
	if m.cursor >= len(m.devices) {
		m.cursor = len(m.devices) - 1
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
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case tickMsg:
		if !m.hasBT {
			return m, nil
		}
		return m, tea.Batch(loadBTStateCmd(), tickRefresh())

	case stateLoadedMsg:
		m.busy = false
		m.powered = msg.powered
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		} else {
			m.devices = msg.devices
			m.errMsg = ""
		}
		m.clampCursor()
		return m, nil

	case scanDoneMsg:
		m.scanning = false
		if msg.err != nil {
			m.errMsg = "Scan interrompu"
		} else {
			m.status = "Scan terminé (" + time.Now().Format("15:04") + ")"
		}
		return m, loadBTStateCmd()

	case actionDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			m.status = ""
		} else {
			m.errMsg = ""
			m.status = msg.msg + " (" + time.Now().Format("15:04") + ")"
		}
		return m, loadBTStateCmd()

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		case "down", "j":
			if m.cursor < len(m.devices)-1 {
				m.cursor++
			}
			return m, nil
		case "r":
			if !m.hasBT {
				return m, nil
			}
			m.busy = true
			return m, loadBTStateCmd()
		case "p":
			if !m.hasBT {
				return m, nil
			}
			m.busy = true
			m.errMsg = ""
			return m, togglePowerCmd(m.powered)
		case "s":
			if !m.hasBT || m.scanning {
				return m, nil
			}
			m.scanning = true
			m.status = "Scan Bluetooth (10s)..."
			m.errMsg = ""
			return m, scanCmd()
		case "enter", " ":
			if m.hasBT && len(m.devices) > 0 && m.cursor < len(m.devices) {
				d := m.devices[m.cursor]
				m.busy = true
				m.status = "Action sur " + d.Name + "..."
				m.errMsg = ""
				return m, toggleConnectCmd(d)
			}
		case "t":
			if m.hasBT && len(m.devices) > 0 && m.cursor < len(m.devices) {
				d := m.devices[m.cursor]
				m.busy = true
				return m, toggleTrustCmd(d)
			}
		case "d":
			if m.hasBT && len(m.devices) > 0 && m.cursor < len(m.devices) {
				d := m.devices[m.cursor]
				m.busy = true
				return m, removeDeviceCmd(d)
			}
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

func (m model) View() string {
	w := m.width
	if w < 60 {
		w = 80
	}
	h := m.height
	if h < 16 {
		h = 24
	}
	innerW := w - 6
	if innerW > 92 {
		innerW = 92
	}

	powerBadge := pillOff.Render("OFF")
	if m.powered {
		powerBadge = pillOn.Render("ON")
	}

	spinStr := ""
	if m.scanning {
		spinStr = "  " + m.spin.View() + " " + peachStyle.Render("scan...")
	} else if m.busy {
		spinStr = "  " + m.spin.View()
	}

	header := titleStyle.Render("apebt") + "   " + powerBadge + spinStr

	maxRows := h - 9
	if maxRows < 6 {
		maxRows = 6
	}

	var body string
	if !m.hasBT {
		body = mutedStyle.Render("bluetoothctl non disponible sur cette machine (BlueZ requis sur Linux).")
	} else if len(m.devices) == 0 {
		if m.powered {
			body = mutedStyle.Render("Aucun périphérique Bluetooth connu.\nAppuyez sur s pour lancer un scan de 10 secondes.")
		} else {
			body = mutedStyle.Render("Bluetooth éteint. Appuyez sur p pour l'activer.")
		}
	} else {
		start := 0
		if m.cursor >= maxRows {
			start = m.cursor - maxRows + 1
		}
		end := start + maxRows
		if end > len(m.devices) {
			end = len(m.devices)
		}

		var lines []string
		for i := start; i < end; i++ {
			d := m.devices[i]
			dot := mutedStyle.Render("·")
			state := mutedStyle.Render("détecté")
			if d.Connected {
				dot = greenStyle.Render("●")
				state = greenStyle.Render("connecté")
			} else if d.Paired {
				dot = lavStyle.Render("○")
				state = lavStyle.Render("appairé")
			}

			trust := " "
			if d.Trusted {
				trust = peachStyle.Render("T")
			}

			bat := "    "
			if d.Battery >= 0 {
				b := fmt.Sprintf("%3d%%", d.Battery)
				if d.Battery <= 20 {
					bat = redStyle.Render(b)
				} else {
					bat = greenStyle.Render(b)
				}
			}

			row := fmt.Sprintf(" %s  %-26s  %s  %-10s  %s  %s",
				dot,
				truncate(d.Name, 26),
				mutedStyle.Render(d.MAC),
				state,
				trust,
				bat,
			)
			if i == m.cursor {
				row = rowSelStyle.Width(innerW - 4).Render(row)
			}
			lines = append(lines, row)
		}
		body = strings.Join(lines, "\n")
	}

	var statusLine string
	if m.errMsg != "" {
		statusLine = redStyle.Render("Erreur : " + truncate(m.errMsg, innerW-10))
	} else if m.status != "" {
		statusLine = greenStyle.Render(m.status)
	}

	help := "↑/↓ naviguer  •  Entrée connecter  •  p on/off  •  s scanner  •  t fiable  •  d supprimer  •  q quitter"

	content := header + "\n\n" + boxStyle.Width(innerW).Render(body) + "\n"
	if statusLine != "" {
		content += "\n" + statusLine
	}
	content += "\n" + mutedStyle.Render(help)

	return lipgloss.NewStyle().Padding(1, 2).Render(content)
}

func main() {
	p := tea.NewProgram(newModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "apebt: %v\n", err)
		os.Exit(1)
	}
}
