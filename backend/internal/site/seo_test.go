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
	if s != (SEO{"NORAVE", "%s | NORAVE", "d"}) {
		t.Errorf("seoOf = %+v", s)
	}
	out := map[string]any{}
	seoFlat(s, out)
	if out["seo_template"] != "%s | NORAVE" || out["seo_description"] != "d" {
		t.Errorf("flat = %v", out)
	}
	if seoOf(map[string]any{}) != (SEO{}) {
		t.Error("a payload without seo should read as empty")
	}
}
