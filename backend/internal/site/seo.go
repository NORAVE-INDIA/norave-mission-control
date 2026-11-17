package site

import (
	"strings"
)

// SEO defaults (S6f): the store's name in search results and browser tabs, the pattern every page title follows,
// and the description search engines and link previews show for pages without their own. Plain text, never
// Markdown. The store reads them in its root layout (store frontend app/layout.tsx generateMetadata).

// Limits of the SEO defaults, near what search results show before cutting a line short.
const (
	maxSEOTitle       = 60
	maxSEOTemplate    = 70
	maxSEODescription = 160
)

// pagePlaceholder is where a page's own title goes in the title pattern.
const pagePlaceholder = "%s"

// SEO is the store's search and link preview defaults.
type SEO struct {
	Title         string `json:"title"`
	TitleTemplate string `json:"title_template"`
	Description   string `json:"description"`
}

// checkSEO validates the defaults a person typed and returns them as the payload stores them.
func checkSEO(in SEO) (map[string]any, map[string]string) {
	bad := map[string]string{}
	title := cleanLine(in.Title, maxSEOTitle, "seo.title", "title", bad)
	if title == "" && bad["seo.title"] == "" {
		bad["seo.title"] = "Give the store a title for search results."
	}
	tmpl := cleanLine(in.TitleTemplate, maxSEOTemplate, "seo.title_template", "pattern", bad)
	if bad["seo.title_template"] == "" && strings.Count(tmpl, pagePlaceholder) != 1 {
		bad["seo.title_template"] = "Put %s once where the page's own title goes, like %s | NORAVE."
	}
	if bad["seo.title_template"] == "" && strings.Count(tmpl, "%") != 1 {
		bad["seo.title_template"] = "Use the % sign only in %s."
	}
	desc := cleanLine(in.Description, maxSEODescription, "seo.description", "description", bad)
	return map[string]any{"title": title, "title_template": tmpl, "description": desc}, bad
}

// seoOf reads the SEO defaults of a payload.
func seoOf(payload map[string]any) SEO {
	s, _ := payload["seo"].(map[string]any)
	return SEO{Title: str(s["title"]), TitleTemplate: str(s["title_template"]), Description: str(s["description"])}
}

// seoFlat adds the SEO defaults as readable fields for the history and the diff.
func seoFlat(s SEO, out map[string]any) {
	out["seo_title"], out["seo_template"], out["seo_description"] = s.Title, s.TitleTemplate, s.Description
}
