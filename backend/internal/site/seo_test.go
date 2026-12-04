package site

import (
	"strings"
	"testing"
)

func TestCheckSEO(t *testing.T) {
	good := SEO{Title: " NORAVE ", TitleTemplate: "%s | NORAVE", Description: "Western wear."}
	tests := []struct {
		name string
		in   SEO
		bad  map[string]string // field -> part of the message
	}{
		{"the defaults", good, nil},
		{"no description", SEO{Title: "NORAVE", TitleTemplate: "%s | NORAVE"}, nil},
		{"no title", SEO{Title: " ", TitleTemplate: "%s | NORAVE"}, map[string]string{"seo.title": "Give the store a title"}},
		{"title too long", SEO{Title: strings.Repeat("a", maxSEOTitle+1), TitleTemplate: "%s"}, map[string]string{"seo.title": "60 characters"}},
		{"pattern without the page", SEO{Title: "NORAVE", TitleTemplate: "NORAVE"}, map[string]string{"seo.title_template": "Put %s once"}},
		{"pattern with the page twice", SEO{Title: "NORAVE", TitleTemplate: "%s %s"}, map[string]string{"seo.title_template": "Put %s once"}},
		{"another percent", SEO{Title: "NORAVE", TitleTemplate: "%s | 50% off"}, map[string]string{"seo.title_template": "% sign only"}},
		{"another verb", SEO{Title: "NORAVE", TitleTemplate: "%s %d"}, map[string]string{"seo.title_template": "% sign only"}},
		{"description too long", SEO{Title: "NORAVE", TitleTemplate: "%s", Description: strings.Repeat("a", maxSEODescription+1)}, map[string]string{"seo.description": "160 characters"}},
		{"special characters", SEO{Title: "NOR\u0007AVE", TitleTemplate: "%s"}, map[string]string{"seo.title": "special characters"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, bad := checkSEO(tt.in)
			for f, says := range tt.bad {
				if !strings.Contains(bad[f], says) {
					t.Errorf("%s = %q, want it to say %q (all: %v)", f, bad[f], says, bad)
				}
			}
			if tt.bad == nil && len(bad) > 0 {
				t.Errorf("unexpected refusals %v", bad)
			}
			if tt.bad == nil && out["title"] != strings.TrimSpace(tt.in.Title) {
				t.Errorf("title = %v", out["title"])
			}
		})
	}
}

func TestSEOOfAndFlat(t *testing.T) {
	s := seoOf(map[string]any{"seo": map[string]any{"title": "NORAVE", "title_template": "%s | NORAVE", "description": "d"}})
	if s.Title != "NORAVE" || s.TitleTemplate != "%s | NORAVE" || s.Description != "d" || s.AITrainingOff == nil || *s.AITrainingOff {
		t.Errorf("seoOf = %+v", s)
	}
	out := map[string]any{}
	seoFlat(s, out)
	if out["seo_template"] != "%s | NORAVE" || out["seo_description"] != "d" || out["seo_ai_training"] != "Allowed" {
		t.Errorf("flat = %v", out)
	}
	if e := seoOf(map[string]any{}); e.Title != "" || *e.AITrainingOff {
		t.Error("a payload without seo should read as empty")
	}
}

func TestAITrainingSwitch(t *testing.T) {
	closed := seoOf(map[string]any{"seo": map[string]any{"title": "NORAVÉ", "ai_training_off": true}})
	if !*closed.AITrainingOff {
		t.Fatal("seoOf lost the switch")
	}
	yes := true
	if out, _ := checkSEO(SEO{Title: "NORAVÉ", TitleTemplate: "%s", AITrainingOff: &yes}); out["ai_training_off"] != true {
		t.Errorf("checkSEO dropped the switch: %v", out)
	}
	base := map[string]any{"seo": map[string]any{"title": "NORAVÉ", "ai_training_off": false}}
	flip := map[string]any{"seo": map[string]any{"title": "NORAVÉ", "ai_training_off": true}}
	same := map[string]any{"seo": map[string]any{"title": "New title", "ai_training_off": false}}
	tests := []struct {
		name  string
		role  string
		parts map[string]any
		ok    bool
	}{
		{"owner flips it", "owner", flip, true},
		{"admin flips it", "admin", flip, true},
		{"editor may not flip it", "editor", flip, false},
		{"editor saves other SEO fields", "editor", same, true},
		{"a save without SEO", "viewer", map[string]any{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := guardedSwitchesAllowed(Actor{Role: tt.role}, base, tt.parts)
			if (err == nil) != tt.ok {
				t.Errorf("err = %v, want ok %v", err, tt.ok)
			}
		})
	}
	// A save that leaves the switch out keeps it closed, and an editor doing so is not refused.
	left := map[string]any{"seo": map[string]any{"title": "New title"}}
	if err := guardedSwitchesAllowed(Actor{Role: "editor"}, flip, left); err != nil {
		t.Errorf("a save without the switch: %v", err)
	}
	if left["seo"].(map[string]any)["ai_training_off"] != true {
		t.Error("a save without the switch must keep it closed")
	}
	// The feed switch follows the same rule.
	if err := guardedSwitchesAllowed(Actor{Role: "editor"}, base, map[string]any{"seo": map[string]any{"feed_off": true}}); err == nil {
		t.Error("an editor may not take the feed down")
	}
	if err := guardedSwitchesAllowed(Actor{Role: "admin"}, base, map[string]any{"seo": map[string]any{"feed_off": true}}); err != nil {
		t.Errorf("an admin may: %v", err)
	}
	// A site saved before the switch existed reads as allowed, and an editor keeping it that way is fine.
	if err := guardedSwitchesAllowed(Actor{Role: "editor"}, map[string]any{}, same); err != nil {
		t.Errorf("old site: %v", err)
	}
}
