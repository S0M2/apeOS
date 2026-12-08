package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
)

// Palette Dusk Gibbon (Lip Gloss)
var (
	cBG0      = lipgloss.Color(ColBG0)      // #131016
	cBG1      = lipgloss.Color(ColBG1)      // #1d1822
	cBG2      = lipgloss.Color(ColBG2)      // #2f2738
	cFG0      = lipgloss.Color(ColFG0)      // #f3ece7
	cFG1      = lipgloss.Color(ColFG1)      // #9e919b
	cAccent   = lipgloss.Color(ColAccent)   // #ff7a3d
	cIdentity = lipgloss.Color(ColIdentity) // #be7ef2
	cPeach    = lipgloss.Color(ColPeach)    // #f5a97f
	cDanger   = lipgloss.Color(ColDanger)   // #f25f5c
	cSuccess  = lipgloss.Color(ColSuccess)  // #7bc496

	sBadge = lipgloss.NewStyle().
		Background(cIdentity).
		Foreground(cBG0).
		Bold(true).
		Padding(0, 1)

	sTabActive = lipgloss.NewStyle().
			Background(cAccent).
			Foreground(cBG0).
			Bold(true).
			Padding(0, 1)

	sTabInactive = lipgloss.NewStyle().
			Foreground(cFG1).
			Padding(0, 1)

	sTitleActive   = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sTitleInactive = lipgloss.NewStyle().Foreground(cFG1).Bold(true)
	sText          = lipgloss.NewStyle().Foreground(cFG0)
	sMuted         = lipgloss.NewStyle().Foreground(cFG1)
	sAccent        = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sIdentity      = lipgloss.NewStyle().Foreground(cIdentity).Bold(true)
	sPeach         = lipgloss.NewStyle().Foreground(cPeach)
	sSuccess       = lipgloss.NewStyle().Foreground(cSuccess)
	sDanger        = lipgloss.NewStyle().Foreground(cDanger).Bold(true)

	sSelectedRow = lipgloss.NewStyle().
			Background(cBG2).
			Foreground(cFG0).
			Bold(true)

	sSelectedAccent = lipgloss.NewStyle().
			Background(cAccent).
			Foreground(cBG0).
			Bold(true)

	sKeyHint = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sKeyDesc = lipgloss.NewStyle().Foreground(cFG1)

	sRule = lipgloss.NewStyle().Foreground(cBG2)
)

func panelStyle(w, h int, active bool) lipgloss.Style {
	borderCol := cBG2
	if active {
		borderCol = cAccent
	}
	if w < 10 {
		w = 10
	}
	if h < 5 {
		h = 5
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderCol).
		Width(w - 2).
		Height(h - 2).
		Padding(0, 1)
}

func renderHeaderBar(badge, subtitle, right string, width int) string {
	left := sBadge.Render(badge) + "  " + sText.Bold(true).Render(subtitle)
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

func renderFooterBar(hints [][2]string, status string, width int) string {
	parts := make([]string, 0, len(hints))
	for _, h := range hints {
		parts = append(parts, sKeyHint.Render(h[0])+" "+sKeyDesc.Render(h[1]))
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
	bar := sAccent.Render(strings.Repeat("━", filled)) + sRule.Render(strings.Repeat("─", barW-filled))
	return fmt.Sprintf("%s %s", bar, sMuted.Render(fmt.Sprintf("%3d%%", pct)))
}

func newTextInput(placeholder, value string) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.SetValue(value)
	ti.Focus()
	ti.CharLimit = 180
	ti.Prompt = "❯ "
	ti.PromptStyle = sAccent
	ti.TextStyle = sText
	ti.PlaceholderStyle = sMuted
	ti.Cursor.Style = sAccent
	return ti
}

func renderInputModal(label string, ti textinput.Model, width int) string {
	boxW := width - 8
	if boxW > 68 {
		boxW = 68
	}
	if boxW < 30 {
		boxW = 30
	}
	ti.Width = boxW - 8
	body := sIdentity.Render(label) + "\n\n" + ti.View() + "\n\n" + sMuted.Render("Enter valider  ·  Esc annuler")
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cAccent).
		Background(cBG1).
		Padding(1, 2).
		Width(boxW).
		Render(body)
}
