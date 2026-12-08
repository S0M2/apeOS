package main

import (
	"encoding/base64"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var wsIcons = []struct{ icon, label string }{
	{"󰆍", "Terminal"}, {"󰈹", "Web"}, {"󰓾", "Recon"}, {"󰒃", "Sécurité"},
	{"󰍛", "Forensics"}, {"󰝚", "Musique"}, {"󰈙", "Notes"}, {"󰘚", "Code"},
	{"󰇧", "Réseau"}, {"󰋜", "Accueil"}, {"󰚌", "Reverse"}, {"", "Aucune"},
}

var wsColors = []struct{ hex, label string }{
	{ColAccent, "Sunset Orange"}, {ColIdentity, "Royal Mauve"}, {ColSuccess, "Warm Sage"},
	{ColPeach, "Warm Peach"}, {ColDanger, "Coral Red"}, {ColFG0, "Warm Cream"},
}

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

type mainInputMode int

const (
	mInputNone mainInputMode = iota
	mInputTarget
	mInputDPI
	mInputWsName
	mInputWsAssign
	mInputTimerMin
)

type mainModel struct {
	width      int
	height     int
	tab        int
	wsList     []WorkspaceCfg
	wsSel      int
	clipSel    int
	status     string
	kernel     string
	mode       mainInputMode
	input      textinput.Model
	inputTitle string
	openTodo   bool
}

func newMainModel(startTab int) mainModel {
	kOut, _ := exec.Command("uname", "-srm").Output()
	return mainModel{
		width:  100,
		height: 30,
		tab:    startTab,
		wsList: loadWorkspaces(),
		status: "Prêt",
		kernel: strings.TrimSpace(string(kOut)),
	}
}

func (m mainModel) Init() tea.Cmd { return tickCmd() }

func (m mainModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		return m, tickCmd()

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.MouseMsg:
		if m.mode != mInputNone {
			return m, nil
		}
		if m.tab == 1 {
			if msg.Button == tea.MouseButtonWheelUp {
				m.wsSel = (m.wsSel + len(m.wsList) - 1) % len(m.wsList)
			} else if msg.Button == tea.MouseButtonWheelDown {
				m.wsSel = (m.wsSel + 1) % len(m.wsList)
			}
		} else if m.tab == 3 {
			items := loadClips()
			if len(items) > 0 {
				if msg.Button == tea.MouseButtonWheelUp && m.clipSel > 0 {
					m.clipSel--
				} else if msg.Button == tea.MouseButtonWheelDown && m.clipSel < len(items)-1 {
					m.clipSel++
				}
			}
		}
		return m, nil

	case tea.KeyMsg:
		if m.mode != mInputNone {
			switch msg.String() {
			case "esc":
				m.mode = mInputNone
				m.status = "Annulé"
				return m, nil
			case "enter":
				val := strings.TrimSpace(m.input.Value())
				switch m.mode {
				case mInputTarget:
					if val != "" {
						setTarget(val)
						m.status = "Cible : " + val
					}
				case mInputDPI:
					var d int
					if _, err := fmt.Sscanf(val, "%d", &d); err == nil && d >= 72 && d <= 240 {
						applyZoom(d)
						m.status = fmt.Sprintf("DPI %d appliqué", d)
					}
				case mInputWsName:
					if val != "" {
						m.wsList[m.wsSel].Name = strings.ToUpper(strings.ReplaceAll(val, ":", ""))
						m.status = "Nom modifié (s pour appliquer)"
					}
				case mInputWsAssign:
					if val == "-" || val == "none" {
						val = ""
					}
					m.wsList[m.wsSel].Assign = val
					m.status = "App mise à jour (s pour appliquer)"
				case mInputTimerMin:
					var mins float64
					if _, err := fmt.Sscanf(val, "%f", &mins); err == nil && mins > 0 {
						timerCountdown(mins)
						m.status = fmt.Sprintf("Timer %.0f min lancé", mins)
					}
				}
				m.mode = mInputNone
				return m, nil
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}

		switch msg.String() {
		case "ctrl+c", "q", "esc":
			return m, tea.Quit
		case "tab":
			m.tab = (m.tab + 1) % 5
			return m, nil
		case "shift+tab":
			m.tab = (m.tab + 4) % 5
			return m, nil
		case "1", "2", "3", "4", "5":
			m.tab = int(msg.String()[0] - '1')
			return m, nil
		}

		switch m.tab {
		case 0: // Dashboard
			switch msg.String() {
			case "t":
				m.mode = mInputTarget
				m.inputTitle = "IP ou domaine cible"
				m.input = newTextInput("ex: 10.10.10.5", getTarget())
				return m, textinput.Blink
			case "x":
				clearTarget()
				m.status = "Cible effacée"
			case "f":
				_ = exec.Command("setxkbmap", "fr").Run()
				m.status = "Clavier FR"
			case "u":
				_ = exec.Command("setxkbmap", "us").Run()
				m.status = "Clavier US"
			case "n":
				cmdNight()
				m.status = "Mode nuit basculé"
			case "z":
				m.mode = mInputDPI
				m.inputTitle = "Zoom DPI global (96, 100, 120, 144)"
				m.input = newTextInput("100", "100")
				return m, textinput.Blink
			case "l":
				cmdLock()
			case "p":
				cmdPicom()
				cmdPolybar()
				m.status = "Picom & Polybar relancés"
			case "o":
				m.openTodo = true
				return m, tea.Quit
			}

		case 1: // Bureaux
			switch msg.String() {
			case "up", "k":
				m.wsSel = (m.wsSel + len(m.wsList) - 1) % len(m.wsList)
			case "down", "j":
				m.wsSel = (m.wsSel + 1) % len(m.wsList)
			case "n":
				m.mode = mInputWsName
				m.inputTitle = fmt.Sprintf("Nom du bureau %d", m.wsList[m.wsSel].Num)
				m.input = newTextInput("TERM", m.wsList[m.wsSel].Name)
				return m, textinput.Blink
			case "i":
				idx := 0
				for i, ic := range wsIcons {
					if ic.icon == m.wsList[m.wsSel].Icon {
						idx = (i + 1) % len(wsIcons)
						break
					}
				}
				m.wsList[m.wsSel].Icon = wsIcons[idx].icon
				m.status = "Icône : " + wsIcons[idx].label
			case "c":
				idx := 0
				for i, c := range wsColors {
					if c.hex == m.wsList[m.wsSel].Color {
						idx = (i + 1) % len(wsColors)
						break
					}
				}
				m.wsList[m.wsSel].Color = wsColors[idx].hex
				m.status = "Couleur : " + wsColors[idx].label
			case "a":
				m.mode = mInputWsAssign
				m.inputTitle = "Classe X11 auto-assignée (ex: firefox-esr, '-' pour vide)"
				m.input = newTextInput("firefox-esr", m.wsList[m.wsSel].Assign)
				return m, textinput.Blink
			case "r":
				m.wsList = defaultWorkspaces()
				m.status = "Défauts restaurés (s pour appliquer)"
			case "s", "enter":
				saveAndApplyWorkspaces(m.wsList)
				m.status = "Bureaux appliqués"
			}

		case 2: // Chrono
			switch msg.String() {
			case " ", "enter":
				timerToggle()
				m.status = "Chrono basculé"
			case "p":
				timerCountdown(25)
				m.status = "Pomodoro 25 min"
			case "s":
				timerCountdown(15)
				m.status = "Session 15 min"
			case "b":
				timerCountdown(5)
				m.status = "Pause 5 min"
			case "m":
				m.mode = mInputTimerMin
				m.inputTitle = "Durée du compte à rebours (minutes)"
				m.input = newTextInput("10", "10")
				return m, textinput.Blink
			case "r":
				timerReset()
				m.status = "Chrono réinitialisé"
			}

		case 3: // Presse-papiers
			items := loadClips()
			if len(items) == 0 {
				if msg.String() == "g" {
					toggleClipPause()
					m.status = "Mode fantôme basculé"
				}
				return m, nil
			}
			if m.clipSel >= len(items) {
				m.clipSel = len(items) - 1
			}
			switch msg.String() {
			case "up", "k":
				if m.clipSel > 0 {
					m.clipSel--
				}
			case "down", "j":
				if m.clipSel < len(items)-1 {
					m.clipSel++
				}
			case "enter":
				copyClipboard(items[m.clipSel].Content)
				m.status = "Copié"
			case "p":
				items[m.clipSel].Pinned = !items[m.clipSel].Pinned
				saveClips(items)
				m.status = "Épingle basculée"
			case "d":
				items = append(items[:m.clipSel], items[m.clipSel+1:]...)
				saveClips(items)
				if m.clipSel >= len(items) && m.clipSel > 0 {
					m.clipSel--
				}
				m.status = "Entrée supprimée"
			case "b":
				enc := base64.StdEncoding.EncodeToString([]byte(items[m.clipSel].Content))
				copyClipboard(enc)
				m.status = "Base64 copié"
			case "g":
				toggleClipPause()
				m.status = "Mode fantôme basculé"
			case "w":
				saveClips(nil)
				m.clipSel = 0
				m.status = "Historique vidé"
			}
		}
	}
	return m, nil
}

func (m mainModel) View() string {
	w, h := m.width, m.height
	if w < 54 {
		w = 54
	}
	if h < 14 {
		h = 14
	}
	if m.mode != mInputNone {
		modal := renderInputModal(m.inputTitle, m.input, w)
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, modal)
	}

	header := renderHeaderBar("APEOS 2.0", "Dusk Gibbon", sMuted.Render(m.kernel), w-2)

	tabNames := []string{"1 Dashboard", "2 Bureaux", "3 Chrono", "4 Presse-papiers", "5 Raccourcis"}
	var tabParts []string
	for i, name := range tabNames {
		if i == m.tab {
			tabParts = append(tabParts, sTabActive.Render(name))
		} else {
			tabParts = append(tabParts, sTabInactive.Render(name))
		}
	}
	tabRow := strings.Join(tabParts, " ")

	panelH := h - 5
	fullW := w - 2
	innerW := fullW - 4

	var body string
	var hints [][2]string

	switch m.tab {
	case 0:
		timerTxt, _ := timerStatusText()
		target := getTarget()
		if target == "" {
			target = "—"
		}
		vpn := getVPNIP()
		if vpn == "" {
			vpn = "inactif"
		}
		todoSt := loadTodos()
		doneAll, totalAll := 0, 0
		for _, p := range todoSt.Projects {
			d, t := projectProgress(p)
			doneAll += d
			totalAll += t
		}

		leftW := fullW / 2
		rightW := fullW - leftW - 1
		kv := func(k, v string) string {
			return sMuted.Render(fmt.Sprintf("%-12s", k)) + " " + v
		}
		sysRows := []string{
			sTitleActive.Render("Système & Réseau"),
			sRule.Render(strings.Repeat("─", leftW-4)),
			"",
			kv("Kernel", sText.Render(m.kernel)),
			kv("IP locale", sSuccess.Render(getLocalIP())),
			kv("IP VPN", sSuccess.Render(vpn)),
			kv("Cible", sDanger.Render(target)),
			kv("Chrono", sAccent.Render(timerTxt)),
			kv("Tâches", renderProgress(doneAll, totalAll, 12)),
		}
		actRows := []string{
			sTitleInactive.Render("Actions rapides"),
			sRule.Render(strings.Repeat("─", rightW-4)),
			"",
			sAccent.Render("t") + "  " + sText.Render("Définir la cible"),
			sAccent.Render("x") + "  " + sText.Render("Effacer la cible"),
			sAccent.Render("f/u") + " " + sText.Render("Clavier FR / US"),
			sAccent.Render("n") + "  " + sText.Render("Mode nuit 3800K"),
			sAccent.Render("z") + "  " + sText.Render("Zoom DPI (100 / 120 / 144)"),
			sIdentity.Render("o") + "  " + sText.Render("Ouvrir ApeOS Todo"),
			sPeach.Render("l") + "  " + sText.Render("Verrouiller l'écran"),
			sSuccess.Render("p") + "  " + sText.Render("Relancer Picom & Polybar"),
		}
		leftPane := panelStyle(leftW, panelH, true).Render(strings.Join(sysRows, "\n"))
		rightPane := panelStyle(rightW, panelH, false).Render(strings.Join(actRows, "\n"))
		body = lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
		hints = [][2]string{{"t", "cible"}, {"n", "nuit"}, {"o", "todo"}, {"z", "dpi"}, {"tab", "onglet"}, {"q", "quitter"}}

	case 1:
		colMap := map[string]string{}
		for _, c := range wsColors {
			colMap[c.hex] = c.label
		}
		rows := []string{
			sTitleActive.Render("Bureaux dynamiques i3 / Polybar"),
			sRule.Render(strings.Repeat("─", innerW)),
			sMuted.Render(fmt.Sprintf("  %-4s %-6s %-16s %-18s %s", "#", "ICÔNE", "NOM", "COULEUR", "APP AUTO")),
		}
		for i, ws := range m.wsList {
			cname := colMap[ws.Color]
			if cname == "" {
				cname = ws.Color
			}
			assign := ws.Assign
			if assign == "" {
				assign = "—"
			}
			ic := ws.Icon
			if ic == "" {
				ic = "·"
			}
			line := fmt.Sprintf("%-4d %-6s %-16s %-18s %s", ws.Num, ic, ws.Name, cname, assign)
			if i == m.wsSel {
				rows = append(rows, sSelectedRow.Width(innerW).Render("▸ "+line))
			} else {
				rows = append(rows, sText.Render("  "+line))
			}
		}
		body = panelStyle(fullW, panelH, true).Render(strings.Join(rows, "\n"))
		hints = [][2]string{{"↑↓", "choisir"}, {"n", "nom"}, {"i", "icône"}, {"c", "couleur"}, {"a", "app"}, {"s", "appliquer"}, {"r", "défaut"}}

	case 2:
		plain, _ := timerStatusText()
		rows := []string{
			sTitleActive.Render("Chronomètre & Pomodoro"),
			sRule.Render(strings.Repeat("─", innerW)),
			"",
			sMuted.Render("  État   ") + sAccent.Render(plain),
			"",
			"  " + sAccent.Render("space") + "  " + sText.Render("Démarrer / Pause"),
			"  " + sIdentity.Render("p") + "      " + sText.Render("Pomodoro 25 min"),
			"  " + sIdentity.Render("s") + "      " + sText.Render("Session courte 15 min"),
			"  " + sSuccess.Render("b") + "      " + sText.Render("Pause 5 min"),
			"  " + sPeach.Render("m") + "      " + sText.Render("Durée personnalisée"),
			"  " + sDanger.Render("r") + "      " + sText.Render("Réinitialiser (masquer dans Polybar)"),
		}
		body = panelStyle(fullW, panelH, true).Render(strings.Join(rows, "\n"))
		hints = [][2]string{{"space", "start/pause"}, {"p", "25m"}, {"s", "15m"}, {"b", "5m"}, {"m", "perso"}, {"r", "reset"}}

	case 3:
		items := loadClips()
		state := sSuccess.Render("actif")
		if isClipPaused() {
			state = sDanger.Render("pause (mode fantôme)")
		}
		rows := []string{
			sTitleActive.Render("Presse-papiers") + "  " + state + sMuted.Render(fmt.Sprintf("  (%d entrées)", len(items))),
			sRule.Render(strings.Repeat("─", innerW)),
		}
		maxShow := panelH - 4
		if maxShow < 3 {
			maxShow = 3
		}
		if len(items) == 0 {
			rows = append(rows, "", sMuted.Render("  Historique vide."))
		} else {
			start := 0
			if m.clipSel >= maxShow {
				start = m.clipSel - maxShow + 1
			}
			for i := start; i < len(items) && i < start+maxShow; i++ {
				prev := truncateStr(formatClipPreview(items[i]), innerW-3)
				if i == m.clipSel {
					rows = append(rows, sSelectedRow.Width(innerW).Render("▸ "+prev))
				} else {
					rows = append(rows, sText.Render("  "+prev))
				}
			}
		}
		body = panelStyle(fullW, panelH, true).Render(strings.Join(rows, "\n"))
		hints = [][2]string{{"enter", "copier"}, {"p", "pin"}, {"d", "suppr"}, {"b", "base64"}, {"g", "pause"}, {"w", "wipe"}}

	case 4:
		ks := [][2]string{
			{"Super + A", "Centre de Contrôle ApeOS"},
			{"Super + Shift + T", "ApeOS Todo (projets & tâches)"},
			{"Super + Enter / Shift+Enter", "Kitty / Scratchpad flottant"},
			{"Super + E / Super + D", "Yazi (fichiers) / Lanceur Rofi"},
			{"Super + Shift + V", "Presse-papiers Rofi (Alt+1..5)"},
			{"Super + C / X / L", "Actions rapides / Power / Verrouiller"},
			{"Super + Shift + N / K", "Mode nuit 3800K / Clavier FR ↔ US"},
			{"Super + Shift + D / H", "Ne pas déranger / Historique notifs"},
			{"Super + 1..6", "Workspaces (personnalisables onglet 2)"},
			{"Print / Super+Shift+S", "Capture d'écran Flameshot"},
		}
		rows := []string{
			sTitleActive.Render("Raccourcis clavier"),
			sRule.Render(strings.Repeat("─", innerW)),
			"",
		}
		for _, r := range ks {
			rows = append(rows, "  "+sAccent.Render(fmt.Sprintf("%-28s", r[0]))+" "+sText.Render(r[1]))
		}
		body = panelStyle(fullW, panelH, true).Render(strings.Join(rows, "\n"))
		hints = [][2]string{{"1..5", "onglets"}, {"tab", "suivant"}, {"q", "quitter"}}
	}

	footer := renderFooterBar(hints, m.status, w-2)
	return lipgloss.NewStyle().Padding(0, 1).Render(header + "\n" + tabRow + "\n" + body + "\n" + footer)
}

func runTUI(startTab int) {
	for {
		p := tea.NewProgram(newMainModel(startTab), tea.WithAltScreen(), tea.WithMouseCellMotion())
		finalModel, err := p.Run()
		if err != nil {
			return
		}
		if mm, ok := finalModel.(mainModel); ok && mm.openTodo {
			runTodoTUI()
			startTab = 0
			continue
		}
		return
	}
}
