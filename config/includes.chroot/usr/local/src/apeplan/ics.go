package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func normalizeICSURL(raw string) string {
	u := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(u), "webcal://") {
		return "https://" + u[len("webcal://"):]
	}
	return u
}

type FeedFetchResult struct {
	Events       []Item
	NotModified  bool
	ETag         string
	LastModified string
}

// fetchAndParseFeed gère :
// - URLs HTTP/HTTPS/webcal:// avec cache ETag / If-Modified-Since (304) & AuthHeader
// - Dossiers locaux (vdirsyncer / CalDAV local) ou fichiers .ics locaux (file:// ou /chemin)
func fetchAndParseFeed(feed CalFeed) (FeedFetchResult, error) {
	url := normalizeICSURL(feed.URL)

	// Support vdirsyncer / fichier ou dossier local
	if strings.HasPrefix(url, "file://") || strings.HasPrefix(url, "/") || strings.HasPrefix(url, "~") {
		localPath := strings.TrimPrefix(url, "file://")
		if strings.HasPrefix(localPath, "~") {
			h, _ := os.UserHomeDir()
			localPath = filepath.Join(h, localPath[1:])
		}
		info, err := os.Stat(localPath)
		if err != nil {
			return FeedFetchResult{}, err
		}
		if info.IsDir() {
			var all []Item
			entries, err := os.ReadDir(localPath)
			if err != nil {
				return FeedFetchResult{}, err
			}
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".ics") {
					if data, err := os.ReadFile(filepath.Join(localPath, e.Name())); err == nil {
						all = append(all, parseICS(string(data), feed.ID, feed.Name)...)
					}
				}
			}
			return FeedFetchResult{Events: all}, nil
		}
		data, err := os.ReadFile(localPath)
		if err != nil {
			return FeedFetchResult{}, err
		}
		return FeedFetchResult{Events: parseICS(string(data), feed.ID, feed.Name)}, nil
	}

	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return FeedFetchResult{}, fmt.Errorf("URL invalide (http/https/webcal/chemin local)")
	}
	client := &http.Client{Timeout: 12 * time.Second}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return FeedFetchResult{}, err
	}
	req.Header.Set("User-Agent", "apeplan/2.0")
	if feed.AuthHeader != "" {
		req.Header.Set("Authorization", feed.AuthHeader)
	}
	if feed.ETag != "" {
		req.Header.Set("If-None-Match", feed.ETag)
	}
	if feed.LastModified != "" {
		req.Header.Set("If-Modified-Since", feed.LastModified)
	}

	resp, err := client.Do(req)
	if err != nil {
		return FeedFetchResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return FeedFetchResult{NotModified: true, ETag: feed.ETag, LastModified: feed.LastModified}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return FeedFetchResult{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return FeedFetchResult{}, err
	}
	return FeedFetchResult{
		Events:       parseICS(string(data), feed.ID, feed.Name),
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
	}, nil
}

func unfoldICS(raw string) []string {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	rawLines := strings.Split(norm, "\n")
	out := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') && len(out) > 0 {
			out[len(out)-1] += line[1:]
		} else {
			out = append(out, line)
		}
	}
	return out
}

func unescapeICS(s string) string {
	r := strings.NewReplacer(`\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";", `\\`, `\`)
	return sanitizeText(r.Replace(s))
}

func parseICSTimeObj(params, val string) (t time.Time, tzName string, allDay, ok bool) {
	v := strings.TrimSpace(val)
	if len(v) == 8 && !strings.Contains(v, "T") {
		pt, err := time.ParseInLocation("20060102", v, time.Local)
		if err != nil {
			return time.Time{}, "", false, false
		}
		return pt, time.Local.String(), true, true
	}
	if strings.HasSuffix(v, "Z") {
		pt, err := time.Parse("20060102T150405Z", v)
		if err != nil {
			return time.Time{}, "", false, false
		}
		return pt, "UTC", false, true
	}
	loc := time.Local
	tzName = time.Local.String()
	for _, p := range strings.Split(params, ";") {
		if strings.HasPrefix(strings.ToUpper(p), "TZID=") {
			tz := strings.Trim(p[5:], `"`)
			if l, err := time.LoadLocation(tz); err == nil {
				loc = l
				tzName = tz
			}
		}
	}
	if pt, err := time.ParseInLocation("20060102T150405", v, loc); err == nil {
		return pt, tzName, false, true
	}
	return time.Time{}, "", false, false
}

// parseICS extrait tous les VEVENT avec gestion multi-jours, RRULE (DAILY/WEEKLY/MONTHLY + EXDATE) et DST.
func parseICS(raw, feedID, feedName string) []Item {
	lines := unfoldICS(raw)
	var events []Item
	inEvent := false

	var uid, summary, location, rrule, tzName string
	var startT, endT time.Time
	var hasStart, hasEnd, allDay bool
	var exdates map[string]bool

	flush := func() {
		if !hasStart || summary == "" {
			return
		}
		base := Item{
			Type:            "event",
			Status:          "open",
			Priority:        2,
			Project:         "Agenda",
			Title:           summary,
			Location:        location,
			TZ:              tzName,
			RRule:           rrule,
			FeedID:          feedID,
			FeedName:        feedName,
			ExternalUID:     uid,
			AllDay:          allDay,
			RemindBeforeMin: 15,
		}
		dur := time.Hour
		if hasEnd && endT.After(startT) {
			dur = endT.Sub(startT)
		}

		// Expansion RRULE (jusqu'à 60 occurrences sur 6 mois) ou occurrence unique
		starts := []time.Time{startT}
		if rrule != "" {
			starts = expandRRule(startT, rrule, exdates)
		}

		for _, occStart := range starts {
			occEnd := occStart.Add(dur)
			// Événement multi-jours (all-day ou > 24h)
			if allDay && hasEnd {
				days := int(dur.Hours() / 24)
				if days < 1 {
					days = 1
				}
				if days > 31 {
					days = 31
				}
				for d := 0; d < days; d++ {
					dayT := occStart.AddDate(0, 0, d)
					it := base
					it.ID = newULID()
					it.DueDate = dayT.Format("2006-01-02")
					events = append(events, it)
				}
				continue
			}

			it := base
			it.ID = newULID()
			if !allDay {
				it.StartAt = occStart.UTC().Format(time.RFC3339)
				it.EndAt = occEnd.UTC().Format(time.RFC3339)
				it.DueDate = occStart.In(time.Local).Format("2006-01-02")
			} else {
				it.DueDate = occStart.Format("2006-01-02")
			}
			events = append(events, it)
		}
	}

	for _, line := range lines {
		trim := strings.TrimSpace(line)
		switch trim {
		case "BEGIN:VEVENT":
			inEvent = true
			uid, summary, location, rrule, tzName = "", "", "", "", ""
			startT, endT = time.Time{}, time.Time{}
			hasStart, hasEnd, allDay = false, false, false
			exdates = map[string]bool{}
			continue
		case "END:VEVENT":
			if inEvent {
				flush()
			}
			inEvent = false
			continue
		}
		if !inEvent {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon < 1 {
			continue
		}
		left, val := line[:colon], line[colon+1:]
		prop, params := left, ""
		if semi := strings.IndexByte(left, ';'); semi >= 0 {
			prop, params = left[:semi], left[semi+1:]
		}
		switch strings.ToUpper(prop) {
		case "UID":
			uid = strings.TrimSpace(val)
		case "SUMMARY":
			summary = unescapeICS(val)
		case "LOCATION":
			location = unescapeICS(val)
		case "RRULE":
			rrule = strings.TrimSpace(val)
		case "EXDATE":
			for _, part := range strings.Split(val, ",") {
				if t, _, _, ok := parseICSTimeObj(params, part); ok {
					exdates[t.In(time.Local).Format("2006-01-02")] = true
				}
			}
		case "DTSTART":
			if t, tz, ad, ok := parseICSTimeObj(params, val); ok {
				startT, tzName, allDay, hasStart = t, tz, ad, true
			}
		case "DTEND":
			if t, _, _, ok := parseICSTimeObj(params, val); ok {
				endT, hasEnd = t, true
			}
		}
	}
	return events
}

// expandRRule déroule DAILY / WEEKLY / MONTHLY en conservant l'heure locale (DST-safe !).
func expandRRule(start time.Time, rrule string, exdates map[string]bool) []time.Time {
	kv := map[string]string{}
	for _, p := range strings.Split(strings.ToUpper(rrule), ";") {
		if k, v, ok := strings.Cut(p, "="); ok {
			kv[k] = v
		}
	}
	freq := kv["FREQ"]
	if freq != "DAILY" && freq != "WEEKLY" && freq != "MONTHLY" {
		return []time.Time{start}
	}
	interval := 1
	if n, err := strconv.Atoi(kv["INTERVAL"]); err == nil && n > 0 {
		interval = n
	}
	maxCount := 40
	if n, err := strconv.Atoi(kv["COUNT"]); err == nil && n > 0 && n < maxCount {
		maxCount = n
	}
	until := time.Now().AddDate(0, 6, 0)
	if u := kv["UNTIL"]; u != "" {
		if t, _, _, ok := parseICSTimeObj("", u); ok {
			until = t
		}
	}

	var out []time.Time
	cur := start
	for i := 0; i < 200 && len(out) < maxCount; i++ {
		if cur.After(until) {
			break
		}
		if !exdates[cur.In(time.Local).Format("2006-01-02")] {
			out = append(out, cur)
		}
		switch freq {
		case "DAILY":
			cur = cur.AddDate(0, 0, interval)
		case "WEEKLY":
			cur = cur.AddDate(0, 0, 7*interval)
		case "MONTHLY":
			cur = cur.AddDate(0, interval, 0)
		}
	}
	if len(out) == 0 {
		return []time.Time{start}
	}
	return out
}
