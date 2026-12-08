package main

import (
	"bufio"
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

func promptLine(label, cur string) string {
	setRawMode(false)
	fmt.Printf("%s\n  %s%s%s [%s]: ", aShowCur, fgOrange+aBold, label, aReset, cur)
	sc := bufio.NewScanner(os.Stdin)
	val := ""
	if sc.Scan() {
		val = strings.TrimSpace(sc.Text())
	}
	setRawMode(true)
	fmt.Print(aHideCur)
	if val == "" {
		return cur
	}
	return val
}

func runTUI(startTab int) {
	setRawMode(true)
	fmt.Print(aHideCur)
	defer func() {
		fmt.Print(aShowCur + aReset + aClear)
		setRawMode(false)
	}()

	tabs := []string{"1:Dashboard", "2:Bureaux", "3:Chrono", "4:Presse-papiers", "5:Raccourcis"}
	tab := startTab
	wsList := loadWorkspaces()
	wsSel := 0
	clipSel := 0
	status := "Prêt — utilise [1..5] ou [Tab] pour changer d'onglet, [q] pour quitter."

	for {
		fmt.Print(aClear)
		// En-tête Dusk Gibbon
		fmt.Printf("  %s%s APEOS 2.0 %s  %sDusk Gibbon%s\n", bgMauve+fgDark+aBold, "", aReset, fgPeach, aReset)
		fmt.Print("  ")
		for i, t := range tabs {
			if i == tab {
				fmt.Printf("%s%s %s %s ", bgOrange+fgDark+aBold, "", t, aReset)
			} else {
				fmt.Printf("%s%s %s %s ", bgVelvet+fgTaupe, "", t, aReset)
			}
		}
		fmt.Printf("\n  %s%s%s\n\n", fgMauve, strings.Repeat("─", 74), aReset)

		switch tab {
		case 0: // Dashboard & Système
			k, _ := exec.Command("uname", "-srm").Output()
			timerTxt, _ := timerStatusText()
			target := getTarget()
			if target == "" {
				target = "aucune"
			}
			vpn := getVPNIP()
			if vpn == "" {
				vpn = "inactif"
			}
			fmt.Printf("  %sKernel     :%s %s\n", fgMauve+aBold, aReset+fgCream, strings.TrimSpace(string(k)))
			fmt.Printf("  %sIP Locale  :%s %s\n", fgMauve+aBold, aReset+fgSage, getLocalIP())
			fmt.Printf("  %sIP VPN     :%s %s\n", fgMauve+aBold, aReset+fgSage, vpn)
			fmt.Printf("  %sCible      :%s %s\n", fgMauve+aBold, aReset+fgRed, target)
			fmt.Printf("  %sChrono     :%s %s\n\n", fgMauve+aBold, aReset+fgOrange, timerTxt)
			fmt.Printf("  %sActions rapides :%s\n", fgPeach+aBold, aReset)
			fmt.Printf("    %s[t]%s Définir cible   %s[x]%s Effacer cible   %s[f/u]%s Clavier FR/US   %s[n]%s Mode nuit\n", fgOrange, aReset, fgOrange, aReset, fgOrange, aReset, fgOrange, aReset)
			fmt.Printf("    %s[z]%s Zoom DPI (100/120/144)   %s[l]%s Verrouiller   %s[p]%s Relancer Picom/Polybar   %s[o]%s Tâches\n", fgOrange, aReset, fgOrange, aReset, fgOrange, aReset, fgOrange, aReset)

		case 1: // Bureaux 1..6
			colMap := map[string]string{}
			for _, c := range wsColors {
				colMap[c.hex] = c.label
			}
			fmt.Printf("  %s%-3s %-6s %-14s %-18s %s%s\n\n", aBold+fgPeach, "#", "ICÔNE", "NOM", "COULEUR", "APP AUTO", aReset)
			for i, w := range wsList {
				cname := colMap[w.Color]
				if cname == "" {
					cname = w.Color
				}
				assign := w.Assign
				if assign == "" {
					assign = "—"
				}
				ic := w.Icon
				if ic == "" {
					ic = "·"
				}
				line := fmt.Sprintf("  %-3d %-5s  %-14s %-18s %s", w.Num, ic, w.Name, cname, assign)
				if i == wsSel {
					fmt.Printf("%s%s%-72s%s\n", bgSel, fgOrange+aBold, line, aReset)
				} else {
					fmt.Printf("%s%s%s\n", fgCream, line, aReset)
				}
			}
			fmt.Printf("\n  %s[↑/↓]%s Choisir  %s[n]%s Nom  %s[i]%s Icône  %s[c]%s Couleur  %s[a]%s App  %s[s]%s Appliquer  %s[r]%s Défaut\n",
				fgOrange, aReset, fgOrange, aReset, fgOrange, aReset, fgOrange, aReset, fgOrange, aReset, fgSage+aBold, aReset, fgTaupe, aReset)

		case 2: // Chrono & Pomodoro
			plain, _ := timerStatusText()
			fmt.Printf("  %sÉtat actuel :%s  %s%s%s\n\n", fgMauve+aBold, aReset, fgOrange+aBold, plain, aReset)
			fmt.Printf("  %s[Space / Enter]%s Démarrer / Pause Chrono\n", fgOrange, aReset)
			fmt.Printf("  %s[p]%s Pomodoro 25 min    %s[s]%s Session 15 min    %s[b]%s Pause 5 min\n", fgMauve, aReset, fgMauve, aReset, fgSage, aReset)
			fmt.Printf("  %s[m]%s Durée personnalisée (min)    %s[r]%s Réinitialiser\n", fgPeach, aReset, fgRed, aReset)

		case 3: // Presse-papiers (apeclip)
			items := loadClips()
			mode := fgSage + "ACTIF"
			if isClipPaused() {
				mode = fgRed + "MODE FANTÔME (Pause)"
			}
			fmt.Printf("  %sÉtat :%s %s%s  (%d entrées)\n\n", fgMauve+aBold, aReset, mode, aReset, len(items))
			if clipSel >= len(items) && len(items) > 0 {
				clipSel = len(items) - 1
			}
			maxShow := 10
			start := 0
			if clipSel >= maxShow {
				start = clipSel - maxShow + 1
			}
			for i := start; i < len(items) && i < start+maxShow; i++ {
				prev := formatClipPreview(items[i])
				if i == clipSel {
					fmt.Printf("  %s%s%-72s%s\n", bgSel, fgOrange+aBold, prev, aReset)
				} else {
					fmt.Printf("  %s%s%s\n", fgCream, prev, aReset)
				}
			}
			if len(items) == 0 {
				fmt.Printf("  %s(Historique vide)%s\n", fgTaupe, aReset)
			}
			fmt.Printf("\n  %s[↑/↓]%s Naviguer  %s[Enter]%s Copier  %s[p]%s Pin  %s[d]%s Suppr  %s[b]%s Base64  %s[g]%s Pause  %s[w]%s Wipe\n",
				fgOrange, aReset, fgSage, aReset, fgMauve, aReset, fgRed, aReset, fgPeach, aReset, fgOrange, aReset, fgRed, aReset)

		case 4: // Raccourcis
			rows := [][2]string{
				{"Super + A", "Ouvrir ce Centre de Contrôle TUI (apeos)"},
				{"Super + Enter / E", "Kitty (Zsh P10k) / Yazi (fichiers)"},
				{"Super + D / Shift+V", "Lanceur Rofi / Presse-papiers (apeos clip)"},
				{"Super + C / X / L", "Cyber Menu / Power Menu / Verrouiller"},
				{"Super + 1..6", "Changer de bureau (personnalisable onglet 2)"},
				{"Print / Super+Shift+S", "Capture d'écran Flameshot"},
				{"Apps TUI", "y • clin • dooit • calcurse • kew • aerc • pass • glow • lazygit • termshark"},
			}
			for _, r := range rows {
				fmt.Printf("  %s%-22s%s %s%s%s\n", fgOrange+aBold, r[0], aReset, fgCream, r[1], aReset)
			}
		}

		fmt.Printf("\n  %s%s%s\n  %s%s%s\n", fgMauve, strings.Repeat("─", 74), aReset, fgSage, status, aReset)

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
					v := promptLine("IP / Domaine cible", getTarget())
					if v != "" {
						setTarget(v)
						status = "Cible définie : " + v
					}
				case "x":
					clearTarget()
					status = "Cible effacée."
				case "f":
					_ = exec.Command("setxkbmap", "fr").Run()
					status = "Clavier passé en AZERTY (FR)."
				case "u":
					_ = exec.Command("setxkbmap", "us").Run()
					status = "Clavier passé en QWERTY (US)."
				case "z":
					v := promptLine("Nouveau DPI (96, 100, 120, 144)", "100")
					var d int
					if _, err := fmt.Sscanf(v, "%d", &d); err == nil && d >= 72 && d <= 240 {
						applyZoom(d)
						status = fmt.Sprintf("DPI passé à %d.", d)
					}
				case "l":
					cmdLock()
				case "p":
					cmdPicom()
					cmdPolybar()
					status = "Picom & Polybar relancés."
				case "n":
					cmdNight()
					status = "Mode nuit basculé."
				case "o":
					runTodoTUI()
					setRawMode(true)
					fmt.Print(aHideCur)
					status = "Retour au Dashboard."
				}
			case 1:
				switch k {
				case "UP", "k":
					wsSel = (wsSel + len(wsList) - 1) % len(wsList)
				case "DOWN", "j":
					wsSel = (wsSel + 1) % len(wsList)
				case "n":
					v := promptLine(fmt.Sprintf("Nom du bureau %d", wsList[wsSel].Num), wsList[wsSel].Name)
					wsList[wsSel].Name = strings.ToUpper(strings.ReplaceAll(v, ":", ""))
					status = "Nom modifié (appuie sur [s] pour appliquer)."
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
					v := promptLine("Classe X11 auto-assignée (ex: firefox-esr, '-' pour vide)", wsList[wsSel].Assign)
					if v == "-" || v == "none" {
						v = ""
					}
					wsList[wsSel].Assign = v
					status = "App auto mise à jour (appuie sur [s] pour appliquer)."
				case "r":
					wsList = defaultWorkspaces()
					status = "Valeurs par défaut restaurées ([s] pour appliquer)."
				case "s", "ENTER":
					saveAndApplyWorkspaces(wsList)
					status = "✔ Bureaux sauvegardés et appliqués en direct !"
				}
			case 2:
				switch k {
				case " ", "ENTER":
					timerToggle()
					status = "Chrono basculé."
				case "p":
					timerCountdown(25)
					status = "Pomodoro 25 min lancé."
				case "s":
					timerCountdown(15)
					status = "Session 15 min lancée."
				case "b":
					timerCountdown(5)
					status = "Pause 5 min lancée."
				case "m":
					v := promptLine("Durée en minutes", "10")
					var m float64
					if _, err := fmt.Sscanf(v, "%f", &m); err == nil && m > 0 {
						timerCountdown(m)
						status = fmt.Sprintf("Timer %.0f min lancé.", m)
					}
				case "r":
					timerReset()
					status = "Chrono réinitialisé."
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
						status = "✔ Copié dans le presse-papiers."
					}
				case "p":
					if clipSel < len(items) {
						items[clipSel].Pinned = !items[clipSel].Pinned
						saveClips(items)
						status = "Épingle basculée."
					}
				case "d":
					if clipSel < len(items) {
						items = append(items[:clipSel], items[clipSel+1:]...)
						saveClips(items)
						status = "Entrée supprimée."
					}
				case "b":
					if clipSel < len(items) {
						enc := base64.StdEncoding.EncodeToString([]byte(items[clipSel].Content))
						copyClipboard(enc)
						status = "✔ Encodé en Base64 et copié."
					}
				case "g":
					toggleClipPause()
					status = "Mode Fantôme basculé."
				case "w":
					wipeClips()
					clipSel = 0
					status = "Historique vidé."
				}
			}
		}
	}
}
