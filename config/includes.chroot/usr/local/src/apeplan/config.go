package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type AppConfig struct {
	WeekStart        string // "monday" | "sunday"
	DefaultView      string // "week" | "month"
	HideDone         bool
	MorningSummary   string // "08:00"
	DefaultRemindMin int
	AccentColor      string
}

func defaultConfig() AppConfig {
	return AppConfig{
		WeekStart:        "monday",
		DefaultView:      "week",
		HideDone:         false,
		MorningSummary:   "08:00",
		DefaultRemindMin: 15,
		AccentColor:      "#ff7a3d",
	}
}

func configPath() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".config", "apeplan", "config.toml")
}

func loadConfig() AppConfig {
	cfg := defaultConfig()
	p := configPath()
	b, err := os.ReadFile(p)
	if err != nil {
		_ = saveConfig(cfg)
		return cfg
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch k {
		case "week_start":
			if v == "sunday" || v == "monday" {
				cfg.WeekStart = v
			}
		case "default_view":
			if v == "week" || v == "month" {
				cfg.DefaultView = v
			}
		case "hide_done":
			cfg.HideDone = v == "true"
		case "morning_summary":
			cfg.MorningSummary = v
		case "default_remind_min":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				cfg.DefaultRemindMin = n
			}
		case "accent_color":
			if strings.HasPrefix(v, "#") && len(v) == 7 {
				cfg.AccentColor = v
			}
		}
	}
	return cfg
}

func saveConfig(cfg AppConfig) error {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	content := fmt.Sprintf(`# ApePlan Configuration
week_start = %q
default_view = %q
hide_done = %v
morning_summary = %q
default_remind_min = %d
accent_color = %q
`, cfg.WeekStart, cfg.DefaultView, cfg.HideDone, cfg.MorningSummary, cfg.DefaultRemindMin, cfg.AccentColor)
	return os.WriteFile(p, []byte(content), 0o600)
}
