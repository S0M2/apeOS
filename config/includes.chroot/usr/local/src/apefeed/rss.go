package main

import (
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type FetchResult struct {
	Articles     []Article
	NotModified  bool
	ETag         string
	LastModified string
}

func fetchFeed(f Feed) (FetchResult, error) {
	client := &http.Client{Timeout: 12 * time.Second}
	req, err := http.NewRequest("GET", f.URL, nil)
	if err != nil {
		return FetchResult{}, err
	}
	req.Header.Set("User-Agent", "apefeed/1.0")
	if f.ETag != "" {
		req.Header.Set("If-None-Match", f.ETag)
	}
	if f.LastModified != "" {
		req.Header.Set("If-Modified-Since", f.LastModified)
	}
	resp, err := client.Do(req)
	if err != nil {
		return FetchResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return FetchResult{NotModified: true, ETag: f.ETag, LastModified: f.LastModified}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return FetchResult{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return FetchResult{}, err
	}
	return FetchResult{
		Articles:     parseFeedXML(data, f.ID, f.Name),
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
	}, nil
}

// Structures RSS 2.0, RDF 1.0 et Atom 1.0
type rssDoc struct {
	Channel struct {
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			Description string `xml:"description"`
			Content     string `xml:"encoded"`
			PubDate     string `xml:"pubDate"`
			GUID        string `xml:"guid"`
		} `xml:"item"`
	} `xml:"channel"`
	RDFItems []struct {
		Title       string `xml:"title"`
		Link        string `xml:"link"`
		Description string `xml:"description"`
		Date        string `xml:"date"`
	} `xml:"item"`
}

type atomDoc struct {
	Entries []struct {
		ID        string `xml:"id"`
		Title     string `xml:"title"`
		Summary   string `xml:"summary"`
		Content   string `xml:"content"`
		Updated   string `xml:"updated"`
		Published string `xml:"published"`
		Links     []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
		} `xml:"link"`
	} `xml:"entry"`
}

func parseFeedXML(data []byte, feedID, feedName string) []Article {
	var out []Article

	// 1. Essayer RSS 2.0 / RDF 1.0
	var rss rssDoc
	if xml.Unmarshal(data, &rss) == nil {
		for _, it := range rss.Channel.Items {
			title := cleanSingleLine(stripHTML(it.Title))
			if title == "" {
				continue
			}
			body := it.Content
			if strings.TrimSpace(body) == "" {
				body = it.Description
			}
			out = append(out, Article{
				ID:          hashID(feedID + "|" + it.GUID + "|" + it.Link + "|" + title),
				FeedID:      feedID,
				FeedName:    feedName,
				Title:       title,
				Link:        strings.TrimSpace(it.Link),
				Body:        stripHTML(body),
				PublishedAt: parseFeedDate(it.PubDate),
			})
		}
		for _, it := range rss.RDFItems {
			title := cleanSingleLine(stripHTML(it.Title))
			if title == "" {
				continue
			}
			out = append(out, Article{
				ID:          hashID(feedID + "|" + it.Link + "|" + title),
				FeedID:      feedID,
				FeedName:    feedName,
				Title:       title,
				Link:        strings.TrimSpace(it.Link),
				Body:        stripHTML(it.Description),
				PublishedAt: parseFeedDate(it.Date),
			})
		}
		if len(out) > 0 {
			return out
		}
	}

	// 2. Essayer Atom 1.0
	var atom atomDoc
	if xml.Unmarshal(data, &atom) == nil {
		for _, e := range atom.Entries {
			title := cleanSingleLine(stripHTML(e.Title))
			if title == "" {
				continue
			}
			link := ""
			for _, l := range e.Links {
				if l.Rel == "" || l.Rel == "alternate" {
					link = l.Href
					break
				}
			}
			if link == "" && len(e.Links) > 0 {
				link = e.Links[0].Href
			}
			body := e.Content
			if strings.TrimSpace(body) == "" {
				body = e.Summary
			}
			dt := e.Published
			if dt == "" {
				dt = e.Updated
			}
			out = append(out, Article{
				ID:          hashID(feedID + "|" + e.ID + "|" + link + "|" + title),
				FeedID:      feedID,
				FeedName:    feedName,
				Title:       title,
				Link:        strings.TrimSpace(link),
				Body:        stripHTML(body),
				PublishedAt: parseFeedDate(dt),
			})
		}
	}
	return out
}

func parseFeedDate(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Now().UTC().Format(time.RFC3339)
	}
	layouts := []string{
		time.RFC3339,
		time.RFC3339Nano,
		time.RFC1123Z,
		time.RFC1123,
		time.RFC822Z,
		time.RFC822,
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"Mon, 2 Jan 2006 15:04:05 MST",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return time.Now().UTC().Format(time.RFC3339)
}

var (
	reScript  = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	reBlock   = regexp.MustCompile(`(?i)</?(p|div|br|li|h[1-6]|tr)[^>]*>`)
	reTag     = regexp.MustCompile(`<[^>]+>`)
	reMultiNL = regexp.MustCompile(`\n{3,}`)
)

func stripHTML(s string) string {
	s = reScript.ReplaceAllString(s, "")
	s = reBlock.ReplaceAllString(s, "\n")
	s = reTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	var clean []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" {
			clean = append(clean, t)
		}
	}
	return reMultiNL.ReplaceAllString(strings.Join(clean, "\n\n"), "\n\n")
}

func cleanSingleLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// --- Import / Export OPML ---

type opmlDoc struct {
	XMLName xml.Name `xml:"opml"`
	Version string   `xml:"version,attr"`
	Body    struct {
		Outlines []opmlOutline `xml:"outline"`
	} `xml:"body"`
}

type opmlOutline struct {
	Text     string        `xml:"text,attr"`
	Title    string        `xml:"title,attr"`
	XMLURL   string        `xml:"xmlUrl,attr"`
	Children []opmlOutline `xml:"outline"`
}

func parseOPML(data []byte) []Feed {
	var doc opmlDoc
	if xml.Unmarshal(data, &doc) != nil {
		return nil
	}
	var out []Feed
	var walk func(list []opmlOutline, cat string)
	walk = func(list []opmlOutline, cat string) {
		for _, o := range list {
			if o.XMLURL != "" {
				nm := o.Title
				if nm == "" {
					nm = o.Text
				}
				if nm == "" {
					nm = o.XMLURL
				}
				out = append(out, Feed{Name: nm, Category: cat, URL: o.XMLURL})
			} else if len(o.Children) > 0 {
				subCat := o.Text
				if subCat == "" {
					subCat = cat
				}
				walk(o.Children, subCat)
			}
		}
	}
	walk(doc.Body.Outlines, "Tech")
	return out
}

func exportOPML(feeds []Feed) string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n<opml version=\"2.0\">\n  <head><title>ApeFeed</title></head>\n  <body>\n")
	for _, f := range feeds {
		sb.WriteString(fmt.Sprintf("    <outline text=%q title=%q type=\"rss\" xmlUrl=%q />\n", f.Name, f.Name, f.URL))
	}
	sb.WriteString("  </body>\n</opml>\n")
	return sb.String()
}
