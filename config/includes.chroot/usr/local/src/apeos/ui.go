package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	aAltOn  = "\033[?1049h"
	aAltOff = "\033[?1049l"
	aHome   = "\033[H"
	aClrEnd = "\033[J"
	aDim    = "\033[2m"

	fgBorder = "\033[38;2;74;63;87m"
	bgDark   = "\033[48;2;19;16;22m"
)

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// termSize retourne (width, height) réels du terminal.
func termSize() (int, int) {
	c := exec.Command("stty", "size")
	c.Stdin = os.Stdin
	if out, err := c.Output(); err == nil {
		parts := strings.Fields(strings.TrimSpace(string(out)))
		if len(parts) == 2 {
			h, err1 := strconv.Atoi(parts[0])
			w, err2 := strconv.Atoi(parts[1])
			if err1 == nil && err2 == nil && w >= 40 && h >= 12 {
				return w, h
			}
		}
	}
	w, h := 110, 32
	if v, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && v >= 40 {
		w = v
	}
	if v, err := strconv.Atoi(os.Getenv("LINES")); err == nil && v >= 12 {
		h = v
	}
	return w, h
}

// visWidth calcule la largeur affichée d'une chaîne en ignorant les séquences ANSI.
func visWidth(s string) int {
	plain := ansiRe.ReplaceAllString(s, "")
	return utf8.RuneCountInString(plain)
}

// padRight complète une chaîne (avec ANSI) à exactement width colonnes visibles.
func padRight(s string, width int) string {
	if width <= 0 {
		return ""
	}
	vw := visWidth(s)
	if vw > width {
		return truncateANSI(s, width)
	}
	return s + strings.Repeat(" ", width-vw)
}

// truncateANSI coupe proprement une chaîne contenant des codes ANSI à max colonnes visibles.
func truncateANSI(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if visWidth(s) <= max {
		return s
	}
	var out strings.Builder
	visible := 0
	i := 0
	for i < len(s) && visible < max-1 {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !((s[j] >= 'A' && s[j] <= 'Z') || (s[j] >= 'a' && s[j] <= 'z')) {
				j++
			}
			if j < len(s) {
				j++
			}
			out.WriteString(s[i:j])
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		out.WriteRune(r)
		visible++
		i += size
	}
	if max >= 1 {
		out.WriteRune('…')
	}
	out.WriteString(aReset)
	return out.String()
}

// renderProgressBar rend une barre fine Dusk Gibbon (ex: ━━━━━━░░░░ 60%).
func renderProgressBar(done, total, width int) string {
	if width < 4 {
		width = 4
	}
	pct := 0
	filled := 0
	if total > 0 {
		pct = (done * 100) / total
		filled = (done * width) / total
	}
	if filled > width {
		filled = width
	}
	return fmt.Sprintf("%s%s%s%s%s %s%3d%%%s",
		fgOrange, strings.Repeat("━", filled),
		fgBorder, strings.Repeat("─", width-filled), aReset,
		fgPeach+aBold, pct, aReset)
}

// drawBox construit un panneau encadré arrondi de dimensions exactement w x h (min 4x3).
func drawBox(title string, lines []string, w, h int, active bool) []string {
	if w < 6 {
		w = 6
	}
	if h < 3 {
		h = 3
	}
	bCol := fgBorder
	tCol := fgTaupe + aBold
	if active {
		bCol = fgOrange
		tCol = fgOrange + aBold
	}

	innerW := w - 2
	// Bordure supérieure : ╭─ Titre ───────╮
	titleStr := ""
	if title != "" {
		tPlain := truncateStr(title, innerW-4)
		titleStr = " " + tCol + tPlain + aReset + bCol + " "
	}
	tVis := visWidth(titleStr)
	dashCount := innerW - 1 - tVis
	if dashCount < 0 {
		dashCount = 0
	}
	top := bCol + "╭─" + titleStr + strings.Repeat("─", dashCount) + "╮" + aReset

	out := make([]string, 0, h)
	out = append(out, top)

	bodyH := h - 2
	for i := 0; i < bodyH; i++ {
		content := ""
		if i < len(lines) {
			content = lines[i]
		}
		// 1 espace de marge intérieure gauche & droite
		cell := " " + padRight(content, innerW-2) + " "
		out = append(out, bCol+"│"+aReset+cell+bCol+"│"+aReset)
	}

	bottom := bCol + "╰" + strings.Repeat("─", innerW) + "╯" + aReset
	out = append(out, bottom)
	return out
}

// joinHorizontal assemble deux panneaux de même hauteur côte à côte avec un espace gap.
func joinHorizontal(left, right []string, gap int) []string {
	n := len(left)
	if len(right) > n {
		n = len(right)
	}
	sep := strings.Repeat(" ", gap)
	res := make([]string, n)
	for i := 0; i < n; i++ {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		res[i] = l + sep + r
	}
	return res
}

// renderTopBar rend une barre d'en-tête plein écran façon lazygit/btop.
func renderTopBar(badge, subtitle, rightInfo string, w int) string {
	left := fmt.Sprintf(" %s %s %s  %s%s%s", bgMauve+fgDark+aBold, badge, aReset+bgVelvet, fgCream+aBold, subtitle, aReset+bgVelvet)
	right := rightInfo + " "
	lw := visWidth(left)
	rw := visWidth(right)
	space := w - lw - rw
	if space < 1 {
		return bgVelvet + padRight(left, w) + aReset
	}
	return bgVelvet + left + strings.Repeat(" ", space) + right + aReset
}

// renderKeyBar rend une barre de raccourcis en bas de l'écran.
func renderKeyBar(hints [][2]string, w int) string {
	var parts []string
	for _, h := range hints {
		parts = append(parts, fmt.Sprintf("%s %s %s %s%s%s", bgSel+fgOrange+aBold, h[0], aReset+bgVelvet, fgTaupe, h[1], aReset+bgVelvet))
	}
	line := " " + strings.Join(parts, "  ")
	return bgVelvet + padRight(line, w) + aReset
}

// promptInBar affiche un champ de saisie propre tout en bas de l'écran sans casser la mise en page.
func promptInBar(label, cur string, w, h int) string {
	setRawMode(false)
	fmt.Printf("\033[%d;1H\033[2K%s%s ❯ %s %s%s", h, bgSel+fgOrange+aBold, label, aReset+bgVelvet+fgCream, aShowCur, "")
	if cur != "" {
		fmt.Printf("%s[%s] %s", fgTaupe, cur, fgCream)
	}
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
