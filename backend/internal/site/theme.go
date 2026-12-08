package site

// Theme (S6f): the store's greys, picked from a fixed set inside the black and white system. Background, text,
// ink and the badge never change. The payload keeps only the key; the store maps it to its tokens (store frontend
// src/lib/greys.ts) and Mission Control shows the same set (frontend src/features/site/lib/greys.ts). To add a set,
// add its line here and in both lists.

// greySet is one set of greys: the key the payload stores and the name people read.
type greySet struct{ key, name string }

var greySets = []greySet{
	{"neutral", "Neutral"}, // today's greys
	{"warm", "Warm"},
	{"cool", "Cool"},
}

// The greys the store uses until the owner picks others.
const defaultGreys = "neutral"

// The new store's highlight (Phase 19b): red (the owner's choice, 8 Dec 2026) or the ink. Today's store ignores it;
// the store reads anything but ink as red.
const (
	accentRed = "red"
	accentInk = "ink"
)

var accentNames = map[string]string{accentRed: "Red", accentInk: "Ink"}

// Theme is the store's greys, by key, and the new store's highlight.
type Theme struct {
	Greys  string `json:"greys"`
	Accent string `json:"accent"`
}

func greysName(key string) string {
	for _, g := range greySets {
		if g.key == key {
			return g.name
		}
	}
	return ""
}

// checkTheme validates the greys a person picked. An empty pick means the default.
func checkTheme(in Theme) (map[string]any, map[string]string) {
	bad := map[string]string{}
	greys := in.Greys
	if greys == "" {
		greys = defaultGreys
	}
	if greysName(greys) == "" {
		bad["theme.greys"] = "Pick one of the grey sets in the list."
	}
	out := map[string]any{"greys": greys}
	// Left out (an older open page or tool), it keeps what the draft has (keepAccent); never quietly red.
	if in.Accent != "" {
		out["accent"] = in.Accent
		if accentNames[in.Accent] == "" {
			bad["theme.accent"] = "Pick red or ink."
		}
	}
	return out, bad
}

// themeOf reads the theme of a payload. A payload without one, or with a set no longer in the list, shows the
// default, as the store does.
func themeOf(payload map[string]any) Theme {
	t, _ := payload["theme"].(map[string]any)
	out := Theme{Greys: str(t["greys"]), Accent: str(t["accent"])}
	if greysName(out.Greys) == "" {
		out.Greys = defaultGreys
	}
	if accentNames[out.Accent] == "" {
		out.Accent = accentRed
	}
	return out
}

// themeFlat adds the greys by name for the history and the diff.
func themeFlat(t Theme, out map[string]any) {
	out["theme_greys"] = greysName(t.Greys)
	out["theme_accent"] = accentNames[t.Accent]
}

// keepAccent gives a theme saved without its highlight the one the draft already has.
func keepAccent(base, parts map[string]any) {
	if t, ok := parts["theme"].(map[string]any); ok && t["accent"] == nil {
		t["accent"] = themeOf(base).Accent
	}
}
