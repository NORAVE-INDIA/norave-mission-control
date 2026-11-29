package mail

import (
	"os"
	"strings"
	"testing"
)

func testBranded() Branded {
	return Branded{
		Preheader: "Choose your password and step inside.",
		Title:     "You are invited, Simranjot.",
		Lines:     []string{"Simran Dhindsa has invited you into NORAVE Mission Control, the quiet room where the house is run.", "Choose your password to finish setting up your account."},
		Button:    "Set up my account",
		URL:       "https://mc.example/invite/abc123",
		Note:      "The link works once and closes on 20 Nov 2026 at 10:06 PM IST.",
		Footer:    "If you were not expecting this invitation, you can ignore this email.",
	}
}

func TestBrandedRendersEveryPart(t *testing.T) {
	b := testBranded()
	html, err := b.HTML()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{b.Title, b.Lines[0], b.Lines[1], b.Note, b.Footer, `href="https://mc.example/invite/abc123"`, "Set up my account", "NORAVE", "Mission Control", "prefers-color-scheme: dark", "prefers-reduced-motion: no-preference", b.Preheader} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, banned := range []string{"—", " -- "} {
		if strings.Contains(html, banned) || strings.Contains(b.Text(), banned) {
			t.Errorf("dash %q in the email", banned)
		}
	}
	text := b.Text()
	if !strings.Contains(text, "Set up my account:\nhttps://mc.example/invite/abc123") || !strings.HasPrefix(text, "◆\nNORAVÉ\n\nYou are invited") {
		t.Fatalf("plain version: %q", text)
	}
	if p := os.Getenv("NORAVE_EMAIL_PREVIEW"); p != "" {
		_ = os.WriteFile(p, []byte(html), 0o600)
	}
}

func TestBrandedEscapesAndRefusesBadLinks(t *testing.T) {
	b := testBranded()
	b.Title = `<script>alert(1)</script>`
	b.URL = "javascript:alert(1)"
	html, err := b.HTML()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<script>alert") || strings.Contains(html, `href="javascript:`) {
		t.Fatal("values must be escaped and only web links allowed")
	}
}
