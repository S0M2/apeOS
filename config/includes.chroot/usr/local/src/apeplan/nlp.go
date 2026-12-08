package main

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	reHour     = regexp.MustCompile(`(?i)^(\d{1,2})(?:h|:)(\d{2})?$`)
	reInDays   = regexp.MustCompile(`(?i)^dans\s+(\d+)\s*j(?:ours?)?$`)
	reISO      = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reDM       = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})$`)
	frDayIndex = map[string]time.Weekday{
		"dimanche": time.Sunday, "lundi": time.Monday, "mardi": time.Tuesday,
		"mercredi": time.Wednesday, "jeudi": time.Thursday, "vendredi": time.Friday, "samedi": time.Saturday,
	}
)

func extractInlineTags(raw string) (string, string) {
	words := strings.Fields(raw)
	var textParts, tagParts []string
	for _, w := range words {
		if strings.HasPrefix(w, "#") && len(w) > 1 {
			tagParts = append(tagParts, w)
		} else {
			textParts = append(textParts, w)
		}
	}
	return sanitizeText(strings.Join(textParts, " ")), sanitizeText(strings.Join(tagParts, " "))
}

// parseQuickCapture transforme une phrase naturelle en Item typé :
// ex: "demain 14h dentiste #santé" -> event demain 14:00 + rappel 1h avant
// ex: "vendredi rendre TP #ecole !1" -> task due vendredi P1
// ex: "note: idées apeos #dev" -> note
// ex: "acheter câble USB-C" -> inbox
func parseQuickCapture(raw string, now time.Time) Item {
	s := strings.TrimSpace(raw)
	it := Item{
		Type:     "inbox",
		Status:   "open",
		Priority: 2,
		Project:  "Général",
		TZ:       now.Location().String(),
	}

	// Préfixes explicites
	low := strings.ToLower(s)
	switch {
	case strings.HasPrefix(low, "note:"):
		it.Type = "note"
		s = strings.TrimSpace(s[5:])
	case strings.HasPrefix(low, "rappel:"):
		it.Type = "reminder"
		s = strings.TrimSpace(s[7:])
	case strings.HasPrefix(low, "rappel "):
		it.Type = "reminder"
		s = strings.TrimSpace(s[7:])
	case strings.HasPrefix(low, "todo:"):
		it.Type = "task"
		s = strings.TrimSpace(s[5:])
	case strings.HasPrefix(low, "tache:") || strings.HasPrefix(low, "tâche:"):
		it.Type = "task"
		idx := strings.IndexByte(s, ':')
		s = strings.TrimSpace(s[idx+1:])
	case strings.HasPrefix(low, "habitude:"):
		it.Type = "habit"
		it.Project = "Habitudes"
		s = strings.TrimSpace(s[9:])
	}

	// "dans Xj"
	if m := regexp.MustCompile(`(?i)\bdans\s+(\d+)\s*j(?:ours?)?\b`).FindStringSubmatchIndex(s); m != nil {
		sub := s[m[0]:m[1]]
		if dm := reInDays.FindStringSubmatch(sub); dm != nil {
			n, _ := strconv.Atoi(dm[1])
			it.DueDate = now.AddDate(0, 0, n).Format("2006-01-02")
			s = strings.TrimSpace(s[:m[0]] + " " + s[m[1]:])
		}
	}

	words := strings.Fields(s)
	var titleParts, tagParts []string
	hasDate := it.DueDate != ""
	var targetDate time.Time
	if hasDate {
		targetDate, _ = time.ParseInLocation("2006-01-02", it.DueDate, now.Location())
	}
	hasTime := false
	hour, minute := 0, 0

	for _, w := range words {
		wl := strings.ToLower(w)
		switch {
		case strings.HasPrefix(w, "#") && len(w) > 1:
			tagParts = append(tagParts, w)
			continue
		case wl == "!1" || wl == "!p1":
			it.Priority = 1
			continue
		case wl == "!2" || wl == "!p2":
			it.Priority = 2
			continue
		case wl == "!3" || wl == "!p3":
			it.Priority = 3
			continue
		case wl == "aujourd'hui" || wl == "aujourdhui" || wl == "ajd":
			targetDate = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			hasDate = true
			continue
		case wl == "demain":
			d := now.AddDate(0, 0, 1)
			targetDate = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, now.Location())
			hasDate = true
			continue
		case wl == "apres-demain" || wl == "après-demain":
			d := now.AddDate(0, 0, 2)
			targetDate = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, now.Location())
			hasDate = true
			continue
		}

		if wd, ok := frDayIndex[wl]; ok && !hasDate {
			diff := (int(wd) - int(now.Weekday()) + 7) % 7
			if diff == 0 {
				diff = 7
			}
			d := now.AddDate(0, 0, diff)
			targetDate = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, now.Location())
			hasDate = true
			continue
		}
		if reISO.MatchString(w) && !hasDate {
			if t, err := time.ParseInLocation("2006-01-02", w, now.Location()); err == nil {
				targetDate = t
				hasDate = true
				continue
			}
		}
		if m := reDM.FindStringSubmatch(w); m != nil && !hasDate {
			day, _ := strconv.Atoi(m[1])
			mon, _ := strconv.Atoi(m[2])
			if day >= 1 && day <= 31 && mon >= 1 && mon <= 12 {
				targetDate = time.Date(now.Year(), time.Month(mon), day, 0, 0, 0, 0, now.Location())
				hasDate = true
				continue
			}
		}
		if m := reHour.FindStringSubmatch(w); m != nil && !hasTime {
			h, _ := strconv.Atoi(m[1])
			min := 0
			if m[2] != "" {
				min, _ = strconv.Atoi(m[2])
			}
			if h >= 0 && h <= 23 && min >= 0 && min <= 59 {
				hour, minute = h, min
				hasTime = true
				continue
			}
		}
		titleParts = append(titleParts, w)
	}

	it.Title = sanitizeText(strings.Join(titleParts, " "))
	it.Tags = sanitizeText(strings.Join(tagParts, " "))

	if hasTime {
		if !hasDate {
			targetDate = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			hasDate = true
		}
		start := time.Date(targetDate.Year(), targetDate.Month(), targetDate.Day(), hour, minute, 0, 0, now.Location())
		it.StartAt = start.UTC().Format(time.RFC3339)
		it.EndAt = start.Add(time.Hour).UTC().Format(time.RFC3339)
		it.DueDate = start.Format("2006-01-02")
		if it.Type == "inbox" {
			it.Type = "event"
		}
		if it.Type == "event" {
			it.RemindBeforeMin = 60
		}
	} else if hasDate {
		it.DueDate = targetDate.Format("2006-01-02")
		if it.Type == "inbox" {
			it.Type = "task"
		}
	}
	return it
}
