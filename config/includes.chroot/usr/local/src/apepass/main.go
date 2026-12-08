package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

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

	sBadge  = lipgloss.NewStyle().Background(cIdentity).Foreground(cBG0).Bold(true).Padding(0, 1)
	sTitle  = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sText   = lipgloss.NewStyle().Foreground(cFG0)
	sMuted  = lipgloss.NewStyle().Foreground(cFG1)
	sAccent = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sId     = lipgloss.NewStyle().Foreground(cIdentity).Bold(true)
	sOk     = lipgloss.NewStyle().Foreground(cSuccess)
	sRule   = lipgloss.NewStyle().Foreground(cBG2)
	sSel    = lipgloss.NewStyle().Background(cBG2).Foreground(cFG0).Bold(true)
)

func storeDir() string {
	if d := os.Getenv("PASSWORD_STORE_DIR"); d != "" {
		return d
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".password-store")
}

func listPassEntries() []string {
	root := storeDir()
	var out []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.IsDir() && strings.HasPrefix(d.Name(), ".") && p != root {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".gpg") {
			rel, _ := filepath.Rel(root, p)
			out = append(out, strings.TrimSuffix(rel, ".gpg"))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func readPassEntry(name string) (password, user, otpSecret, raw string, err error) {
	out, err := exec.Command("pass", "show", name).Output()
	if err != nil {
		return "", "", "", "", err
	}
	raw = string(out)
	lines := strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n")
	if len(lines) > 0 {
		password = lines[0]
	}
	for _, l := range lines[1:] {
		low := strings.ToLower(strings.TrimSpace(l))
		for _, pref := range []string{"login:", "user:", "username:", "email:"} {
			if strings.HasPrefix(low, pref) && user == "" {
				user = strings.TrimSpace(l[strings.IndexByte(l, ':')+1:])
			}
		}
	}
	otpSecret = extractOTPSecret(raw)
	return password, user, otpSecret, raw, nil
}

func copyWithAutoClear(secret string, sec int) {
	writeClip := func(val string) {
		if runtime.GOOS == "darwin" {
			c := exec.Command("pbcopy")
			c.Stdin = strings.NewReader(val)
			_ = c.Run()
			return
		}
		c := exec.Command("xclip", "-i", "-selection", "clipboard")
		c.Stdin = strings.NewReader(val)
		_ = c.Run()
	}
	writeClip(secret)
	go func(s string) {
		time.Sleep(time.Duration(sec) * time.Second)
		writeClip("")
	}(secret)
}

type tickMsg time.Time

func tickCmd() tea.Cmd { return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) }) }

type model struct {
	width, height int
	entries       []string
	idx           int
	search        string
	searching     bool
	adding        bool
	input         textinput.Model
	curName       string
	curPass       string
	curUser       string
	curOTP        string
	reveal        bool
	status        string
}

func newModel() model {
	return model{
		width:   100,
		height:  28,
		entries: listPassEntries(),
		status:  "Enter copier mdp (effacement 20s) · o TOTP · g générer · / filtrer",
	}
}

func (m model) Init() tea.Cmd { return tickCmd() }

func (m model) filtered() []string {
	if m.search == "" {
		return m.entries
	}
	low := strings.ToLower(m.search)
	var out []string
	for _, e := range m.entries {
		if strings.Contains(strings.ToLower(e), low) {
			out = append(out, e)
		}
	}
	return out
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		return m, tickCmd()
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		if m.searching || m.adding {
			switch msg.String() {
			case "esc":
				m.searching, m.adding = false, false
				return m, nil
			case "enter":
				val := strings.TrimSpace(m.input.Value())
				if m.searching {
					m.search = val
					m.idx = 0
					m.searching = false
				} else if m.adding && val != "" {
					pwd := generatePassword(24)
					cmd := exec.Command("pass", "insert", "-f", "-m", val)
					cmd.Stdin = strings.NewReader(pwd + "\n")
					if err := cmd.Run(); err != nil {
						m.status = "Erreur pass insert (vérifie pass init)"
					} else {
						copyWithAutoClear(pwd, 20)
						m.entries = listPassEntries()
						m.status = "Créé & copié (effacement 20s) : " + val
					}
					m.adding = false
				}
				return m, nil
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}

		list := m.filtered()
		if m.idx >= len(list) && len(list) > 0 {
			m.idx = len(list) - 1
		}
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "up", "k":
			if m.idx > 0 {
				m.idx--
			}
		case "down", "j":
			if m.idx < len(list)-1 {
				m.idx++
			}
		case "enter", "c":
			if len(list) > 0 {
				name := list[m.idx]
				p, u, otp, _, err := readPassEntry(name)
				if err != nil {
					m.status = "Erreur déchiffrement GPG : " + err.Error()
				} else {
					m.curName, m.curPass, m.curUser, m.curOTP = name, p, u, otp
					copyWithAutoClear(p, 20)
					m.status = "Mot de passe copié (effacé dans 20s)"
				}
			}
		case "u":
			if m.curUser != "" {
				copyWithAutoClear(m.curUser, 20)
				m.status = "Identifiant copié : " + m.curUser
			}
		case "o":
			if m.curOTP != "" {
				if code, rem, err := generateTOTP(m.curOTP, time.Now()); err == nil {
					copyWithAutoClear(code, 20)
					m.status = fmt.Sprintf("TOTP %s copié (%ds restantes)", code, rem)
				}
			} else {
				m.status = "Aucun secret otpauth:// dans cette entrée"
			}
		case "s":
			m.reveal = !m.reveal
		case "g":
			pwd := generatePassword(24)
			copyWithAutoClear(pwd, 20)
			m.status = "Nouveau mot de passe 24 car. copié (effacé dans 20s)"
		case "a":
			m.adding = true
			m.input = textinput.New()
			m.input.Placeholder = "ex: web/github"
			m.input.Prompt = "❯ "
			m.input.Focus()
			return m, textinput.Blink
		case "/":
			m.searching = true
			m.input = textinput.New()
			m.input.SetValue(m.search)
			m.input.Placeholder = "Filtrer..."
			m.input.Prompt = "❯ "
			m.input.Focus()
			return m, textinput.Blink
		}
	}
	return m, nil
}

func (m model) View() string {
	w, h := m.width, m.height
	if w < 60 {
		w = 60
	}
	if h < 16 {
		h = 16
	}
	if m.searching || m.adding {
		title := "Filtrer le coffre-fort"
		if m.adding {
			title = "Nouvelle entrée pass (mot de passe généré automatiquement)"
		}
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Background(cBG1).Padding(1, 2).Width(60).
			Render(sId.Render(title) + "\n\n" + m.input.View() + "\n\n" + sMuted.Render("Enter valider · Esc annuler"))
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
	}

	fullW := w - 2
	panelH := h - 4
	leftW := fullW * 45 / 100
	rightW := fullW - leftW - 1
	list := m.filtered()

	header := sBadge.Render("APEPASS") + "  " + sMuted.Render(fmt.Sprintf("%d entrées (%s)", len(list), storeDir()))

	lInner := leftW - 4
	lRows := []string{sTitle.Render("Coffre-fort GPG"), sRule.Render(strings.Repeat("─", lInner))}
	if len(list) == 0 {
		lRows = append(lRows, "", sMuted.Render("  Coffre vide (lance 'pass init <GPG_ID>' ou [a])."))
	} else {
		for i, e := range list {
			if len(lRows) >= panelH-2 {
				break
			}
			if i == m.idx {
				lRows = append(lRows, sSel.Width(lInner).Render("▸ "+e))
			} else {
				lRows = append(lRows, sText.Render("  "+e))
			}
		}
	}
	leftPane := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Width(leftW - 2).Height(panelH - 2).Padding(0, 1).Render(strings.Join(lRows, "\n"))

	rInner := rightW - 4
	rRows := []string{sMuted.Bold(true).Render("Détails"), sRule.Render(strings.Repeat("─", rInner)), ""}
	if m.curName == "" {
		rRows = append(rRows, sMuted.Render("  Appuie sur Enter pour déchiffrer et copier."))
	} else {
		pwdShow := "••••••••••••••••••••"
		if m.reveal {
			pwdShow = m.curPass
		}
		rRows = append(rRows,
			sId.Render("Entrée   ")+sText.Render(m.curName),
			sId.Render("Login    ")+sText.Render(m.curUser),
			sId.Render("Secret   ")+sAccent.Render(pwdShow),
		)
		if m.curOTP != "" {
			if code, rem, err := generateTOTP(m.curOTP, time.Now()); err == nil {
				rRows = append(rRows, "", sId.Render("2FA TOTP ")+sOk.Bold(true).Render(code)+sMuted.Render(fmt.Sprintf("  (%ds)", rem)))
			}
		}
	}
	rightPane := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cBG2).Width(rightW - 2).Height(panelH - 2).Padding(0, 1).Render(strings.Join(rRows, "\n"))

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
	footer := sAccent.Render("enter") + " " + sMuted.Render("copier · ") +
		sAccent.Render("u") + " " + sMuted.Render("login · ") +
		sAccent.Render("o") + " " + sMuted.Render("totp · ") +
		sAccent.Render("s") + " " + sMuted.Render("voir · ") +
		sAccent.Render("a") + " " + sMuted.Render("créer · ") +
		sAccent.Render("g") + " " + sMuted.Render("générer · ") +
		sAccent.Render("/") + " " + sMuted.Render("filtrer · ") +
		sOk.Render("• ") + sMuted.Render(m.status)

	return lipgloss.NewStyle().Padding(0, 1).Render(header + "\n" + body + "\n" + footer)
}

func main() {
	p := tea.NewProgram(newModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
