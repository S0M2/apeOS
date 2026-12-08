package main

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestIsSecretDetection(t *testing.T) {
	secrets := []string{
		"-----BEGIN OPENSSH " + "PRIVATE KEY-----\nabc\n-----END OPENSSH " + "PRIVATE KEY-----",
		"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9" + "." + "eyJzdWIiOiIxMjM0NTY3ODkwIn0" + "." + "dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U",
		"ghp_" + "1234567890abcdef1234567890abcdef",
		"AKIA" + "IOSFODNN7EXAMPLE",
		"sk-" + "1234567890abcdef1234567890",
	}
	for _, s := range secrets {
		if !isSecret(s) {
			t.Errorf("failed to detect secret: %q", s)
		}
	}
	nonSecrets := []string{
		"nmap -sC -sV 10.10.10.5",
		"https://apeos.local",
		"hello world",
	}
	for _, s := range nonSecrets {
		if isSecret(s) {
			t.Errorf("false positive secret on: %q", s)
		}
	}
}

func FuzzFormatClipPreview(f *testing.F) {
	f.Add("hello\nworld", false)
	f.Add(strings.Repeat("é", 200), true)
	f.Add("\x00\xff\xfe\r\n\t", false)
	f.Fuzz(func(t *testing.T, content string, pinned bool) {
		out := formatClipPreview(ClipItem{Content: content, Pinned: pinned})
		if strings.ContainsAny(out, "\r\n") {
			t.Fatalf("preview must be single-line, got %q", out)
		}
	})
}

func FuzzIsSecret(f *testing.F) {
	f.Add("-----BEGIN RSA " + "PRIVATE KEY-----")
	f.Add("normal text")
	f.Add(strings.Repeat("A", 50000))
	f.Fuzz(func(t *testing.T, s string) {
		_ = isSecret(s)
	})
}

func FuzzFmtDuration(f *testing.F) {
	f.Add(0.0)
	f.Add(-999.5)
	f.Add(3661.9)
	f.Add(1e9)
	f.Fuzz(func(t *testing.T, sec float64) {
		out := fmtDuration(sec)
		if !utf8.ValidString(out) || len(out) < 5 {
			t.Fatalf("invalid duration output: %q", out)
		}
	})
}

func FuzzBase64DecodeSafe(f *testing.F) {
	f.Add("aGVsbG8=")
	f.Add("!!!not-base64!!!")
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	})
}

func TestTodoSortingAndProgress(t *testing.T) {
	proj := TodoProject{
		Name: "Test",
		Items: []TodoItem{
			{ID: 1, Text: "done item", Done: true, Priority: 1},
			{ID: 2, Text: "low prio", Done: false, Priority: 3},
			{ID: 3, Text: "high prio", Done: false, Priority: 1},
		},
	}
	sortTodoItems(proj.Items)
	if proj.Items[0].ID != 3 || proj.Items[1].ID != 2 || proj.Items[2].ID != 1 {
		t.Fatalf("unexpected sort order: %+v", proj.Items)
	}
	done, total := projectProgress(proj)
	if done != 1 || total != 3 {
		t.Fatalf("expected 1/3, got %d/%d", done, total)
	}
}

func FuzzSanitizeTodoText(f *testing.F) {
	f.Add("hello\n\r\t\x1b[31mworld")
	f.Add(strings.Repeat("é", 300))
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		out := sanitizeTodoText(s)
		if strings.ContainsAny(out, "\r\n\x1b") {
			t.Fatalf("control char leaked: %q", out)
		}
		if len([]rune(out)) > 200 {
			t.Fatalf("exceeded 200 runes: %d", len([]rune(out)))
		}
	})
}

func TestExtractInlineTagsAndViews(t *testing.T) {
	txt, tags := extractInlineTags("Configurer WireGuard #cyber #vpn")
	if txt != "Configurer WireGuard" || tags != "#cyber #vpn" {
		t.Fatalf("unexpected parse: txt=%q tags=%q", txt, tags)
	}
	tm := newTodoModel()
	tm.width, tm.height = 120, 32
	if out := tm.View(); !strings.Contains(out, "APEOS TODO") {
		t.Fatalf("todo View() missing header")
	}
	mm := newMainModel(0)
	mm.width, mm.height = 120, 32
	if out := mm.View(); !strings.Contains(out, "APEOS 2.0") {
		t.Fatalf("main View() missing header")
	}
}
