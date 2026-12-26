package site

import (
	"net/url"
	"strings"
)

// textRule is one text of the home: its name, its longest length and its plain label.
type textRule struct {
	key   string
	label string
	max   int
}

// textRules is the list of home texts. To change a limit, change its line.
var textRules = []textRule{
	{"eyebrow", "Eyebrow", 40},
	{"headline", "Headline", 120},
	{"body", "Body", 600},
}

// Limits of the button.
const (
	maxButtonLabel = 30
	maxLinkLength  = 300
)

// Starter is the document a first draft starts from when nothing was ever published: the structure the store
// reads, with no marketing words, so the store never shows text nobody wrote. S6 replaces it.
func Starter() map[string]any {
	return map[string]any{
		"brand":        map[string]any{"name": "NORAVÉ", "tagline": ""},
		"contact":      map[string]any{"email": "", "phone": "", "hours": "", "grievance": map[string]any{"name": "", "designation": "", "email": "", "phone": ""}},
		"fonts":        map[string]any{"heading": defaultHeading, "body": defaultBody},
		"theme":        map[string]any{"greys": defaultGreys},
		"emails":       map[string]any{},
		"mode":         map[string]any{"state": modeOpen, "title": "", "body": ""},
		"announcement": nil,
		"notice":       nil,
		"notify":       nil,
		"checkout":     nil,
		"app":          nil,
		"season":       nil,
		"nav":          []any{},
		"redirects":    []any{},
		"pages":        map[string]any{"home": map[string]any{"sections": []any{}}, "list": []any{}},
		"footer":       map[string]any{"columns": []any{}, "social": []any{}, "note": ""},
		"home":         map[string]any{"eyebrow": "", "headline": "", "body": "", "cta": nil},
		"seo":          map[string]any{"title": "NORAVÉ", "title_template": "%s | NORAVÉ", "description": ""},
	}
}

// validLink accepts a path on this store (one slash first) or an https address. Everything else is refused:
// javascript:, data:, //host, backslashes, spaces and any control character (a browser drops tabs and line
// breaks from an address, so "/\t/host" would lead off the store; the store refuses them too).
func validLink(href string) bool {
	if href == "" || len(href) > maxLinkLength || strings.ContainsAny(href, " \\") {
		return false
	}
	for _, r := range href {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	switch {
	case strings.HasPrefix(href, "//"):
		return false
	case strings.HasPrefix(href, "/"):
		return true
	case strings.HasPrefix(strings.ToLower(href), "https://"):
		u, err := url.Parse(href)
		return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
	}
	return false
}

// Readiness codes and levels.
const (
	levelRequired = "required"
	levelWarning  = "warning"
)

// readiness lists what the site still needs, from the flattened home. Headline and body are required, a
// photograph is advice. A home built from sections needs none of them.
func readiness(flat map[string]any) []Item {
	out := []Item{}
	if sectionsHome(flat) {
		return out // a home built from sections is checked with the pages
	}
	if str(flat["headline"]) == "" {
		out = append(out, Item{"NO_HEADLINE", "Add a headline.", "text", levelRequired})
	}
	if str(flat["body"]) == "" {
		out = append(out, Item{"NO_BODY", "Add the text under the headline.", "text", levelRequired})
	}
	if str(flat["hero_asset_id"]) == "" {
		out = append(out, Item{"NO_HERO", "No photograph, the home page will show text only.", "photograph", levelWarning})
	}
	return out
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
