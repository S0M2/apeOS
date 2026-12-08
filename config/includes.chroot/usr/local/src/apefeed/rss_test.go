package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseRSSAtomAndOPML(t *testing.T) {
	rssSample := `<?xml version="1.0"?>
<rss version="2.0"><channel>
  <item>
    <title>CVE-2026-0001 &amp; OpenSSH</title>
    <link>https://example.com/cve</link>
    <description><![CDATA[<p>Faille <b>critique</b>.<br/>Mettre à jour.</p>]]></description>
    <pubDate>Tue, 08 Dec 2026 10:00:00 +0000</pubDate>
  </item>
</channel></rss>`

	arts := parseFeedXML([]byte(rssSample), "f1", "CERT-FR")
	if len(arts) != 1 || arts[0].Title != "CVE-2026-0001 & OpenSSH" || !strings.Contains(arts[0].Body, "Faille critique.") {
		t.Fatalf("unexpected RSS parse: %+v", arts)
	}

	atomSample := `<?xml version="1.0"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <id>tag:1</id>
    <title>Release Linux 7.4</title>
    <link href="https://kernel.org" rel="alternate"/>
    <summary>Nouveau noyau</summary>
    <updated>2026-12-08T12:00:00Z</updated>
  </entry>
</feed>`

	aArts := parseFeedXML([]byte(atomSample), "f2", "Kernel")
	if len(aArts) != 1 || aArts[0].Link != "https://kernel.org" {
		t.Fatalf("unexpected Atom parse: %+v", aArts)
	}

	opml := exportOPML([]Feed{{Name: "CERT-FR", URL: "https://cert.ssi.gouv.fr/feed/"}})
	parsed := parseOPML([]byte(opml))
	if len(parsed) != 1 || parsed[0].Name != "CERT-FR" {
		t.Fatalf("unexpected OPML roundtrip: %+v", parsed)
	}
}

func TestDBAndViewRender(t *testing.T) {
	db, err := openDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	feeds := db.ListFeeds()
	if len(feeds) < 3 {
		t.Fatalf("expected default feeds seeded, got %d", len(feeds))
	}
	db.UpsertArticles(feeds[0], []Article{{Title: "Test Alert", Link: "https://example.com", Body: "Détail alerte"}})
	if db.TotalUnread() != 1 {
		t.Fatalf("expected 1 unread, got %d", db.TotalUnread())
	}

	m := newModel(db)
	m.width, m.height = 120, 34
	if !strings.Contains(m.View(), "APEFEED") {
		t.Fatalf("missing APEFEED header")
	}

	// Vérifie la purge > 30 jours (non favoris supprimés, favoris conservés à vie)
	oldDate := "2020-01-01T00:00:00Z"
	_, _ = db.sql.Exec(`INSERT INTO articles(id,feed_id,feed_name,title,link,body,published_at,read,starred,fetched_at) VALUES ('old1','f','F','Old Normal','','','',1,0,?)`, oldDate)
	_, _ = db.sql.Exec(`INSERT INTO articles(id,feed_id,feed_name,title,link,body,published_at,read,starred,fetched_at) VALUES ('old2','f','F','Old Starred','','','',1,1,?)`, oldDate)
	db.PruneOldArticles(30)
	var cnt int
	_ = db.sql.QueryRow(`SELECT COUNT(*) FROM articles WHERE id='old1'`).Scan(&cnt)
	if cnt != 0 {
		t.Fatalf("expected old non-starred article to be pruned")
	}
	_ = db.sql.QueryRow(`SELECT COUNT(*) FROM articles WHERE id='old2'`).Scan(&cnt)
	if cnt != 1 {
		t.Fatalf("expected old starred article to be kept forever")
	}
}

func TestFetchFeedSyncETagAndDeduplication(t *testing.T) {
	phase := 1
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch phase {
		case 1:
			w.Header().Set("ETag", `"v1"`)
			_, _ = w.Write([]byte(`<rss version="2.0"><channel><item><title>Article 1</title><link>https://ex/1</link><guid>g1</guid></item></channel></rss>`))
		case 2:
			if r.Header.Get("If-None-Match") != `"v1"` {
				t.Errorf("expected If-None-Match \"v1\", got %q", r.Header.Get("If-None-Match"))
			}
			w.WriteHeader(http.StatusNotModified)
		case 3:
			w.Header().Set("ETag", `"v2"`)
			_, _ = w.Write([]byte(`<rss version="2.0"><channel>
				<item><title>Article 1</title><link>https://ex/1</link><guid>g1</guid></item>
				<item><title>Article 2</title><link>https://ex/2</link><guid>g2</guid></item>
			</channel></rss>`))
		case 4:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	db, err := openDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	feed := Feed{ID: "test-feed", Name: "Test", URL: srv.URL}
	_ = db.UpsertFeed(feed)

	// 1. Premier sync -> 1 article + ETag "v1"
	res1, err := fetchFeed(feed)
	if err != nil || res1.NotModified || res1.ETag != `"v1"` {
		t.Fatalf("phase 1 failed: res=%+v err=%v", res1, err)
	}
	if added := db.UpsertArticles(feed, res1.Articles); added != 1 {
		t.Fatalf("expected 1 added, got %d", added)
	}
	feed.ETag = res1.ETag

	// 2. Deuxième sync avec ETag -> 304 Not Modified
	phase = 2
	res2, err := fetchFeed(feed)
	if err != nil || !res2.NotModified {
		t.Fatalf("phase 2 expected 304 NotModified, got res=%+v err=%v", res2, err)
	}

	// 3. Troisième sync avec nouvel article -> déduplication (seulement +1 ajouté, total 2)
	phase = 3
	res3, err := fetchFeed(feed)
	if err != nil || res3.NotModified || res3.ETag != `"v2"` {
		t.Fatalf("phase 3 failed: res=%+v err=%v", res3, err)
	}
	if added := db.UpsertArticles(feed, res3.Articles); added != 1 {
		t.Fatalf("expected +1 deduplicated article, got %d", added)
	}

	// 4. Erreur serveur 500 -> le cache existant (2 articles) reste intact
	phase = 4
	if _, err := fetchFeed(feed); err == nil {
		t.Fatalf("phase 4 expected HTTP 500 error")
	}
	if got := len(db.ListArticles("test-feed", 0, "")); got != 2 {
		t.Fatalf("expected 2 cached articles preserved after error, got %d", got)
	}
}

func FuzzParseFeedXML(f *testing.F) {
	f.Add([]byte(`<rss><channel><item><title>T</title><description>&lt;script&gt;x&lt;/script&gt;ok</description></item></channel></rss>`))
	f.Add([]byte(`<feed><entry><title>A</title></entry></feed>`))
	f.Add([]byte(`<<<not xml`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_ = parseFeedXML(data, "f", "n")
	})
}
