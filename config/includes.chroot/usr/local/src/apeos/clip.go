package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ClipItem struct {
	Content   string  `json:"content"`
	Hash      string  `json:"hash"`
	Pinned    bool    `json:"pinned"`
	UpdatedAt float64 `json:"updated_at"`
}

const maxClipItems = 200

var secretRegexes = []*regexp.Regexp{
	regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`),
	regexp.MustCompile(`^eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}$`),
	regexp.MustCompile(`\b(ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}\b`),
	regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9]{20,}\b`),
}

var ipRegex = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)

func clipDir() string   { return homePath(".local", "share", "apeclip") }
func clipFile() string  { return filepath.Join(clipDir(), "history.json") }
func pauseFile() string { return filepath.Join(clipDir(), "paused") }

func isClipPaused() bool {
	_, err := os.Stat(pauseFile())
	return err == nil
}

func toggleClipPause() bool {
	_ = os.MkdirAll(clipDir(), 0o700)
	if isClipPaused() {
		_ = os.Remove(pauseFile())
		notify("low", "apeclip", "Enregistrement repris")
		return false
	}
	_ = os.WriteFile(pauseFile(), []byte("1"), 0o600)
	notify("low", "apeclip 🛡️", "Mode Fantôme activé (pause)")
	return true
}

func loadClips() []ClipItem {
	b, err := os.ReadFile(clipFile())
	if err != nil {
		return nil
	}
	var items []ClipItem
	if json.Unmarshal(b, &items) != nil {
		return nil
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Pinned != items[j].Pinned {
			return items[i].Pinned
		}
		return items[i].UpdatedAt > items[j].UpdatedAt
	})
	return items
}

func saveClips(items []ClipItem) {
	_ = os.MkdirAll(clipDir(), 0o700)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Pinned != items[j].Pinned {
			return items[i].Pinned
		}
		return items[i].UpdatedAt > items[j].UpdatedAt
	})
	var kept []ClipItem
	unpinned := 0
	for _, it := range items {
		if it.Pinned {
			kept = append(kept, it)
		} else if unpinned < maxClipItems {
			kept = append(kept, it)
			unpinned++
		}
	}
	b, _ := json.Marshal(kept)
	_ = os.WriteFile(clipFile(), b, 0o600)
}

func hashText(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func isSecret(s string) bool {
	t := strings.TrimSpace(s)
	for _, re := range secretRegexes {
		if re.MatchString(t) {
			return true
		}
	}
	return false
}

func addClip(text string) {
	h := hashText(text)
	now := float64(time.Now().UnixNano()) / 1e9
	items := loadClips()
	found := false
	for i := range items {
		if items[i].Hash == h {
			items[i].UpdatedAt = now
			found = true
			break
		}
	}
	if !found {
		items = append(items, ClipItem{Content: text, Hash: h, Pinned: false, UpdatedAt: now})
	}
	saveClips(items)
}

func wipeClips() {
	var pinned []ClipItem
	for _, it := range loadClips() {
		if it.Pinned {
			pinned = append(pinned, it)
		}
	}
	saveClips(pinned)
	copyClipboard("")
	notify("low", "apeclip 🧹", "Historique et presse-papiers vidés")
}

func cmdClipDaemon() {
	lastHash := ""
	for {
		if !isClipPaused() {
			text := readClipboard()
			if strings.TrimSpace(text) != "" {
				h := hashText(text)
				if h != lastHash {
					lastHash = h
					if isSecret(text) {
						notify("low", "apeclip 🛡️", "Secret détecté — non enregistré")
					} else {
						addClip(text)
					}
				}
			}
		}
		time.Sleep(2 * time.Second)
	}
}

func formatClipPreview(it ClipItem) string {
	icon := "󰅍"
	if it.Pinned {
		icon = "󰐃"
	}
	s := strings.ReplaceAll(it.Content, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\n", " ↵ ")
	// Filtrer les caractères de contrôle (anti-injection ANSI/NUL dans Rofi & TUI)
	var clean []rune
	for _, r := range s {
		if r >= 0x20 && r != 0x7f {
			clean = append(clean, r)
		}
	}
	s = strings.TrimSpace(string(clean))
	r := []rune(s)
	if len(r) > 95 {
		s = string(r[:92]) + "..."
	}
	return icon + "  " + s
}

func clipTransformMenu(text string) {
	opts := strings.Join([]string{
		"󰦝  Encoder Base64",
		"󰦞  Décoder Base64",
		"󰌹  URL-encode",
		"󰌺  URL-decode",
		"󰘖  Nettoyer en 1 ligne",
		"󰈀  Extraire les adresses IP",
	}, "\n")
	_, ch := runRofi("apeclip Transform", opts, "window { width: 32%; } listview { lines: 6; }")
	if ch == "" {
		return
	}
	var out string
	switch {
	case strings.Contains(ch, "Encoder Base64"):
		out = base64.StdEncoding.EncodeToString([]byte(text))
	case strings.Contains(ch, "Décoder Base64"):
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
		if err != nil {
			notify("low", "apeclip", "Base64 invalide")
			return
		}
		out = string(b)
	case strings.Contains(ch, "URL-encode"):
		out = url.QueryEscape(text)
	case strings.Contains(ch, "URL-decode"):
		u, err := url.QueryUnescape(text)
		if err != nil {
			return
		}
		out = u
	case strings.Contains(ch, "1 ligne"):
		out = strings.Join(strings.Fields(text), " ")
	case strings.Contains(ch, "adresses IP"):
		seen := map[string]bool{}
		var ips []string
		for _, m := range ipRegex.FindAllString(text, -1) {
			if !seen[m] {
				seen[m] = true
				ips = append(ips, m)
			}
		}
		sort.Strings(ips)
		if len(ips) > 0 {
			out = strings.Join(ips, "\n")
		} else {
			out = text
		}
	default:
		return
	}
	copyClipboard(out)
	notify("low", "apeclip", "Texte transformé et copié !")
}

func cmdClipRofi(args []string) {
	if len(args) > 0 && args[0] == "wipe" {
		wipeClips()
		return
	}
	for {
		items := loadClips()
		status := "󰅍 ACTIF"
		if isClipPaused() {
			status = "󰏤 FANTÔME (Pause)"
		}
		mesg := status + "  │  Entrée: Copier • Alt+1: Pin • Alt+2: Suppr • Alt+3: Transform • Alt+4: Pause • Alt+5: Wipe"
		var lines []string
		for _, it := range items {
			lines = append(lines, formatClipPreview(it))
		}
		code, sel := runRofi(
			"apeclip",
			strings.Join(lines, "\n"),
			"window { width: 58%; } listview { lines: 11; }",
			"-format", "i", "-mesg", mesg,
		)
		if code == 1 {
			return
		}
		if code == 13 {
			toggleClipPause()
			continue
		}
		if code == 14 {
			wipeClips()
			continue
		}
		idx, err := strconv.Atoi(sel)
		if err != nil || idx < 0 || idx >= len(items) {
			return
		}
		switch code {
		case 0:
			copyClipboard(items[idx].Content)
			notify("low", "apeclip", "Copié dans le presse-papiers")
			return
		case 10:
			items[idx].Pinned = !items[idx].Pinned
			saveClips(items)
		case 11:
			items = append(items[:idx], items[idx+1:]...)
			saveClips(items)
		case 12:
			clipTransformMenu(items[idx].Content)
			return
		default:
			return
		}
	}
}
