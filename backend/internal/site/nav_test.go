package site

import (
	"strings"
	"testing"
)

func TestCheckNav(t *testing.T) {
	link := func(label, href string, on bool) FooterLink { return FooterLink{Label: label, Href: href, On: on} }
	tests := []struct {
		name string
		in   []FooterLink
		bad  map[string]string // field -> part of the message
	}{
		{"empty menu", nil, nil},
		{"store pages and an outside address", []FooterLink{link("Cowboy hats", "/collections/cowboy-hats", false), link("Amazon", "https://www.amazon.in/norave", true)}, nil},
		{"too many links", make([]FooterLink, maxNavLinks+1), map[string]string{"nav": "Keep the menu to 6 links"}},
		{"link without text", []FooterLink{link(" ", "/", true)}, map[string]string{"nav.0.label": "Give the link its text"}},
		{"text too long", []FooterLink{link(strings.Repeat("a", maxNavLabel+1), "/", true)}, map[string]string{"nav.0.label": "24 characters"}},
		{"script link", []FooterLink{link("Bad", "javascript:alert(1)", true)}, map[string]string{"nav.0.href": "page on this store"}},
		{"another site by slashes", []FooterLink{link("Bad", "//evil.test", false)}, map[string]string{"nav.0.href": "page on this store"}},
		{"plain http", []FooterLink{link("Bad", "http://example.com", true)}, map[string]string{"nav.0.href": "page on this store"}},
		{"special characters", []FooterLink{link("Hats\u0007", "/", true)}, map[string]string{"nav.0.label": "special characters"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, bad := checkNav(tt.in)
			for f, says := range tt.bad {
				if !strings.Contains(bad[f], says) {
					t.Errorf("%s = %q, want it to say %q (all: %v)", f, bad[f], says, bad)
				}
			}
			if tt.bad == nil {
				if len(bad) > 0 {
					t.Fatalf("refused: %v", bad)
				}
				if len(out) != len(tt.in) {
					t.Fatalf("stored %d links, want %d", len(out), len(tt.in))
				}
				for i, l := range tt.in {
					m := out[i].(map[string]any)
					if m["label"] != strings.TrimSpace(l.Label) || m["href"] != l.Href || m["hidden"] != !l.On {
						t.Errorf("link %d stored as %v", i, m)
					}
				}
			}
		})
	}
}

func TestNavOf(t *testing.T) {
	payload := map[string]any{"nav": []any{
		map[string]any{"label": "Hats", "href": "/collections/hats", "hidden": true},
		map[string]any{"label": "Belts", "href": "/products/belt"},
		"not a link",
	}}
	got := navOf(payload)
	want := []FooterLink{{"Hats", "/collections/hats", false}, {"Belts", "/products/belt", true}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d = %v, want %v", i, got[i], want[i])
		}
	}
	if n := navOf(map[string]any{}); n == nil || len(n) != 0 {
		t.Errorf("no menu should be an empty list, got %v", n)
	}
}
