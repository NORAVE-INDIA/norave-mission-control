package site

import "testing"

func TestCheckFonts(t *testing.T) {
	tests := []struct {
		name       string
		in         Fonts
		heading    string
		body       string
		badHeading bool
		badBody    bool
	}{
		{"defaults when empty", Fonts{}, defaultHeading, defaultBody, false, false},
		{"a font from the set", Fonts{Heading: "playfair", Body: "inter"}, "playfair", "inter", false, false},
		{"unknown heading", Fonts{Heading: "comic-sans", Body: "inter"}, "comic-sans", "inter", true, false},
		{"heading font as body", Fonts{Heading: "gelasio", Body: "gelasio"}, "gelasio", "gelasio", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, bad := checkFonts(tt.in)
			if out["heading"] != tt.heading || out["body"] != tt.body {
				t.Errorf("out = %v, want %s and %s", out, tt.heading, tt.body)
			}
			if (bad["fonts.heading"] != "") != tt.badHeading || (bad["fonts.body"] != "") != tt.badBody {
				t.Errorf("bad = %v", bad)
			}
		})
	}
}

func TestFontsOf(t *testing.T) {
	if got := fontsOf(map[string]any{}); got != (Fonts{defaultHeading, defaultBody}) {
		t.Errorf("no fonts = %v, want the defaults", got)
	}
	got := fontsOf(map[string]any{"fonts": map[string]any{"heading": "cormorant", "body": "gone"}})
	if got != (Fonts{"cormorant", defaultBody}) {
		t.Errorf("got %v, want cormorant and the default body", got)
	}
	out := map[string]any{}
	fontsFlat(got, out)
	if out["font_heading"] != "Cormorant Garamond" || out["font_body"] != "Inter" {
		t.Errorf("flat = %v", out)
	}
}

func TestRestoreKeepsFonts(t *testing.T) {
	base := map[string]any{"fonts": map[string]any{"heading": "playfair", "body": "inter"}}
	old := map[string]any{"fonts": map[string]any{"heading": "gelasio", "body": "inter"}}
	if got := fontsOf(restoredPayload(base, nil, old)); got.Heading != "gelasio" {
		t.Errorf("restore heading = %s, want the old version's gelasio", got.Heading)
	}
	if got := fontsOf(restoredPayload(base, nil, map[string]any{})); got.Heading != "playfair" {
		t.Errorf("a version from before fonts keeps today's, got %s", got.Heading)
	}
}
