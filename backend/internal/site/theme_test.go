package site

import "testing"

func TestCheckTheme(t *testing.T) {
	tests := []struct {
		name  string
		in    Theme
		greys string
		bad   bool
	}{
		{"default when empty", Theme{}, defaultGreys, false},
		{"warm", Theme{Greys: "warm"}, "warm", false},
		{"cool", Theme{Greys: "cool"}, "cool", false},
		{"unknown set", Theme{Greys: "pink"}, "pink", true},
		{"css in the key", Theme{Greys: "warm;}body{display:none"}, "warm;}body{display:none", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, bad := checkTheme(tt.in)
			if v["greys"] != tt.greys {
				t.Errorf("greys = %v, want %s", v["greys"], tt.greys)
			}
			if _, got := bad["theme.greys"]; got != tt.bad {
				t.Errorf("refused = %v, want %v (%v)", got, tt.bad, bad)
			}
		})
	}
}

func TestThemeOf(t *testing.T) {
	if got := themeOf(map[string]any{}); got.Greys != defaultGreys {
		t.Errorf("no theme = %s, want the default", got.Greys)
	}
	if got := themeOf(map[string]any{"theme": map[string]any{"greys": "gone"}}); got.Greys != defaultGreys {
		t.Errorf("a set no longer in the list = %s, want the default", got.Greys)
	}
	got := themeOf(map[string]any{"theme": map[string]any{"greys": "warm"}})
	if got.Greys != "warm" {
		t.Errorf("greys = %s, want warm", got.Greys)
	}
	out := map[string]any{}
	themeFlat(got, out)
	if out["theme_greys"] != "Warm" {
		t.Errorf("flat = %v", out)
	}
}

func TestRestoreKeepsTheme(t *testing.T) {
	base := map[string]any{"theme": map[string]any{"greys": "cool"}}
	old := map[string]any{"theme": map[string]any{"greys": "warm"}}
	if got := themeOf(restoredPayload(base, nil, old)); got.Greys != "warm" {
		t.Errorf("restore greys = %s, want the old version's warm", got.Greys)
	}
	if got := themeOf(restoredPayload(base, nil, map[string]any{})); got.Greys != "cool" {
		t.Errorf("a version from before greys keeps today's, got %s", got.Greys)
	}
	// A version from before the highlight keeps today's ink; one that had a highlight brings its own back.
	inked := map[string]any{"theme": map[string]any{"greys": "cool", "accent": "ink"}}
	if got := themeOf(restoredPayload(inked, nil, old)); got.Greys != "warm" || got.Accent != accentInk {
		t.Errorf("restore before the highlight = %+v, want warm and ink", got)
	}
	if got := themeOf(restoredPayload(inked, nil, map[string]any{"theme": map[string]any{"greys": "warm", "accent": "red"}})); got.Accent != accentRed {
		t.Errorf("restore of a red version = %+v", got)
	}
	if old["theme"].(map[string]any)["accent"] != nil {
		t.Error("the old version's payload was changed")
	}
}

func TestCheckPartsTheme(t *testing.T) {
	parts, bad := checkParts(DraftInput{Theme: &Theme{Greys: "warm"}})
	if len(bad) != 0 {
		t.Fatalf("refused: %v", bad)
	}
	if got, _ := parts["theme"].(map[string]any); got["greys"] != "warm" {
		t.Errorf("theme part = %v", parts["theme"])
	}
	if (DraftInput{Theme: &Theme{}}).empty() {
		t.Error("a save with only the theme is not empty")
	}
}

func TestThemeAccent(t *testing.T) {
	for _, tt := range []struct {
		in, want string
		bad      bool
	}{{"ink", accentInk, false}, {"red", accentRed, false}, {"gold", "gold", true}} {
		v, bad := checkTheme(Theme{Accent: tt.in})
		if v["accent"] != tt.want {
			t.Errorf("accent %q = %v, want %s", tt.in, v["accent"], tt.want)
		}
		if _, got := bad["theme.accent"]; got != tt.bad {
			t.Errorf("accent %q refused = %v, want %v", tt.in, got, tt.bad)
		}
	}
	// A site from before the accent, or a colour no longer offered, reads as red, as the store does.
	for _, p := range []map[string]any{{}, {"theme": map[string]any{"accent": "gold"}}} {
		if got := themeOf(p); got.Accent != accentRed {
			t.Errorf("themeOf(%v) accent = %s", p, got.Accent)
		}
	}
	out := map[string]any{}
	themeFlat(themeOf(map[string]any{"theme": map[string]any{"accent": "ink"}}), out)
	if out["theme_accent"] != "Ink" {
		t.Errorf("flat = %v", out)
	}
}

// A theme saved without its highlight (an older open page, or a tool) keeps the draft's, never a quiet red.
func TestKeepAccent(t *testing.T) {
	v, _ := checkTheme(Theme{Greys: "warm"})
	parts := map[string]any{"theme": v}
	keepAccent(map[string]any{"theme": map[string]any{"accent": "ink"}}, parts)
	if got := parts["theme"].(map[string]any)["accent"]; got != accentInk {
		t.Errorf("accent = %v, want the draft's ink", got)
	}
	v, _ = checkTheme(Theme{Greys: "warm"})
	parts = map[string]any{"theme": v}
	keepAccent(map[string]any{}, parts)
	if got := parts["theme"].(map[string]any)["accent"]; got != accentRed {
		t.Errorf("first accent = %v, want red", got)
	}
	v, _ = checkTheme(Theme{Accent: "red"})
	parts = map[string]any{"theme": v}
	keepAccent(map[string]any{"theme": map[string]any{"accent": "ink"}}, parts)
	if got := parts["theme"].(map[string]any)["accent"]; got != accentRed {
		t.Errorf("a chosen red = %v", got)
	}
}
