package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ANSI 24-bit TrueColor (Palette Dusk Gibbon)
const (
	aReset   = "\033[0m"
	aBold    = "\033[1m"
	aClear   = "\033[2J\033[H"
	aHideCur = "\033[?25l"
	aShowCur = "\033[?25h"

	fgCream  = "\033[38;2;243;236;231m"
	fgTaupe  = "\033[38;2;158;145;155m"
	fgOrange = "\033[38;2;255;122;61m"
	fgMauve  = "\033[38;2;190;126;242m"
	fgPeach  = "\033[38;2;245;169;127m"
	fgSage   = "\033[38;2;123;196;150m"
	fgRed    = "\033[38;2;242;95;92m"
	fgDark   = "\033[38;2;19;16;22m"

	bgMauve  = "\033[48;2;190;126;242m"
	bgOrange = "\033[48;2;255;122;61m"
	bgVelvet = "\033[48;2;29;24;34m"
	bgSel    = "\033[48;2;47;39;56m"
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

func setRawMode(raw bool) {
	if raw {
		c := exec.Command("stty", "-icanon", "-echo", "min", "1")
		c.Stdin = os.Stdin
		_ = c.Run()
	} else {
		c := exec.Command("stty", "sane")
		c.Stdin = os.Stdin
		_ = c.Run()
	}
}

func readKey() string {
	buf := make([]byte, 4)
	n, err := os.Stdin.Read(buf)
	if err != nil || n == 0 {
		return ""
	}
	if buf[0] == 27 {
		if n >= 3 && buf[1] == '[' {
			switch buf[2] {
			case 'A':
				return "UP"
			case 'B':
				return "DOWN"
			case 'C':
				return "RIGHT"
			case 'D':
				return "LEFT"
			}
		}
		return "ESC"
	}
	if buf[0] == '\t' {
		return "TAB"
	}
	if buf[0] == '\r' || buf[0] == '\n' {
		return "ENTER"
	}
	return string(buf[0])
}

func runTUI(startTab int) {
	setRawMode(true)
	fmt.Print(aAltOn + aHideCur)
	defer func() {
		fmt.Print(aShowCur + aReset + aAltOff)
		setRawMode(false)
	}()

	tabs := []string{"1:Dashboard", "2:Bureaux", "3:Chrono", "4:Presse-papiers", "5:Raccourcis"}
	tab := startTab
	wsList := loadWorkspaces()
	wsSel := 0
	clipSel := 0
	status := "Prêt"

	for {
		w, h := termSize()
		panelH := h - 5 // top bar (1) + tabs (1) + spacer (1) + status (1) + keybar (1)
		if panelH < 8 {
			panelH = 8
		}
		bodyH := panelH - 2
		fullW := w - 2
		if fullW < 40 {
			fullW = 40
		}

		var frame strings.Builder
		frame.WriteString(aHome)

		// En-tête plein écran
		frame.WriteString(renderTopBar("APEOS 2.0", "Dusk Gibbon", fgTaupe+"[1..5] Onglets · [q] Quitter"+aReset+bgVelvet, w) + "\n")

		// Barre d'onglets
		var tabBar strings.Builder
		tabBar.WriteString(" ")
		for i, t := range tabs {
			if i == tab {
				tabBar.WriteString(fmt.Sprintf("%s %s %s ", bgOrange+fgDark+aBold, t, aReset))
			} else {
				tabBar.WriteString(fmt.Sprintf("%s %s %s ", bgVelvet+fgTaupe, t, aReset))
			}
		}
		frame.WriteString(padRight(tabBar.String(), w) + "\n\n")

		var keyHints [][2]string
		switch tab {
		case 0: // Dashboard en 2 panneaux côte à côte
			kOut, _ := exec.Command("uname", "-srm").Output()
			timerTxt, _ := timerStatusText()
			target := getTarget()
			if target == "" {
				target = "aucune"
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
			sysLines := []string{
				"",
				fmt.Sprintf("%s%-12s%s %s%s%s", fgMauve+aBold, "Kernel", aReset, fgCream, strings.TrimSpace(string(kOut)), aReset),
				fmt.Sprintf("%s%-12s%s %s%s%s", fgMauve+aBold, "IP Locale", aReset, fgSage, getLocalIP(), aReset),
				fmt.Sprintf("%s%-12s%s %s%s%s", fgMauve+aBold, "IP VPN", aReset, fgSage, vpn, aReset),
				fmt.Sprintf("%s%-12s%s %s%s%s", fgMauve+aBold, "Cible", aReset, fgRed, target, aReset),
				fmt.Sprintf("%s%-12s%s %s%s%s", fgMauve+aBold, "Chrono", aReset, fgOrange, timerTxt, aReset),
				fmt.Sprintf("%s%-12s%s %s", fgMauve+aBold, "Tâches", aReset, renderProgressBar(doneAll, totalAll, 12)),
			}
			actLines := []string{
				"",
				fmt.Sprintf("%s[t]%s  Définir la cible (Polybar)", fgOrange+aBold, aReset),
				fmt.Sprintf("%s[x]%s  Effacer la cible", fgOrange+aBold, aReset),
				fmt.Sprintf("%s[f/u]%s Clavier AZERTY (FR) / QWERTY (US)", fgOrange+aBold, aReset),
				fmt.Sprintf("%s[n]%s  Mode nuit 3800K (toggle)", fgOrange+aBold, aReset),
				fmt.Sprintf("%s[z]%s  Zoom DPI global (100 / 120 / 144)", fgOrange+aBold, aReset),
				fmt.Sprintf("%s[o]%s  Ouvrir ApeOS Todo", fgMauve+aBold, aReset),
				fmt.Sprintf("%s[l]%s  Verrouiller l'écran (i3lock)", fgPeach+aBold, aReset),
				fmt.Sprintf("%s[p]%s  Relancer Picom & Polybar", fgSage+aBold, aReset),
			}
			leftBox := drawBox("Système & Réseau", sysLines, leftW, panelH, true)
			rightBox := drawBox("Actions rapides", actLines, rightW, panelH, false)
			for _, row := range joinHorizontal(leftBox, rightBox, 1) {
				frame.WriteString(" " + row + "\n")
			}
			keyHints = [][2]string{{"t", "Cible"}, {"n", "Nuit"}, {"o", "Todo"}, {"z", "DPI"}, {"f/u", "Clavier"}, {"Tab", "Onglet"}, {"q", "Quitter"}}

		case 1: // Bureaux 1..6
			colMap := map[string]string{}
			for _, c := range wsColors {
				colMap[c.hex] = c.label
			}
			innerW := fullW - 4
			lines := []string{
				fmt.Sprintf("%s%-4s %-6s %-16s %-18s %s%s", fgPeach+aBold, "#", "ICÔNE", "NOM", "COULEUR", "APP AUTO", aReset),
				fgBorder + strings.Repeat("─", innerW) + aReset,
			}
			for i, ws := range wsList {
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
				rowTxt := fmt.Sprintf("%-4d %-6s %-16s %-18s %s", ws.Num, ic, ws.Name, cname, assign)
				if i == wsSel {
					lines = append(lines, bgSel+fgOrange+aBold+padRight("▸ "+rowTxt, innerW)+aReset)
				} else {
					lines = append(lines, fgCream+"  "+rowTxt+aReset)
				}
			}
			for _, row := range drawBox("Bureaux dynamiques i3 / Polybar", lines, fullW, panelH, true) {
				frame.WriteString(" " + row + "\n")
			}
			keyHints = [][2]string{{"↑↓", "Choisir"}, {"n", "Nom"}, {"i", "Icône"}, {"c", "Couleur"}, {"a", "App"}, {"s", "Appliquer"}, {"r", "Défaut"}, {"q", "Quitter"}}

		case 2: // Chrono & Pomodoro
			plain, _ := timerStatusText()
			lines := []string{
				"",
				fmt.Sprintf("  %sÉtat actuel :%s  %s%s%s", fgMauve+aBold, aReset, fgOrange+aBold, plain, aReset),
				"",
				fmt.Sprintf("  %s[Space / Enter]%s  Démarrer ou mettre en pause le chronomètre", fgOrange+aBold, aReset),
				fmt.Sprintf("  %s[p]%s              Pomodoro 25 min", fgMauve+aBold, aReset),
				fmt.Sprintf("  %s[s]%s              Session courte 15 min", fgMauve+aBold, aReset),
				fmt.Sprintf("  %s[b]%s              Pause 5 min", fgSage+aBold, aReset),
				fmt.Sprintf("  %s[m]%s              Durée personnalisée (en minutes)", fgPeach+aBold, aReset),
				fmt.Sprintf("  %s[r]%s              Réinitialiser (masque le chrono dans Polybar)", fgRed+aBold, aReset),
			}
			for _, row := range drawBox("Chronomètre & Pomodoro", lines, fullW, panelH, true) {
				frame.WriteString(" " + row + "\n")
			}
			keyHints = [][2]string{{"Space", "Start/Pause"}, {"p", "25m"}, {"s", "15m"}, {"b", "5m"}, {"m", "Perso"}, {"r", "Reset"}, {"q", "Quitter"}}

		case 3: // Presse-papiers
			items := loadClips()
			mode := fgSage + "ACTIF" + aReset
			if isClipPaused() {
				mode = fgRed + "MODE FANTÔME (Pause)" + aReset
			}
			innerW := fullW - 4
			lines := []string{
				fmt.Sprintf("%sÉtat :%s %s  %s(%d entrées — secrets filtrés automatiquement)%s", fgMauve+aBold, aReset, mode, fgTaupe, len(items), aReset),
				fgBorder + strings.Repeat("─", innerW) + aReset,
			}
			if clipSel >= len(items) && len(items) > 0 {
				clipSel = len(items) - 1
			}
			maxShow := bodyH - 2
			if maxShow < 3 {
				maxShow = 3
			}
			start := 0
			if clipSel >= maxShow {
				start = clipSel - maxShow + 1
			}
			for i := start; i < len(items) && i < start+maxShow; i++ {
				prev := formatClipPreview(items[i])
				if i == clipSel {
					lines = append(lines, bgSel+fgOrange+aBold+padRight("▸ "+prev, innerW)+aReset)
				} else {
					lines = append(lines, fgCream+"  "+prev+aReset)
				}
			}
			if len(items) == 0 {
				lines = append(lines, "", "  "+fgTaupe+"Historique vide."+aReset)
			}
			for _, row := range drawBox("Presse-papiers ApeOS", lines, fullW, panelH, true) {
				frame.WriteString(" " + row + "\n")
			}
			keyHints = [][2]string{{"Enter", "Copier"}, {"p", "Pin"}, {"d", "Suppr"}, {"b", "Base64"}, {"g", "Pause"}, {"w", "Wipe"}, {"q", "Quitter"}}

		case 4: // Raccourcis
			rows := [][2]string{
				{"Super + A", "Centre de Contrôle ApeOS"},
				{"Super + Shift + T", "ApeOS Todo (projets, priorités, échéances)"},
				{"Super + Enter / Shift+Enter", "Kitty / Terminal Scratchpad flottant"},
				{"Super + E / Super + D", "Yazi (fichiers) / Lanceur Rofi"},
				{"Super + Shift + V", "Presse-papiers Rofi (Alt+1..5)"},
				{"Super + C / X / L", "Actions rapides / Power Menu / Verrouiller"},
				{"Super + Shift + N / K", "Mode nuit 3800K / Clavier FR ↔ US"},
				{"Super + Shift + D / H", "Ne pas déranger / Historique notifications"},
				{"Super + 1..6", "Changer de workspace (personnalisable onglet 2)"},
				{"Print / Super+Shift+S", "Capture d'écran Flameshot"},
			}
			lines := make([]string, 0, len(rows)+1)
			lines = append(lines, "")
			for _, r := range rows {
				lines = append(lines, fmt.Sprintf("  %s%-28s%s %s%s%s", fgOrange+aBold, r[0], aReset, fgCream, r[1], aReset))
			}
			for _, row := range drawBox("Raccourcis clavier ApeOS", lines, fullW, panelH, true) {
				frame.WriteString(" " + row + "\n")
			}
			keyHints = [][2]string{{"1..5", "Onglets"}, {"Tab", "Suivant"}, {"q", "Quitter"}}
		}

		// Barre de statut + barre de raccourcis épinglée en bas
		statusLine := fmt.Sprintf(" %s●%s %s%s%s", fgSage, aReset, fgTaupe, status, aReset)
		frame.WriteString(padRight(statusLine, w) + "\n")
		frame.WriteString(renderKeyBar(keyHints, w))
		frame.WriteString(aClrEnd)
		fmt.Print(frame.String())

		k := readKey()
		switch k {
		case "q", "ESC":
			return
		case "TAB":
			tab = (tab + 1) % len(tabs)
		case "1", "2", "3", "4", "5":
			tab = int(k[0] - '1')
		default:
			switch tab {
			case 0:
				switch k {
				case "t":
					v := promptInBar("IP / Domaine cible", getTarget(), w, h)
					if v != "" {
						setTarget(v)
						status = "Cible définie : " + v
					}
				case "x":
					clearTarget()
					status = "Cible effacée"
				case "f":
					_ = exec.Command("setxkbmap", "fr").Run()
					status = "Clavier passé en AZERTY (FR)"
				case "u":
					_ = exec.Command("setxkbmap", "us").Run()
					status = "Clavier passé en QWERTY (US)"
				case "z":
					v := promptInBar("Nouveau DPI (96, 100, 120, 144)", "100", w, h)
					var d int
					if _, err := fmt.Sscanf(v, "%d", &d); err == nil && d >= 72 && d <= 240 {
						applyZoom(d)
						status = fmt.Sprintf("DPI passé à %d", d)
					}
				case "l":
					cmdLock()
				case "p":
					cmdPicom()
					cmdPolybar()
					status = "Picom & Polybar relancés"
				case "n":
					cmdNight()
					status = "Mode nuit basculé"
				case "o":
					runTodoTUI()
					setRawMode(true)
					fmt.Print(aAltOn + aHideCur)
					status = "Retour au Dashboard"
				}
			case 1:
				switch k {
				case "UP", "k":
					wsSel = (wsSel + len(wsList) - 1) % len(wsList)
				case "DOWN", "j":
					wsSel = (wsSel + 1) % len(wsList)
				case "n":
					v := promptInBar(fmt.Sprintf("Nom du bureau %d", wsList[wsSel].Num), wsList[wsSel].Name, w, h)
					wsList[wsSel].Name = strings.ToUpper(strings.ReplaceAll(v, ":", ""))
					status = "Nom modifié ([s] pour appliquer)"
				case "i":
					idx := 0
					for i, ic := range wsIcons {
						if ic.icon == wsList[wsSel].Icon {
							idx = (i + 1) % len(wsIcons)
							break
						}
					}
					wsList[wsSel].Icon = wsIcons[idx].icon
					status = "Icône → " + wsIcons[idx].label
				case "c":
					idx := 0
					for i, c := range wsColors {
						if c.hex == wsList[wsSel].Color {
							idx = (i + 1) % len(wsColors)
							break
						}
					}
					wsList[wsSel].Color = wsColors[idx].hex
					status = "Couleur → " + wsColors[idx].label
				case "a":
					v := promptInBar("Classe X11 auto-assignée (ex: firefox-esr, '-' pour vide)", wsList[wsSel].Assign, w, h)
					if v == "-" || v == "none" {
						v = ""
					}
					wsList[wsSel].Assign = v
					status = "App auto mise à jour ([s] pour appliquer)"
				case "r":
					wsList = defaultWorkspaces()
					status = "Valeurs par défaut restaurées ([s] pour appliquer)"
				case "s", "ENTER":
					saveAndApplyWorkspaces(wsList)
					status = "Bureaux sauvegardés et appliqués en direct"
				}
			case 2:
				switch k {
				case " ", "ENTER":
					timerToggle()
					status = "Chrono basculé"
				case "p":
					timerCountdown(25)
					status = "Pomodoro 25 min lancé"
				case "s":
					timerCountdown(15)
					status = "Session 15 min lancée"
				case "b":
					timerCountdown(5)
					status = "Pause 5 min lancée"
				case "m":
					v := promptInBar("Durée en minutes", "10", w, h)
					var m float64
					if _, err := fmt.Sscanf(v, "%f", &m); err == nil && m > 0 {
						timerCountdown(m)
						status = fmt.Sprintf("Timer %.0f min lancé", m)
					}
				case "r":
					timerReset()
					status = "Chrono réinitialisé"
				}
			case 3:
				items := loadClips()
				switch k {
				case "UP", "k":
					if len(items) > 0 {
						clipSel = (clipSel + len(items) - 1) % len(items)
					}
				case "DOWN", "j":
					if len(items) > 0 {
						clipSel = (clipSel + 1) % len(items)
					}
				case "ENTER":
					if clipSel < len(items) {
						copyClipboard(items[clipSel].Content)
						status = "Copié dans le presse-papiers"
					}
				case "p":
					if clipSel < len(items) {
						items[clipSel].Pinned = !items[clipSel].Pinned
						saveClips(items)
						status = "Épingle basculée"
					}
				case "d":
					if clipSel < len(items) {
						items = append(items[:clipSel], items[clipSel+1:]...)
						saveClips(items)
						status = "Entrée supprimée"
					}
				case "b":
					if clipSel < len(items) {
						enc := base64.StdEncoding.EncodeToString([]byte(items[clipSel].Content))
						copyClipboard(enc)
						status = "Encodé en Base64 et copié"
					}
				case "g":
					toggleClipPause()
					status = "Mode Fantôme basculé"
				case "w":
					saveClips(nil)
					clipSel = 0
					status = "Historique vidé"
				}
			}
		}
	}
}
