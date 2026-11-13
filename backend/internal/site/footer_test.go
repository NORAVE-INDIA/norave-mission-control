package site

import (
	"strings"
	"testing"
)

func TestCheckFooter(t *testing.T) {
	link := func(label, href string, on bool) FooterLink { return FooterLink{Label: label, Href: href, On: on} }
	tests := []struct {
		name string
		in   Footer
		bad  []string // fields that must be refused
	}{
		{"the approved starting footer", Footer{
			Note:    "The House of Western Couture. Made with care. Write to us at norave.india@gmail.com. © 2026 NORAVE",
			Social:  []FooterSocial{{"instagram", "https://www.instagram.com/norave.india"}},
			Columns: []FooterColumn{{Title: "Shop", Links: []FooterLink{link("Cowboy hats", "/collections/cowboy-hats", false)}}},
		}, nil},
		{"empty footer", Footer{}, nil},
		{"note too long", Footer{Note: strings.Repeat("a", maxFooterNote+1)}, []string{"footer.note"}},
		{"unknown network", Footer{Social: []FooterSocial{{"myspace", "https://myspace.com/x"}}}, []string{"footer.social.0"}},
		{"instagram link to another site", Footer{Social: []FooterSocial{{"instagram", "https://evil.test/instagram.com"}}}, []string{"footer.social.0"}},
		{"look alike host", Footer{Social: []FooterSocial{{"instagram", "https://notinstagram.com/x"}}}, []string{"footer.social.0"}},
		{"plain http", Footer{Social: []FooterSocial{{"amazon", "http://amazon.in/norave"}}}, []string{"footer.social.0"}},
		{"network twice", Footer{Social: []FooterSocial{{"instagram", "https://instagram.com/a"}, {"instagram", "https://instagram.com/b"}}}, []string{"footer.social.1"}},
		{"too many columns", Footer{Columns: make([]FooterColumn, maxColumns+1)}, []string{"footer.columns"}},
		{"column without heading", Footer{Columns: []FooterColumn{{Title: " "}}}, []string{"footer.columns.0.title"}},
		{"script link", Footer{Columns: []FooterColumn{{Title: "Help", Links: []FooterLink{link("Bad", "javascript:alert(1)", true)}}}}, []string{"footer.columns.0.links.0.href"}},
		{"other host by slashes", Footer{Columns: []FooterColumn{{Title: "Help", Links: []FooterLink{link("Bad", "//evil.test", false)}}}}, []string{"footer.columns.0.links.0.href"}},
		{"link without text", Footer{Columns: []FooterColumn{{Title: "Help", Links: []FooterLink{link("", "/", true)}}}}, []string{"footer.columns.0.links.0.label"}},
		{"too many links", Footer{Columns: []FooterColumn{{Title: "Help", Links: make([]FooterLink, maxColumnLinks+1)}}}, []string{"footer.columns.0.links"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, bad := checkFooter(tt.in)
			for _, f := range tt.bad {
				if bad[f] == "" {
					t.Errorf("%s was not refused: %v", f, bad)
				}
			}
			if tt.bad == nil && len(bad) > 0 {
				t.Errorf("refused: %v", bad)
			}
		})
	}
}

func TestFooterRoundTrip(t *testing.T) {
	in := Footer{
		Note:    "Made with care.",
		Social:  []FooterSocial{{"instagram", "https://www.instagram.com/norave.india"}},
		Columns: []FooterColumn{{Title: "Help", Links: []FooterLink{{"Shipping", "/shipping", false}, {"Home", "/", true}}}},
	}
	out, bad := checkFooter(in)
	if len(bad) > 0 {
		t.Fatal(bad)
	}
	// What the store reads: an off link is kept but hidden, the social link carries its label.
	links := out["columns"].([]any)[0].(map[string]any)["links"].([]any)
	if links[0].(map[string]any)["hidden"] != true || links[1].(map[string]any)["hidden"] != false {
		t.Fatalf("hidden flags: %v", links)
	}
	if out["social"].([]any)[0].(map[string]any)["label"] != "Instagram" {
		t.Fatalf("social label: %v", out["social"])
	}
	back := footerOf(map[string]any{"footer": out})
	if back.Note != in.Note || len(back.Columns[0].Links) != 2 || back.Columns[0].Links[0].On || !back.Columns[0].Links[1].On || back.Social[0].Href != in.Social[0].Href {
		t.Fatalf("round trip: %+v", back)
	}
	flat := map[string]any{}
	footerFlat(back, flat)
	if flat["footer_columns"] != "Help: Shipping /shipping (off), Home /" || flat["footer_social"] != "Instagram: https://www.instagram.com/norave.india" {
		t.Fatalf("flat: %v", flat)
	}
}
