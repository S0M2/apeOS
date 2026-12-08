package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var safeIdentRe = regexp.MustCompile(`[^A-Za-z0-9._-]`)

func sanitizeIdent(s, fallback string) string {
	clean := safeIdentRe.ReplaceAllString(strings.TrimSpace(s), "")
	if clean == "" {
		return fallback
	}
	return clean
}

// Palette Dusk Gibbon
const (
	ColBG0      = "#131016"
	ColBG1      = "#1d1822"
	ColBG2      = "#2f2738"
	ColFG0      = "#f3ece7"
	ColFG1      = "#9e919b"
	ColAccent   = "#ff7a3d"
	ColIdentity = "#be7ef2"
	ColPeach    = "#f5a97f"
	ColDanger   = "#f25f5c"
	ColSuccess  = "#7bc496"
)

type WorkspaceCfg struct {
	Num    int    `json:"num"`
	Name   string `json:"name"`
	Icon   string `json:"icon"`
	Color  string `json:"color"`
	Assign string `json:"assign"`
}

type I3Workspace struct {
	Num     int    `json:"num"`
	Name    string `json:"name"`
	Focused bool   `json:"focused"`
	Urgent  bool   `json:"urgent"`
}

type TimerState struct {
	Mode     string  `json:"mode"`
	Running  bool    `json:"running"`
	Start    float64 `json:"start"`
	Elapsed  float64 `json:"elapsed"`
	Duration float64 `json:"duration"`
	Notified bool    `json:"notified"`
}

func homePath(parts ...string) string {
	h, _ := os.UserHomeDir()
	return filepath.Join(append([]string{h}, parts...)...)
}

func notify(urgency, title, body string) {
	_ = exec.Command("notify-send", "-u", urgency, title, body).Start()
}

func copyClipboard(text string) {
	cmd := exec.Command("xclip", "-i", "-selection", "clipboard")
	cmd.Stdin = strings.NewReader(text)
	cmd.Stdout = nil
	cmd.Stderr = nil
	_ = cmd.Run()
}

func readClipboard() string {
	cmd := exec.Command("xclip", "-o", "-selection", "clipboard")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func runRofi(prompt, input, extraTheme string, extraArgs ...string) (int, string) {
	args := []string{"-dmenu", "-i", "-p", prompt}
	if extraTheme != "" {
		args = append(args, "-theme-str", extraTheme)
	}
	args = append(args, extraArgs...)
	cmd := exec.Command("rofi", args...)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = 1
		}
	}
	return code, strings.TrimSpace(string(out))
}

// --- IP & VPN ---

func getLocalIP() string {
	conn, err := net.DialTimeout("udp", "1.1.1.1:80", 200*time.Millisecond)
	if err == nil {
		defer conn.Close()
		if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			return addr.IP.String()
		}
	}
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}
	return ""
}

func getVPNIP() string {
	for _, name := range []string{"tun0", "tun1", "wg0", "wg1", "tailscale0"} {
		iface, err := net.InterfaceByName(name)
		if err != nil {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}
	return ""
}

func cmdIP(args []string) {
	ip := getLocalIP()
	if len(args) > 0 && args[0] == "copy" && ip != "" {
		copyClipboard(ip)
		notify("low", "ApeOS", "IP locale copiée : "+ip)
		return
	}
	if ip != "" {
		fmt.Println("󰈀 " + ip)
	} else {
		fmt.Println("󰈂 offline")
	}
}

func cmdVPN(args []string) {
	ip := getVPNIP()
	if len(args) > 0 && args[0] == "copy" && ip != "" {
		copyClipboard(ip)
		notify("low", "ApeOS", "IP VPN copiée : "+ip)
		return
	}
	if ip != "" {
		fmt.Println("󰖂 " + ip)
	} else {
		fmt.Println("")
	}
}

// --- Target ---

func targetFile() string { return homePath(".config", "apeos", "target") }

func getTarget() string {
	b, err := os.ReadFile(targetFile())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func setTarget(val string) {
	p := targetFile()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte(strings.TrimSpace(val)), 0o644)
	notify("normal", "ApeOS Target", "Cible définie : "+val)
}

func clearTarget() {
	_ = os.Remove(targetFile())
	notify("low", "ApeOS Target", "Cible effacée")
}

func cmdTarget(args []string) {
	if len(args) == 0 {
		if t := getTarget(); t != "" {
			fmt.Println("󰓾 " + t)
		} else {
			fmt.Println("")
		}
		return
	}
	switch args[0] {
	case "set":
		if len(args) > 1 {
			setTarget(strings.Join(args[1:], " "))
		}
	case "clear":
		clearTarget()
	case "copy":
		if t := getTarget(); t != "" {
			copyClipboard(t)
			notify("low", "ApeOS Target", "Cible copiée : "+t)
		}
	}
}

// --- Workspaces ---

func defaultWorkspaces() []WorkspaceCfg {
	return []WorkspaceCfg{
		{Num: 1, Name: "TERM", Icon: "󰆍", Color: ColAccent, Assign: ""},
		{Num: 2, Name: "WEB", Icon: "󰈹", Color: ColIdentity, Assign: "firefox-esr"},
		{Num: 3, Name: "RECON", Icon: "󰓾", Color: ColSuccess, Assign: ""},
		{Num: 4, Name: "EXPLOIT", Icon: "󰒃", Color: ColDanger, Assign: ""},
		{Num: 5, Name: "FORENSICS", Icon: "󰍛", Color: ColPeach, Assign: ""},
		{Num: 6, Name: "MISC", Icon: "󰝚", Color: ColFG0, Assign: ""},
	}
}

func loadWorkspaces() []WorkspaceCfg {
	b, err := os.ReadFile(homePath(".config", "apeos", "workspaces.json"))
	if err == nil {
		var list []WorkspaceCfg
		if json.Unmarshal(b, &list) == nil && len(list) == 6 {
			return list
		}
	}
	return defaultWorkspaces()
}

func saveAndApplyWorkspaces(wsList []WorkspaceCfg) {
	cfgPath := homePath(".config", "apeos", "workspaces.json")
	i3Path := homePath(".config", "i3", "workspaces.conf")
	_ = os.MkdirAll(filepath.Dir(cfgPath), 0o755)
	_ = os.MkdirAll(filepath.Dir(i3Path), 0o755)

	data, _ := json.MarshalIndent(wsList, "", "  ")
	_ = os.WriteFile(cfgPath, append(data, '\n'), 0o644)

	azerty := []string{"ampersand", "eacute", "quotedbl", "apostrophe", "parenleft", "minus"}
	var sb strings.Builder
	sb.WriteString("# Généré automatiquement par apeos (Go)\n")
	for _, w := range wsList {
		clean := sanitizeIdent(w.Name, fmt.Sprintf("WS%d", w.Num))
		fmt.Fprintf(&sb, "set $ws%d \"%d:%s\"\n", w.Num, w.Num, clean)
	}
	sb.WriteString("\n")
	for _, w := range wsList {
		fmt.Fprintf(&sb, "bindsym $mod+%d workspace number %d $ws%d\n", w.Num, w.Num, w.Num)
	}
	sb.WriteString("\n")
	for i, w := range wsList {
		fmt.Fprintf(&sb, "bindsym $mod+%s workspace number %d $ws%d\n", azerty[i], w.Num, w.Num)
	}
	sb.WriteString("\n")
	for _, w := range wsList {
		fmt.Fprintf(&sb, "bindsym $mod+Shift+%d move container to workspace number %d $ws%d\n", w.Num, w.Num, w.Num)
	}
	sb.WriteString("\n")
	for i, w := range wsList {
		fmt.Fprintf(&sb, "bindsym $mod+Shift+%s move container to workspace number %d $ws%d\n", azerty[i], w.Num, w.Num)
	}
	sb.WriteString("\n")
	for _, w := range wsList {
		if a := sanitizeIdent(w.Assign, ""); a != "" {
			fmt.Fprintf(&sb, "assign [class=\"(?i)%s\"] $ws%d\n", a, w.Num)
		}
	}
	_ = os.WriteFile(i3Path, []byte(sb.String()), 0o644)

	if raw, err := exec.Command("i3-msg", "-t", "get_workspaces").Output(); err == nil {
		var live []I3Workspace
		if json.Unmarshal(raw, &live) == nil {
			byNum := map[int]string{}
			for _, lw := range live {
				byNum[lw.Num] = lw.Name
			}
			for _, w := range wsList {
				clean := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(w.Name, ":", ""), `"`, ""))
				if clean == "" {
					clean = fmt.Sprintf("WS%d", w.Num)
				}
				target := fmt.Sprintf("%d:%s", w.Num, clean)
				if cur, ok := byNum[w.Num]; ok && cur != target {
					_ = exec.Command("i3-msg", fmt.Sprintf(`rename workspace "%s" to "%s"`, cur, target)).Run()
				}
			}
		}
	}
	_ = exec.Command("i3-msg", "reload").Run()
	_ = exec.Command("apeos", "polybar").Start()
	notify("low", "ApeOS Workspaces", "Bureaux 1..6 mis à jour en direct !")
}

func renderWorkspacesLine() {
	raw, err := exec.Command("i3-msg", "-t", "get_workspaces").Output()
	if err != nil {
		return
	}
	var live []I3Workspace
	if json.Unmarshal(raw, &live) != nil {
		return
	}
	byNum := map[int]I3Workspace{}
	for _, lw := range live {
		byNum[lw.Num] = lw
	}
	var sb strings.Builder
	for _, w := range loadWorkspaces() {
		clean := strings.ReplaceAll(w.Name, ":", "")
		label := fmt.Sprintf("%d:%s", w.Num, clean)
		if strings.TrimSpace(w.Icon) != "" {
			label = fmt.Sprintf("%d:%s %s", w.Num, strings.TrimSpace(w.Icon), clean)
		}
		click := fmt.Sprintf("%%{A1:i3-msg workspace number %d >/dev/null:}", w.Num)
		lw, exists := byNum[w.Num]
		if exists && lw.Urgent {
			fmt.Fprintf(&sb, "%s%%{B%s}%%{F%s} %s %%{B-}%%{F-}%%{A}", click, ColDanger, ColFG0, label)
		} else if exists && lw.Focused {
			fmt.Fprintf(&sb, "%s%%{B%s}%%{F%s}%%{+u}%%{u%s} %s %%{-u}%%{B-}%%{F-}%%{A}", click, ColBG2, w.Color, w.Color, label)
		} else if exists {
			fmt.Fprintf(&sb, "%s%%{F%s} %s %%{F-}%%{A}", click, ColFG0, label)
		} else {
			fmt.Fprintf(&sb, "%s%%{F#6b5e73} %s %%{F-}%%{A}", click, label)
		}
	}
	fmt.Println(sb.String())
}

func cmdWorkspacesStream() {
	renderWorkspacesLine()
	cmd := exec.Command("i3-msg", "-t", "subscribe", "-m", `["workspace"]`)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		return
	}
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		renderWorkspacesLine()
	}
}

// --- Timer / Pomodoro ---

func timerStatePath() string { return homePath(".local", "share", "apeos-timer.json") }

func loadTimer() TimerState {
	b, err := os.ReadFile(timerStatePath())
	if err == nil {
		var st TimerState
		if json.Unmarshal(b, &st) == nil && st.Mode != "" {
			return st
		}
	}
	return TimerState{Mode: "idle"}
}

func saveTimer(st TimerState) {
	p := timerStatePath()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.Marshal(st)
	_ = os.WriteFile(p, b, 0o644)
}

func fmtDuration(sec float64) string {
	if math.IsNaN(sec) || math.IsInf(sec, 0) || sec < 0 {
		return "00:00"
	}
	if sec > 359999 {
		sec = 359999
	}
	s := int(sec)
	h := s / 3600
	m := (s % 3600) / 60
	r := s % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, r)
	}
	return fmt.Sprintf("%02d:%02d", m, r)
}

func timerToggle() {
	st := loadTimer()
	now := float64(time.Now().UnixNano()) / 1e9
	if st.Mode == "idle" {
		st = TimerState{Mode: "stopwatch", Running: true, Start: now}
	} else if st.Running {
		st.Elapsed += now - st.Start
		st.Running = false
	} else {
		st.Start = now
		st.Running = true
	}
	saveTimer(st)
}

func timerCountdown(minutes float64) {
	st := TimerState{
		Mode:     "countdown",
		Running:  true,
		Start:    float64(time.Now().UnixNano()) / 1e9,
		Duration: minutes * 60.0,
	}
	saveTimer(st)
	notify("low", "ApeOS Timer", fmt.Sprintf("Compte à rebours lancé : %.0f min", minutes))
}

func timerReset() { saveTimer(TimerState{Mode: "idle"}) }

func timerStatusText() (plain string, polybar string) {
	st := loadTimer()
	if st.Mode == "idle" {
		return "Au repos", ""
	}
	now := float64(time.Now().UnixNano()) / 1e9
	elapsed := st.Elapsed
	if st.Running {
		elapsed += now - st.Start
	}
	if st.Mode == "stopwatch" {
		t := fmtDuration(elapsed)
		if st.Running {
			return "Chrono " + t, fmt.Sprintf("%%{F%s}󱎫 %s%%{F-}", ColAccent, t)
		}
		return "Pause " + t, fmt.Sprintf("%%{F%s}󰏤 %s%%{F-}", ColPeach, t)
	}
	rem := st.Duration - elapsed
	if rem <= 0 {
		if !st.Notified {
			st.Notified = true
			st.Running = false
			saveTimer(st)
			notify("critical", "ApeOS Timer ⏰", "Temps écoulé !")
		}
		return "Terminé 00:00", fmt.Sprintf("%%{F%s}󰔟 00:00%%{F-}", ColDanger)
	}
	t := fmtDuration(rem)
	if st.Running {
		return "Timer " + t, fmt.Sprintf("%%{F%s}󰔟 %s%%{F-}", ColIdentity, t)
	}
	return "Pause " + t, fmt.Sprintf("%%{F%s}󰏤 %s%%{F-}", ColPeach, t)
}

func cmdTimer(args []string) {
	arg := "status"
	if len(args) > 0 {
		arg = args[0]
	}
	switch arg {
	case "toggle":
		timerToggle()
	case "reset":
		timerReset()
	case "status":
		_, bar := timerStatusText()
		fmt.Println(bar)
	case "watch":
		last := "\x00"
		for {
			_, bar := timerStatusText()
			if bar != last {
				fmt.Println(bar)
				last = bar
			}
			st := loadTimer()
			if st.Mode == "idle" || !st.Running {
				time.Sleep(3 * time.Second)
			} else {
				time.Sleep(1 * time.Second)
			}
		}
	case "menu":
		opts := strings.Join([]string{
			"󱎫  Démarrer / Pause Chrono",
			"󰔟  Pomodoro (25 min)",
			"󰔟  Session courte (15 min)",
			"󰒲  Pause (5 min)",
			"󰔟  Durée personnalisée (min)",
			"󰜉  Réinitialiser (Reset)",
		}, "\n")
		_, ch := runRofi("ApeOS Timer", opts, "window { width: 28%; } listview { lines: 6; }")
		switch {
		case strings.Contains(ch, "Chrono"):
			timerToggle()
		case strings.Contains(ch, "25 min"):
			timerCountdown(25)
		case strings.Contains(ch, "15 min"):
			timerCountdown(15)
		case strings.Contains(ch, "5 min"):
			timerCountdown(5)
		case strings.Contains(ch, "personnalisée"):
			_, raw := runRofi("Minutes", "", "window { width: 20%; } listview { lines: 0; }")
			if m, err := strconv.ParseFloat(raw, 64); err == nil && m > 0 {
				timerCountdown(m)
			}
		case strings.Contains(ch, "Reset"):
			timerReset()
		}
	default:
		if m, err := strconv.ParseFloat(arg, 64); err == nil && m > 0 {
			timerCountdown(m)
		} else {
			_, bar := timerStatusText()
			fmt.Println(bar)
		}
	}
}

// --- Zoom, Lock, Picom, Polybar, Menus, Info ---

func applyZoom(dpi int) {
	xres := homePath(".Xresources")
	if b, err := os.ReadFile(xres); err == nil {
		lines := strings.Split(string(b), "\n")
		found := false
		for i, l := range lines {
			if strings.HasPrefix(l, "Xft.dpi:") {
				lines[i] = fmt.Sprintf("Xft.dpi: %d", dpi)
				found = true
			}
		}
		if !found {
			lines = append(lines, fmt.Sprintf("Xft.dpi: %d", dpi))
		}
		_ = os.WriteFile(xres, []byte(strings.Join(lines, "\n")), 0o644)
		_ = exec.Command("xrdb", "-merge", xres).Run()
	}
	pb := homePath(".config", "polybar", "config.ini")
	if b, err := os.ReadFile(pb); err == nil {
		lines := strings.Split(string(b), "\n")
		for i, l := range lines {
			if strings.HasPrefix(l, "dpi = ") {
				lines[i] = fmt.Sprintf("dpi = %d", dpi)
			}
		}
		_ = os.WriteFile(pb, []byte(strings.Join(lines, "\n")), 0o644)
	}
	_ = exec.Command("apeos", "polybar").Start()
	_ = exec.Command("i3-msg", "restart").Run()
	notify("low", "ApeOS Zoom", fmt.Sprintf("DPI global passé à %d", dpi))
}

func cmdZoom(args []string) {
	if len(args) < 1 {
		fmt.Println("Usage: apeos zoom <dpi>  (ex: 96, 100, 120, 144)")
		os.Exit(1)
	}
	dpi, err := strconv.Atoi(args[0])
	if err != nil || dpi < 72 || dpi > 240 {
		fmt.Println("DPI invalide (72..240)")
		os.Exit(1)
	}
	applyZoom(dpi)
}

func cmdLock() {
	res := "1920x1080"
	if out, err := exec.Command("xrandr", "--current").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "*") {
				fields := strings.Fields(line)
				if len(fields) > 0 {
					res = fields[0]
					break
				}
			}
		}
	}
	wall := "/usr/share/backgrounds/apeos/wallpaper.png"
	lockImg := fmt.Sprintf("/tmp/apeos-lock-%s.png", res)
	if _, err := os.Stat(lockImg); err != nil {
		if _, err2 := os.Stat(wall); err2 == nil {
			_ = exec.Command("convert", wall, "-resize", res+"^", "-gravity", "center", "-extent", res,
				"-blur", "0x8", "-fill", ColBG0, "-colorize", "30%", lockImg).Run()
		}
	}
	if _, err := os.Stat(lockImg); err == nil {
		_ = exec.Command("i3lock", "-c", "131016", "-i", lockImg, "-e", "-f").Run()
	} else {
		_ = exec.Command("i3lock", "-c", "131016", "-e", "-f").Run()
	}
}

func cmdScratchpad() {
	out, err := exec.Command("i3-msg", "-t", "get_tree").Output()
	if err == nil && strings.Contains(string(out), `"apeos-scratchpad"`) {
		_ = exec.Command("i3-msg", `[class="apeos-scratchpad"] scratchpad show, move position center`).Run()
		return
	}
	_ = exec.Command("kitty", "--class", "apeos-scratchpad").Start()
}

func cmdNight() {
	flag := "/tmp/apeos-night.on"
	if _, err := os.Stat(flag); err == nil {
		_ = exec.Command("redshift", "-x").Run()
		_ = os.Remove(flag)
		notify("low", "ApeOS", "Mode nuit désactivé")
		return
	}
	_ = exec.Command("redshift", "-P", "-O", "3800").Run()
	_ = os.WriteFile(flag, []byte("1"), 0o644)
	notify("low", "ApeOS", "Mode nuit activé (3800K)")
}

func cmdKB(args []string) {
	target := ""
	if len(args) > 0 {
		target = strings.ToLower(strings.TrimSpace(args[0]))
	} else {
		out, _ := exec.Command("setxkbmap", "-query").Output()
		if strings.Contains(string(out), "layout:     fr") || strings.Contains(string(out), "layout: fr") {
			target = "us"
		} else {
			target = "fr"
		}
	}
	if target != "fr" && target != "us" {
		target = "fr"
	}
	_ = exec.Command("setxkbmap", target).Run()
	notify("low", "ApeOS", "Clavier : "+strings.ToUpper(target))
}

func cmdDND() {
	out, _ := exec.Command("dunstctl", "is-paused").Output()
	if strings.TrimSpace(string(out)) == "true" {
		_ = exec.Command("dunstctl", "set-paused", "false").Run()
		notify("low", "ApeOS", "Notifications activées")
		return
	}
	notify("low", "ApeOS", "Mode Ne pas déranger activé")
	time.Sleep(1200 * time.Millisecond)
	_ = exec.Command("dunstctl", "set-paused", "true").Run()
}

func cmdUpdate() {
	fmt.Println("==> Mise à jour d'ApeOS (apt update && apt upgrade)...")
	c := exec.Command("sudo", "apt-get", "update")
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Erreur apt-get update:", err)
		os.Exit(1)
	}
	u := exec.Command("sudo", "apt-get", "upgrade")
	u.Stdin, u.Stdout, u.Stderr = os.Stdin, os.Stdout, os.Stderr
	_ = u.Run()

	fmt.Println("\n==> Santé système :")
	for _, svc := range []string{"tlp.service", "zramswap.service", "earlyoom.service", "apparmor.service", "systemd-timesyncd.service", "fstrim.timer"} {
		st, _ := exec.Command("systemctl", "is-active", svc).Output()
		state := strings.TrimSpace(string(st))
		if state == "" {
			state = "inactive"
		}
		fmt.Printf("  %-28s : %s\n", svc, state)
	}
}

func detectPowerSupply() (bat, adp string) {
	bat, adp = "BAT0", "AC"
	entries, err := os.ReadDir("/sys/class/power_supply")
	if err != nil {
		return
	}
	foundBat, foundAdp := false, false
	for _, e := range entries {
		tBytes, err := os.ReadFile(filepath.Join("/sys/class/power_supply", e.Name(), "type"))
		if err != nil {
			continue
		}
		t := strings.TrimSpace(string(tBytes))
		if t == "Battery" && !foundBat {
			bat = e.Name()
			foundBat = true
		} else if t == "Mains" && !foundAdp {
			adp = e.Name()
			foundAdp = true
		}
	}
	return
}

func cmdPicom() {
	cfg := homePath(".config", "picom", "picom.conf")
	_ = exec.Command("killall", "-q", "picom").Run()
	time.Sleep(200 * time.Millisecond)

	isVM := exec.Command("systemd-detect-virt", "--quiet").Run() == nil
	if !isVM {
		if exec.Command("picom", "--config", cfg, "--vsync", "--use-damage", "-b").Run() == nil {
			time.Sleep(300 * time.Millisecond)
			if exec.Command("pgrep", "-x", "picom").Run() == nil {
				return
			}
		}
	}
	_ = exec.Command("picom", "--config", cfg, "--backend", "xrender", "--blur-method", "none", "--corner-radius", "0", "--no-fading-openclose", "-b").Run()
}

func cmdPolybar() {
	_ = exec.Command("killall", "-q", "polybar").Run()
	for i := 0; i < 10; i++ {
		if exec.Command("pgrep", "-x", "polybar").Run() != nil {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	cfg := homePath(".config", "polybar", "config.ini")
	monitors := []string{}
	if out, err := exec.Command("xrandr", "--query").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, " connected") {
				fields := strings.Fields(line)
				if len(fields) > 0 {
					monitors = append(monitors, fields[0])
				}
			}
		}
	}
	bat, adp := detectPowerSupply()
	baseEnv := append(os.Environ(), "APEOS_BATTERY="+bat, "APEOS_ADAPTER="+adp)
	if len(monitors) == 0 {
		c := exec.Command("polybar", "--reload", "apeos", "-c", cfg)
		c.Env = baseEnv
		_ = c.Start()
		return
	}
	for _, m := range monitors {
		c := exec.Command("polybar", "--reload", "apeos", "-c", cfg)
		c.Env = append(baseEnv, "MONITOR="+m)
		_ = c.Start()
	}
}

func cmdPowerMenu() {
	opts := "󰌾  Verrouiller\n󰍃  Déconnecter (i3)\n󰜉  Redémarrer\n⏻  Éteindre"
	_, ch := runRofi("ApeOS Power", opts, "window { width: 22%; } listview { lines: 4; }")
	switch {
	case strings.Contains(ch, "Verrouiller"):
		cmdLock()
	case strings.Contains(ch, "Déconnecter"):
		_ = exec.Command("i3-msg", "exit").Run()
	case strings.Contains(ch, "Redémarrer"):
		_ = exec.Command("systemctl", "reboot").Run()
	case strings.Contains(ch, "Éteindre"):
		_ = exec.Command("systemctl", "poweroff").Run()
	}
}

func cmdCyberMenu() {
	opts := strings.Join([]string{
		"󰓾  Définir la cible (Target)",
		"󰜺  Effacer la cible",
		"󰈀  Copier mon IP locale",
		"󰖂  Copier mon IP VPN",
		"󱎫  Chrono / Pomodoro",
		"󰕾  Mixeur Audio (pulsemixer)",
		"󰌌  Clavier AZERTY (FR)",
		"󰌌  Clavier QWERTY (US)",
	}, "\n")
	_, ch := runRofi("ApeOS", opts, "window { width: 30%; } listview { lines: 8; }")
	switch {
	case strings.Contains(ch, "Définir la cible"):
		_, t := runRofi("IP / Domaine cible", "", "window { width: 30%; } listview { lines: 0; }")
		if t != "" {
			setTarget(t)
		}
	case strings.Contains(ch, "Effacer la cible"):
		clearTarget()
	case strings.Contains(ch, "IP locale"):
		cmdIP([]string{"copy"})
	case strings.Contains(ch, "IP VPN"):
		cmdVPN([]string{"copy"})
	case strings.Contains(ch, "Chrono"):
		cmdTimer([]string{"menu"})
	case strings.Contains(ch, "Mixeur Audio"):
		_ = exec.Command("kitty", "-e", "pulsemixer").Start()
	case strings.Contains(ch, "AZERTY"):
		_ = exec.Command("setxkbmap", "fr").Run()
		notify("low", "ApeOS", "Clavier passé en AZERTY (FR)")
	case strings.Contains(ch, "QWERTY"):
		_ = exec.Command("setxkbmap", "us").Run()
		notify("low", "ApeOS", "Clavier passé en QWERTY (US)")
	}
}

func cmdCheatsheet() {
	sheet := strings.Join([]string{
		"Super + A              →  Centre de Contrôle ApeOS (Dashboard, Bureaux, Timer, Clip)",
		"Super + Shift + T      →  Agenda & Tâches (apeplan — alias : calendrier, todo)",
		"Super + Shift + A      →  Capture rapide d'événement / tâche (Rofi → apeplan)",
		"Super + Enter          →  Ouvrir Kitty (Zsh + Powerlevel10k)",
		"Super + Shift + Enter  →  Terminal Scratchpad flottant (à la demande)",
		"Super + E              →  Ouvrir Yazi (fichiers dans Kitty)",
		"Super + D              →  Lanceur d'applications (Rofi)",
		"Super + Shift + V      →  Presse-papiers Rofi (Alt+1 Pin, Alt+2 Suppr, Alt+3 Transform, Alt+4 Pause, Alt+5 Wipe)",
		"Super + C              →  Actions rapides (cible, IP, chrono, clavier)",
		"Super + Shift + N / K  →  Toggle Mode Nuit (3800K) / Clavier FR↔US",
		"Super + X / Super + L  →  Power Menu / Verrouiller l'écran",
		"Print / Super+Shift+S  →  Capture d'écran (Flameshot)",
		"Super + B              →  Firefox (Dusk Gibbon Startpage + uBlock + FoxyProxy)",
		"Super + 1..6           →  Changer de workspace (personnalisables via 'apeos ws')",
		"Suite ApeOS (alias)    →  calendrier • rss • pass • audio • net • bt • pod • mon",
		"Autres TUI             →  apeos • y • clin • kew • aerc • glow • lazygit • termshark",
	}, "\n")
	_, _ = runRofi("Raccourcis", sheet, "window { width: 60%; } listview { lines: 16; }")
}

func cmdInfo() {
	kernel, _ := exec.Command("uname", "-srm").Output()
	fmt.Printf("ApeOS 2.0 (Dusk Gibbon)\n  Kernel  : %s\n  IP      : %s\n  VPN     : %s\n  Cible   : %s\n  Aide    : Super+F1 | Super+A | apeos doctor\n",
		strings.TrimSpace(string(kernel)), getLocalIP(), getVPNIP(), getTarget())
}

func runCapture(name string, args ...string) string {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil && len(out) == 0 {
		return "(indisponible)"
	}
	return strings.TrimSpace(string(out))
}

func cmdDoctor() {
	var sb strings.Builder
	section := func(title, body string) {
		fmt.Fprintf(&sb, "\n=== %s ===\n%s\n", title, body)
	}

	section("SYSTÈME & KERNEL", runCapture("uname", "-a")+"\n"+runCapture("uptime"))
	section("TEMPS DE BOOT (systemd-analyze)", runCapture("systemd-analyze")+"\n"+runCapture("bash", "-c", "systemd-analyze blame 2>/dev/null | head -n 10"))
	section("MÉMOIRE & zRAM", runCapture("free", "-h")+"\n"+runCapture("zramctl"))
	section("TOP 10 CPU", runCapture("bash", "-c", "ps -eo pid,pcpu,pmem,comm --sort=-pcpu | head -n 11"))
	section("TOP 10 RAM", runCapture("bash", "-c", "ps -eo pid,pcpu,pmem,comm --sort=-pmem | head -n 11"))

	var procs []string
	for _, p := range []string{"i3", "polybar", "picom", "dunst", "pipewire", "wireplumber", "libvirtd"} {
		state := "OFF"
		if exec.Command("pgrep", "-x", p).Run() == nil {
			state = "OK"
		}
		procs = append(procs, fmt.Sprintf("%-14s : %s", p, state))
	}
	clipState := "OFF"
	if exec.Command("pgrep", "-f", "apeos clipd").Run() == nil {
		clipState = "OK"
	}
	procs = append(procs, fmt.Sprintf("%-14s : %s", "apeos clipd", clipState))
	section("SERVICES & DAEMONS APEOS", strings.Join(procs, "\n"))

	section("ERREURS JOURNALCTL (-p err)", runCapture("bash", "-c", "journalctl -p err -b --no-pager 2>/dev/null | tail -n 25"))
	section("ERREURS XORG", runCapture("bash", "-c", "grep -E '\\(EE\\)|\\(WW\\)' /var/log/Xorg.0.log 2>/dev/null | tail -n 20"))

	report := sb.String()
	_ = os.WriteFile("/tmp/apeos-doctor.txt", []byte(report), 0o644)
	fmt.Print(report)
	fmt.Println("\nRapport sauvegardé dans /tmp/apeos-doctor.txt")
}
