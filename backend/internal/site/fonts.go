package site

// Fonts (S6f): the heading font and the body font of the store, picked from a fixed set bundled with both apps.
// The payload keeps only the key; the store maps it to its bundled font (store frontend src/lib/fonts.ts) and
// Mission Control shows the same set (frontend src/features/site/lib/fonts.ts). Every font in the set has the
// rupee sign. The wordmark is the logo and keeps Gelasio whatever is picked. To add a font, add its line here and in both font lists.

// font is one font of the set: the key the payload stores and the name people read.
type font struct{ key, name string }

var headingFonts = []font{
	{"house", "House style"}, // today's look: Cormorant Garamond for big headlines, Gelasio for headings
	{"gelasio", "Gelasio"},
	{"cormorant", "Cormorant Garamond"},
	{"playfair", "Playfair Display"},
	{"eb-garamond", "EB Garamond"},
}

var bodyFonts = []font{
	{"inter", "Inter"},
	{"dm-sans", "DM Sans"},
	{"manrope", "Manrope"},
	{"source-sans", "Source Sans 3"},
}

// The fonts the store uses until the owner picks others.
const (
	defaultHeading = "house"
	defaultBody    = "inter"
)

// Fonts is the store's heading font and body font, by key.
type Fonts struct {
	Heading string `json:"heading"`
	Body    string `json:"body"`
}

func fontName(set []font, key string) string {
	for _, f := range set {
		if f.key == key {
			return f.name
		}
	}
	return ""
}

// checkFonts validates the fonts a person picked. An empty pick means the default.
func checkFonts(in Fonts) (map[string]any, map[string]string) {
	bad := map[string]string{}
	out := Fonts{Heading: in.Heading, Body: in.Body}
	if out.Heading == "" {
		out.Heading = defaultHeading
	}
	if out.Body == "" {
		out.Body = defaultBody
	}
	if fontName(headingFonts, out.Heading) == "" {
		bad["fonts.heading"] = "Pick one of the heading fonts in the list."
	}
	if fontName(bodyFonts, out.Body) == "" {
		bad["fonts.body"] = "Pick one of the body fonts in the list."
	}
	return map[string]any{"heading": out.Heading, "body": out.Body}, bad
}

// fontsOf reads the fonts of a payload. A payload without fonts, or with a font no longer in the set, shows the
// default, as the store does.
func fontsOf(payload map[string]any) Fonts {
	f, _ := payload["fonts"].(map[string]any)
	out := Fonts{Heading: str(f["heading"]), Body: str(f["body"])}
	if fontName(headingFonts, out.Heading) == "" {
		out.Heading = defaultHeading
	}
	if fontName(bodyFonts, out.Body) == "" {
		out.Body = defaultBody
	}
	return out
}

// fontsFlat adds the fonts by name for the history and the diff.
func fontsFlat(f Fonts, out map[string]any) {
	out["font_heading"], out["font_body"] = fontName(headingFonts, f.Heading), fontName(bodyFonts, f.Body)
}
