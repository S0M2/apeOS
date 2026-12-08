package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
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
	secHeaderStyle = lipgloss.NewStyle().Foreground(colLav).Bold(true)
)

type tabKind int

const (
	tabWifi tabKind = iota
	tabVPN
	tabPorts
)

type wifiNet struct {
	InUse    bool
	SSID     string
	Signal   int
	Security string
}

type vpnConn struct {
	Name   string
	Type   string
	Active bool
}

type ifaceInfo struct {
	Name string
	IPv4 string
	MAC  string
	Up   bool
}

type portEntry struct {
	Proto   string
	Addr    string
	Port    string
	Process string
}

// Messages
type wifiLoadedMsg struct {
	nets []wifiNet
	err  error
}
type vpnLoadedMsg struct {
	vpns   []vpnConn
	ifaces []ifaceInfo
	err    error
}
type portsLoadedMsg struct {
	ports []portEntry
	err   error
}
type actionDoneMsg struct {
	msg string
	err error
}

type model struct {
	width  int
	height int

	tab     tabKind
	cursor  int
	loading bool
	spin    spinner.Model
	status  string
	errMsg  string

	hasNmcli bool
	wifis    []wifiNet
	vpns     []vpnConn
	ifaces   []ifaceInfo
	ports    []portEntry

	// Modale mot de passe Wi-Fi
	pwdModal  bool
	pwdTarget string
	pwdInput  textinput.Model

	// Filtre Ports
	filtering   bool
	filterInput textinput.Model
}

func newModel() model {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = lipgloss.NewStyle().Foreground(colAccent)

	pi := textinput.New()
	pi.Placeholder = "Mot de passe Wi-Fi"
	pi.EchoMode = textinput.EchoPassword
	pi.EchoCharacter = '•'
	pi.CharLimit = 128
	pi.Width = 34

	fi := textinput.New()
	fi.Placeholder = "Filtrer port, protocole ou processus..."
	fi.CharLimit = 64
	fi.Width = 36

	_, nmErr := exec.LookPath("nmcli")

	return model{
		tab:         tabWifi,
		loading:     true,
		spin:        sp,
		hasNmcli:    nmErr == nil,
		pwdInput:    pi,
		filterInput: fi,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick, loadWifiCmd(false), loadVPNCmd(), loadPortsCmd())
}

// --- Commandes système ---

func splitNmcliEscaped(line string) []string {
	var fields []string
	var cur strings.Builder
	escaped := false
	for _, r := range line {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if r == ':' {
			fields = append(fields, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteRune(r)
	}
	fields = append(fields, cur.String())
	return fields
}

func loadWifiCmd(rescan bool) tea.Cmd {
	return func() tea.Msg {
		if _, err := exec.LookPath("nmcli"); err != nil {
			return wifiLoadedMsg{err: fmt.Errorf("nmcli introuvable (NetworkManager requis sur Linux)")}
		}
		if rescan {
			_ = exec.Command("nmcli", "dev", "wifi", "rescan").Run()
		}
		out, err := exec.Command("nmcli", "-t", "-f", "IN-USE,SSID,SIGNAL,SECURITY", "dev", "wifi", "list").Output()
		if err != nil {
			return wifiLoadedMsg{err: err}
		}
		seen := make(map[string]wifiNet)
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			parts := splitNmcliEscaped(line)
			if len(parts) < 4 {
				continue
			}
			ssid := strings.TrimSpace(parts[1])
			if ssid == "" {
				continue
			}
			sig, _ := strconv.Atoi(strings.TrimSpace(parts[2]))
			sec := strings.TrimSpace(parts[3])
			if sec == "" || sec == "--" {
				sec = "Ouvert"
			}
			n := wifiNet{
				InUse:    strings.TrimSpace(parts[0]) == "*",
				SSID:     ssid,
				Signal:   sig,
				Security: sec,
			}
			if prev, ok := seen[ssid]; !ok || n.InUse || (!prev.InUse && n.Signal > prev.Signal) {
				seen[ssid] = n
			}
		}
		nets := make([]wifiNet, 0, len(seen))
		for _, n := range seen {
			nets = append(nets, n)
		}
		sort.Slice(nets, func(i, j int) bool {
			if nets[i].InUse != nets[j].InUse {
				return nets[i].InUse
			}
			if nets[i].Signal != nets[j].Signal {
				return nets[i].Signal > nets[j].Signal
			}
			return nets[i].SSID < nets[j].SSID
		})
		return wifiLoadedMsg{nets: nets}
	}
}

func connectWifiCmd(ssid, password string) tea.Cmd {
	return func() tea.Msg {
		args := []string{"dev", "wifi", "connect", ssid}
		if password != "" {
			args = append(args, "password", password)
		}
		out, err := exec.Command("nmcli", args...).CombinedOutput()
		if err != nil {
			return actionDoneMsg{err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
		}
		return actionDoneMsg{msg: "Connecté à " + ssid}
	}
}

func disconnectWifiCmd(ssid string) tea.Cmd {
	return func() tea.Msg {
		out, err := exec.Command("nmcli", "con", "down", "id", ssid).CombinedOutput()
		if err != nil {
			return actionDoneMsg{err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
		}
		return actionDoneMsg{msg: "Déconnecté de " + ssid}
	}
}

func loadVPNCmd() tea.Cmd {
	return func() tea.Msg {
		var vpns []vpnConn
		if _, err := exec.LookPath("nmcli"); err == nil {
			out, err := exec.Command("nmcli", "-t", "-f", "NAME,TYPE,DEVICE", "con", "show").Output()
			if err == nil {
				for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
					if strings.TrimSpace(line) == "" {
						continue
					}
					parts := splitNmcliEscaped(line)
					if len(parts) < 3 {
						continue
					}
					typ := strings.ToLower(strings.TrimSpace(parts[1]))
					if typ == "vpn" || typ == "wireguard" || typ == "tun" {
						dev := strings.TrimSpace(parts[2])
						vpns = append(vpns, vpnConn{
							Name:   parts[0],
							Type:   typ,
							Active: dev != "" && dev != "--",
						})
					}
				}
			}
		}

		var ifaces []ifaceInfo
		netIfs, err := net.Interfaces()
		if err == nil {
			for _, nif := range netIfs {
				if nif.Flags&net.FlagLoopback != 0 {
					continue
				}
				addrs, _ := nif.Addrs()
				var ipv4 string
				for _, a := range addrs {
					if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
						ipv4 = ipnet.IP.String()
						break
					}
				}
				mac := nif.HardwareAddr.String()
				if ipv4 == "" && mac == "" {
					continue
				}
				ifaces = append(ifaces, ifaceInfo{
					Name: nif.Name,
					IPv4: ipv4,
					MAC:  mac,
					Up:   nif.Flags&net.FlagUp != 0,
				})
			}
			sort.Slice(ifaces, func(i, j int) bool {
				if (ifaces[i].IPv4 != "") != (ifaces[j].IPv4 != "") {
					return ifaces[i].IPv4 != ""
				}
				return ifaces[i].Name < ifaces[j].Name
			})
		}

		return vpnLoadedMsg{vpns: vpns, ifaces: ifaces}
	}
}

func toggleVPNCmd(v vpnConn) tea.Cmd {
	return func() tea.Msg {
		action := "up"
		verb := "Activé"
		if v.Active {
			action = "down"
			verb = "Désactivé"
		}
		out, err := exec.Command("nmcli", "con", action, "id", v.Name).CombinedOutput()
		if err != nil {
			return actionDoneMsg{err: fmt.Errorf("%s", strings.TrimSpace(string(out)))}
		}
		return actionDoneMsg{msg: verb + " : " + v.Name}
	}
}

func loadPortsCmd() tea.Cmd {
	return func() tea.Msg {
		if _, err := exec.LookPath("ss"); err == nil {
			out, err := exec.Command("ss", "-tulnpH").Output()
			if err != nil {
				return portsLoadedMsg{err: err}
			}
			return portsLoadedMsg{ports: parseSS(string(out))}
		}
		// Fallback macOS pour tests locaux
		if runtime.GOOS == "darwin" {
			out, err := exec.Command("lsof", "-i", "-P", "-n").Output()
			if err != nil {
				return portsLoadedMsg{err: err}
			}
			return portsLoadedMsg{ports: parseLsof(string(out))}
		}
		return portsLoadedMsg{err: fmt.Errorf("ss introuvable (iproute2 requis)")}
	}
}

func parseSS(out string) []portEntry {
	var res []portEntry
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		proto := strings.ToUpper(fields[0])
		local := fields[4]
		addr, port := splitHostPortLoose(local)
		proc := ""
		if len(fields) >= 7 {
			proc = extractSSProcess(strings.Join(fields[6:], " "))
		}
		res = append(res, portEntry{Proto: proto, Addr: addr, Port: port, Process: proc})
	}
	sortPorts(res)
	return res
}

func extractSSProcess(raw string) string {
	idx := strings.Index(raw, "((\"")
	if idx < 0 {
		return ""
	}
	rest := raw[idx+3:]
	end := strings.Index(rest, "\"")
	if end < 0 {
		return ""
	}
	return rest[:end]
}

func parseLsof(out string) []portEntry {
	seen := make(map[string]bool)
	var res []portEntry
	for i, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if i == 0 || !strings.Contains(line, "(LISTEN)") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 9 {
			continue
		}
		proc := fields[0]
		proto := strings.ToUpper(fields[7])
		name := fields[8]
		addr, port := splitHostPortLoose(name)
		key := proto + "|" + addr + "|" + port + "|" + proc
		if seen[key] {
			continue
		}
		seen[key] = true
		res = append(res, portEntry{Proto: proto, Addr: addr, Port: port, Process: proc})
	}
	sortPorts(res)
	return res
}

func splitHostPortLoose(s string) (string, string) {
	idx := strings.LastIndex(s, ":")
	if idx < 0 {
		return s, ""
	}
	return s[:idx], s[idx+1:]
}

func sortPorts(p []portEntry) {
	sort.Slice(p, func(i, j int) bool {
		pi, ei := strconv.Atoi(p[i].Port)
		pj, ej := strconv.Atoi(p[j].Port)
		if ei == nil && ej == nil && pi != pj {
			return pi < pj
		}
		return p[i].Port < p[j].Port
	})
}

func copyToClipboardCmd(val string) tea.Cmd {
	return func() tea.Msg {
		var cmd *exec.Cmd
		switch {
		case hasBin("wl-copy"):
			cmd = exec.Command("wl-copy")
		case hasBin("xclip"):
			cmd = exec.Command("xclip", "-selection", "clipboard")
		case hasBin("pbcopy"):
			cmd = exec.Command("pbcopy")
		default:
			return actionDoneMsg{err: fmt.Errorf("aucun utilitaire presse-papiers")}
		}
		cmd.Stdin = strings.NewReader(val)
		if err := cmd.Run(); err != nil {
			return actionDoneMsg{err: err}
		}
		return actionDoneMsg{msg: "Copié : " + val}
	}
}

func hasBin(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// --- Helpers modèle ---

func (m model) filteredPorts() []portEntry {
	q := strings.ToLower(strings.TrimSpace(m.filterInput.Value()))
	if q == "" {
		return m.ports
	}
	var out []portEntry
	for _, p := range m.ports {
		if strings.Contains(strings.ToLower(p.Port), q) ||
			strings.Contains(strings.ToLower(p.Process), q) ||
			strings.Contains(strings.ToLower(p.Proto), q) ||
			strings.Contains(strings.ToLower(p.Addr), q) {
			out = append(out, p)
		}
	}
	return out
}

func (m model) currentListLen() int {
	switch m.tab {
	case tabWifi:
		return len(m.wifis)
	case tabVPN:
		return len(m.vpns) + len(m.ifaces)
	case tabPorts:
		return len(m.filteredPorts())
	}
	return 0
}

func (m *model) clampCursor() {
	n := m.currentListLen()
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
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case wifiLoadedMsg:
		m.loading = false
		if msg.err != nil {
			if m.tab == tabWifi {
				m.errMsg = msg.err.Error()
			}
		} else {
			m.wifis = msg.nets
			if m.tab == tabWifi {
				m.errMsg = ""
			}
		}
		m.clampCursor()
		return m, nil

	case vpnLoadedMsg:
		m.loading = false
		m.vpns = msg.vpns
		m.ifaces = msg.ifaces
		m.clampCursor()
		return m, nil

	case portsLoadedMsg:
		m.loading = false
		if msg.err != nil {
			if m.tab == tabPorts {
				m.errMsg = msg.err.Error()
			}
		} else {
			m.ports = msg.ports
			if m.tab == tabPorts {
				m.errMsg = ""
			}
		}
		m.clampCursor()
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
		return m, tea.Batch(loadWifiCmd(false), loadVPNCmd(), loadPortsCmd())

	case tea.KeyMsg:
		// Modale mot de passe Wi-Fi
		if m.pwdModal {
			switch msg.String() {
			case "esc":
				m.pwdModal = false
				m.pwdInput.SetValue("")
				return m, nil
			case "enter":
				pwd := m.pwdInput.Value()
				target := m.pwdTarget
				m.pwdModal = false
				m.pwdInput.SetValue("")
				m.loading = true
				m.status = "Connexion à " + target + "..."
				m.errMsg = ""
				return m, connectWifiCmd(target, pwd)
			}
			var cmd tea.Cmd
			m.pwdInput, cmd = m.pwdInput.Update(msg)
			return m, cmd
		}

		// Mode filtre Ports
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
			m.tab = tabWifi
			m.cursor = 0
			m.errMsg = ""
			return m, nil
		case "2":
			m.tab = tabVPN
			m.cursor = 0
			m.errMsg = ""
			return m, nil
		case "3":
			m.tab = tabPorts
			m.cursor = 0
			m.errMsg = ""
			return m, nil
		case "tab":
			m.tab = (m.tab + 1) % 3
			m.cursor = 0
			m.errMsg = ""
			return m, nil
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		case "down", "j":
			if m.cursor < m.currentListLen()-1 {
				m.cursor++
			}
			return m, nil
		case "r":
			m.loading = true
			m.status = "Actualisation..."
			m.errMsg = ""
			switch m.tab {
			case tabWifi:
				return m, loadWifiCmd(true)
			case tabVPN:
				return m, loadVPNCmd()
			case tabPorts:
				return m, loadPortsCmd()
			}
		case "/":
			if m.tab == tabPorts {
				m.filtering = true
				m.filterInput.Focus()
				return m, textinput.Blink
			}
		case "y":
			if m.tab == tabVPN && m.cursor >= len(m.vpns) {
				idx := m.cursor - len(m.vpns)
				if idx < len(m.ifaces) && m.ifaces[idx].IPv4 != "" {
					return m, copyToClipboardCmd(m.ifaces[idx].IPv4)
				}
			}
		case "d":
			if m.tab == tabWifi && len(m.wifis) > 0 && m.cursor < len(m.wifis) {
				w := m.wifis[m.cursor]
				if w.InUse {
					m.loading = true
					m.status = "Déconnexion..."
					return m, disconnectWifiCmd(w.SSID)
				}
			}
		case "enter", " ":
			switch m.tab {
			case tabWifi:
				if len(m.wifis) > 0 && m.cursor < len(m.wifis) {
					w := m.wifis[m.cursor]
					if w.InUse {
						return m, nil
					}
					if w.Security == "Ouvert" {
						m.loading = true
						m.status = "Connexion à " + w.SSID + "..."
						return m, connectWifiCmd(w.SSID, "")
					}
					m.pwdModal = true
					m.pwdTarget = w.SSID
					m.pwdInput.SetValue("")
					m.pwdInput.Focus()
					return m, textinput.Blink
				}
			case tabVPN:
				if m.cursor < len(m.vpns) {
					v := m.vpns[m.cursor]
					m.loading = true
					m.status = "Bascule " + v.Name + "..."
					return m, toggleVPNCmd(v)
				}
			}
		}
	}
	return m, nil
}

// --- View ---

func signalBars(sig int) string {
	var bars string
	switch {
	case sig >= 75:
		bars = "▂▄▆█"
	case sig >= 50:
		bars = "▂▄▆░"
	case sig >= 25:
		bars = "▂▄░░"
	default:
		bars = "▂░░░"
	}
	switch {
	case sig >= 70:
		return greenStyle.Render(bars)
	case sig >= 40:
		return peachStyle.Render(bars)
	default:
		return redStyle.Render(bars)
	}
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
	if w < 60 {
		w = 80
	}
	h := m.height
	if h < 18 {
		h = 24
	}
	innerW := w - 6
	if innerW > 96 {
		innerW = 96
	}

	// Header + Tabs
	t1, t2, t3 := tabIdleStyle.Render("1 Wi-Fi"), tabIdleStyle.Render("2 VPN & Interfaces"), tabIdleStyle.Render("3 Ports")
	switch m.tab {
	case tabWifi:
		t1 = tabActiveStyle.Render("1 Wi-Fi")
	case tabVPN:
		t2 = tabActiveStyle.Render("2 VPN & Interfaces")
	case tabPorts:
		t3 = tabActiveStyle.Render("3 Ports")
	}

	spinStr := ""
	if m.loading {
		spinStr = "  " + m.spin.View()
	}
	header := titleStyle.Render("apenet") + "   " + t1 + " " + t2 + " " + t3 + spinStr

	// Corps selon onglet
	maxRows := h - 9
	if maxRows < 6 {
		maxRows = 6
	}

	var body string
	switch m.tab {
	case tabWifi:
		body = m.viewWifi(innerW, maxRows)
	case tabVPN:
		body = m.viewVPN(innerW, maxRows)
	case tabPorts:
		body = m.viewPorts(innerW, maxRows)
	}

	// Status + Footer
	var statusLine string
	if m.errMsg != "" {
		statusLine = redStyle.Render("Erreur : " + truncate(m.errMsg, innerW-10))
	} else if m.status != "" {
		statusLine = greenStyle.Render(m.status)
	}

	var help string
	switch m.tab {
	case tabWifi:
		help = "↑/↓ naviguer  •  Entrée connecter  •  d déconnecter  •  r scanner  •  1/2/3 onglets  •  q quitter"
	case tabVPN:
		help = "↑/↓ naviguer  •  Entrée/Espace basculer VPN  •  y copier IP  •  r actualiser  •  q quitter"
	case tabPorts:
		help = "↑/↓ naviguer  •  / filtrer  •  r actualiser  •  1/2/3 onglets  •  q quitter"
	}

	content := header + "\n\n" + boxStyle.Width(innerW).Render(body) + "\n"
	if statusLine != "" {
		content += "\n" + statusLine
	}
	content += "\n" + mutedStyle.Render(help)

	if m.pwdModal {
		modal := modalStyle.Width(44).Render(
			titleStyle.Render("Connexion Wi-Fi") + "\n" +
				mutedStyle.Render("Réseau : ") + textStyle.Render(m.pwdTarget) + "\n\n" +
				m.pwdInput.View() + "\n\n" +
				mutedStyle.Render("Entrée valider  •  Esc annuler"),
		)
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, modal)
	}

	return lipgloss.NewStyle().Padding(1, 2).Render(content)
}

func (m model) viewWifi(w, maxRows int) string {
	if !m.hasNmcli {
		return mutedStyle.Render("nmcli non disponible sur cette machine (Linux / NetworkManager requis).\nLes onglets 2 (Interfaces) et 3 (Ports) restent utilisables localement.")
	}
	if len(m.wifis) == 0 {
		if m.loading {
			return mutedStyle.Render("Recherche des réseaux Wi-Fi...")
		}
		return mutedStyle.Render("Aucun réseau Wi-Fi détecté. Appuyez sur r pour scanner.")
	}

	start := 0
	if m.cursor >= maxRows {
		start = m.cursor - maxRows + 1
	}
	end := start + maxRows
	if end > len(m.wifis) {
		end = len(m.wifis)
	}

	var lines []string
	for i := start; i < end; i++ {
		n := m.wifis[i]
		dot := mutedStyle.Render("·")
		if n.InUse {
			dot = greenStyle.Render("●")
		}
		ssid := fmt.Sprintf("%-28s", truncate(n.SSID, 28))
		sig := fmt.Sprintf("%s %3d%%", signalBars(n.Signal), n.Signal)
		sec := mutedStyle.Render(truncate(n.Security, 16))
		row := fmt.Sprintf(" %s  %s  %s   %s", dot, ssid, sig, sec)
		if i == m.cursor {
			row = rowSelStyle.Width(w - 4).Render(row)
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n")
}

func (m model) viewVPN(w, maxRows int) string {
	var lines []string
	lines = append(lines, secHeaderStyle.Render("VPN & WireGuard"))
	if len(m.vpns) == 0 {
		lines = append(lines, mutedStyle.Render("  Aucun profil VPN configuré dans NetworkManager"))
	} else {
		for i, v := range m.vpns {
			dot := mutedStyle.Render("○")
			state := mutedStyle.Render("inactif")
			if v.Active {
				dot = greenStyle.Render("●")
				state = greenStyle.Render("actif")
			}
			row := fmt.Sprintf(" %s  %-26s  %-10s  %s", dot, truncate(v.Name, 26), mutedStyle.Render(v.Type), state)
			if i == m.cursor {
				row = rowSelStyle.Width(w - 4).Render(row)
			}
			lines = append(lines, row)
		}
	}

	lines = append(lines, "")
	lines = append(lines, secHeaderStyle.Render("Interfaces locales"))
	if len(m.ifaces) == 0 {
		lines = append(lines, mutedStyle.Render("  Aucune interface détectée"))
	} else {
		for j, inf := range m.ifaces {
			idx := len(m.vpns) + j
			dot := mutedStyle.Render("○")
			if inf.Up && inf.IPv4 != "" {
				dot = greenStyle.Render("●")
			}
			ip := inf.IPv4
			if ip == "" {
				ip = "—"
			}
			mac := inf.MAC
			if mac == "" {
				mac = "—"
			}
			row := fmt.Sprintf(" %s  %-12s  %-16s  %s", dot, truncate(inf.Name, 12), ip, mutedStyle.Render(mac))
			if idx == m.cursor {
				row = rowSelStyle.Width(w - 4).Render(row)
			}
			lines = append(lines, row)
		}
	}

	if len(lines) > maxRows {
		lines = lines[:maxRows]
	}
	return strings.Join(lines, "\n")
}

func (m model) viewPorts(w, maxRows int) string {
	var lines []string
	if m.filtering || m.filterInput.Value() != "" {
		lines = append(lines, lavStyle.Render("/ ")+m.filterInput.View(), "")
		maxRows -= 2
	}
	ports := m.filteredPorts()
	if len(ports) == 0 {
		lines = append(lines, mutedStyle.Render("Aucun port en écoute."))
		return strings.Join(lines, "\n")
	}

	head := mutedStyle.Render(fmt.Sprintf(" %-6s  %-8s  %-22s  %s", "PROTO", "PORT", "ADRESSE", "PROCESSUS"))
	lines = append(lines, head)
	maxRows--
	if maxRows < 3 {
		maxRows = 3
	}

	start := 0
	if m.cursor >= maxRows {
		start = m.cursor - maxRows + 1
	}
	end := start + maxRows
	if end > len(ports) {
		end = len(ports)
	}

	for i := start; i < end; i++ {
		p := ports[i]
		proc := p.Process
		if proc == "" {
			proc = "—"
		}
		row := fmt.Sprintf(" %-6s  %-8s  %-22s  %s",
			lavStyle.Render(fmt.Sprintf("%-6s", p.Proto)),
			peachStyle.Render(fmt.Sprintf("%-8s", p.Port)),
			truncate(p.Addr, 22),
			truncate(proc, 24),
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
		fmt.Fprintf(os.Stderr, "apenet: %v\n", err)
		os.Exit(1)
	}
}
