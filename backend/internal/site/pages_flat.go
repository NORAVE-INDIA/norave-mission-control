package site

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// The pages as flat fields for the history, the diff and the "same as published" check. Page text is one key per
// page id, so no single value grows with the whole site, and each value is capped. A value over its cap ends in
// a short fingerprint of the full text, so a change past the cap still counts as a change.

// Caps of the flat values, in letters.
const (
	maxFlatHome = 6000
	maxFlatPage = 4000
)

// flatTextPrefix starts the key of each page's text. Keys are made from the document, so the diff and the list
// of changed fields add them by prefix.
const flatTextPrefix = "pages_text."

// capFlat shortens v to max letters and, when it did, ends it with a fingerprint of the whole text.
func capFlat(v string, max int) string {
	if utf8.RuneCountInString(v) <= max {
		return v
	}
	sum := sha256.Sum256([]byte(v))
	return string([]rune(v)[:max]) + fmt.Sprintf("... [%x]", sum[:6])
}

// sectionLine is one section as one readable line: its place in the list, what it says and whether it is off.
func sectionLine(s Section) string {
	parts := []string{s.Type}
	if s.Hidden {
		parts = append(parts, "(off)")
	}
	line := strings.Join(parts, " ") + ":"
	cta := ""
	if s.CTA != nil {
		cta = s.CTA.Label + " " + s.CTA.Href
	}
	fields := []string{s.Eyebrow, s.Headline, s.Heading, s.Body, cta, s.ProductSlug, s.Alt, s.Caption, s.Align}
	if s.Hat {
		fields = append(fields, "hat")
	}
	if s.Layout == layoutList { // a grid is the default, so older documents do not show a change
		fields = append(fields, "list layout")
	}
	if s.Count > 0 {
		fields = append(fields, fmt.Sprintf("shows %d", s.Count))
	}
	if s.ViewAll != "" {
		fields = append(fields, "view all "+s.ViewAll)
	}
	if s.ButtonLabel != "" {
		fields = append(fields, "button "+s.ButtonLabel)
	}
	if s.Offers {
		fields = append(fields, strings.TrimSpace("asks for offers "+s.OffersLabel))
	}
	if s.Updated != "" {
		fields = append(fields, "updated "+s.Updated)
	}
	for _, f := range fields {
		if f != "" {
			line += " | " + strings.ReplaceAll(f, "\n", " ↵ ")
		}
	}
	return line
}

func sectionLines(ss []Section) string {
	lines := make([]string, 0, len(ss))
	for _, s := range ss {
		lines = append(lines, sectionLine(s))
	}
	return strings.Join(lines, "\n")
}

// photoLine is one photograph and where it sits: the section id, the asset and the focus point.
func photoLine(s Section) string {
	f := Focus{X: 50, Y: 50}
	if s.Focus != nil {
		f = *s.Focus
	}
	return fmt.Sprintf("%s %s %d%% %d%%", s.ID, s.AssetID, f.X, f.Y)
}

// pagesFlat adds the pages to the flat fields. A site with no pages adds nothing.
func pagesFlat(doc PagesDoc, out map[string]any) {
	var media []string
	for key, ss := range map[string][]Section{"pages_home": doc.Home.Sections, "pages_women": doc.Women.Sections} {
		if len(ss) > 0 {
			out[key] = capFlat(sectionLines(ss), maxFlatHome)
		}
	}
	for _, s := range slices.Concat(doc.Home.Sections, doc.Women.Sections) {
		if hasPhoto(s) && s.AssetID != "" {
			media = append(media, photoLine(s))
		}
	}
	list := make([]string, 0, len(doc.List))
	names := map[string]any{}
	for _, p := range doc.List {
		state := ""
		if p.Hidden {
			state = " [hidden]"
		}
		list = append(list, fmt.Sprintf("%s /pages/%s%s", p.Title, p.Slug, state))
		names[p.ID] = p.Title
		text := p.Title + "\n" + p.SEO.Title + "\n" + p.SEO.Description + "\n" + storyLine(p.Story) + sectionLines(p.Sections)
		out[flatTextPrefix+p.ID] = capFlat(text, maxFlatPage)
		if p.Story != nil && p.Story.Cover.AssetID != "" {
			media = append(media, p.ID+" "+photoLine(p.Story.Cover))
		}
		for _, s := range p.Sections {
			if hasPhoto(s) && s.AssetID != "" {
				media = append(media, photoLine(s))
			}
		}
	}
	if len(list) > 0 {
		out["pages_list"] = strings.Join(list, "\n")
		out["pages_names"] = names
	}
	if len(media) > 0 {
		out["pages_media"] = strings.Join(media, "\n")
	}
}

// pageKeys lists the per page text keys either side has, in order.
func pageKeys(a, b map[string]any) []string {
	seen := map[string]bool{}
	for _, m := range []map[string]any{a, b} {
		for k := range m {
			if strings.HasPrefix(k, flatTextPrefix) {
				seen[k] = true
			}
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// pageFields are the diff lines of the per page text keys either side has, named by the page's title.
func pageFields(a, b map[string]any) []publish.Field {
	var out []publish.Field
	for _, k := range pageKeys(a, b) {
		id := strings.TrimPrefix(k, flatTextPrefix)
		title := ""
		for _, m := range []map[string]any{b, a} {
			if names, ok := m["pages_names"].(map[string]any); ok && title == "" {
				title, _ = names[id].(string)
			}
		}
		if title == "" {
			title = "(untitled)"
		}
		out = append(out, publish.Field{Key: k, Label: "Page: " + title, Kind: publish.KindText})
	}
	return out
}
