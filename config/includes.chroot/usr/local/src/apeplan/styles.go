package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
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

	sBadge = lipgloss.NewStyle().Background(cIdentity).Foreground(cBG0).Bold(true).Padding(0, 1)

	sTabActive   = lipgloss.NewStyle().Background(cAccent).Foreground(cBG0).Bold(true).Padding(0, 1)
	sTabInactive = lipgloss.NewStyle().Foreground(cFG1).Padding(0, 1)

	sTitleActive   = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sTitleInactive = lipgloss.NewStyle().Foreground(cFG1).Bold(true)
	sText          = lipgloss.NewStyle().Foreground(cFG0)
	sMuted         = lipgloss.NewStyle().Foreground(cFG1)
	sAccent        = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sIdentity      = lipgloss.NewStyle().Foreground(cIdentity).Bold(true)
	sPeach         = lipgloss.NewStyle().Foreground(cPeach)
	sSuccess       = lipgloss.NewStyle().Foreground(cSuccess)
	sDanger        = lipgloss.NewStyle().Foreground(cDanger).Bold(true)
	sRule          = lipgloss.NewStyle().Foreground(cBG2)

	sSelRow    = lipgloss.NewStyle().Background(cBG2).Foreground(cFG0).Bold(true)
	sSelAccent = lipgloss.NewStyle().Background(cAccent).Foreground(cBG0).Bold(true)

	sCalToday    = lipgloss.NewStyle().Foreground(cIdentity).Bold(true).Underline(true)
	sCalSelected = lipgloss.NewStyle().Background(cAccent).Foreground(cBG0).Bold(true)
	sCalBusy     = lipgloss.NewStyle().Foreground(cPeach).Bold(true)
	sCalNormal   = lipgloss.NewStyle().Foreground(cFG0)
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

func renderProgress(done, total, barW int) string {
	if barW < 4 {
		barW = 4
	}
	pct, filled := 0, 0
	if total > 0 {
		pct = (done * 100) / total
		filled = (done * barW) / total
	}
	if filled > barW {
		filled = barW
	}
	return fmt.Sprintf("%s%s %s",
		sAccent.Render(strings.Repeat("━", filled)),
		sRule.Render(strings.Repeat("─", barW-filled)),
		sMuted.Render(fmt.Sprintf("%3d%%", pct)))
}

func renderFooter(hints [][2]string, status string, width int) string {
	parts := make([]string, 0, len(hints))
	for _, h := range hints {
		parts = append(parts, sAccent.Render(h[0])+" "+sMuted.Render(h[1]))
	}
	left := strings.Join(parts, sMuted.Render("  ·  "))
	if status == "" {
		return left
	}
	right := sSuccess.Render("• ") + sMuted.Render(status)
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

func newTextInput(placeholder, value string) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.SetValue(value)
	ti.Focus()
	ti.CharLimit = 240
	ti.Prompt = "❯ "
	ti.PromptStyle = sAccent
	ti.TextStyle = sText
	ti.PlaceholderStyle = sMuted
	ti.Cursor.Style = sAccent
	return ti
}

func renderModal(title string, ti textinput.Model, width int) string {
	boxW := width - 8
	if boxW > 72 {
		boxW = 72
	}
	if boxW < 32 {
		boxW = 32
	}
	ti.Width = boxW - 8
	body := sIdentity.Render(title) + "\n\n" + ti.View() + "\n\n" + sMuted.Render("Enter valider  ·  Esc annuler")
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cAccent).
		Background(cBG1).
		Padding(1, 2).
		Width(boxW).
		Render(body)
}

func priorityLabel(p int) string {
	switch p {
	case 1:
		return sDanger.Render("P1")
	case 3:
		return sMuted.Render("P3")
	default:
		return sAccent.Render("P2")
	}
}
