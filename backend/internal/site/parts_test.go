package site

import "testing"

func TestCheckParts(t *testing.T) {
	if !(DraftInput{}).empty() {
		t.Error("a save with no parts should be empty")
	}
	if (DraftInput{SEO: &SEO{}}).empty() {
		t.Error("a save with only search defaults is not empty")
	}
	parts, bad := checkParts(DraftInput{
		Fonts:        &Fonts{Heading: "playfair"},
		SEO:          &SEO{Title: "NORAVE", TitleTemplate: "%s | NORAVE"},
		Announcement: &Announcement{},
	})
	if len(bad) > 0 {
		t.Fatalf("unexpected refusals %v", bad)
	}
	if _, ok := parts["footer"]; ok {
		t.Error("a part left out must not be in the map, so the draft keeps it")
	}
	if v, ok := parts["announcement"]; !ok || v != nil {
		t.Errorf("an empty bar is sent as nil so the store shows none, got %v %v", v, ok)
	}
	if parts["fonts"].(map[string]any)["heading"] != "playfair" || parts["seo"].(map[string]any)["title"] != "NORAVE" {
		t.Errorf("parts = %v", parts)
	}
	_, bad = checkParts(DraftInput{Fonts: &Fonts{Heading: "nope"}, SEO: &SEO{TitleTemplate: "x"}})
	for _, f := range []string{"fonts.heading", "seo.title", "seo.title_template"} {
		if bad[f] == "" {
			t.Errorf("%s should be refused, all: %v", f, bad)
		}
	}
}
