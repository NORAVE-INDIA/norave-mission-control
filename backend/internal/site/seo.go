package site

import (
	"net/http"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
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
	// AITrainingOff closes the store to crawlers that collect pages to train AI models (GPTBot, ClaudeBot and the
	// like). Off by default: being in the models helps a new brand be known. Search and answer crawlers are never
	// affected. Owners and admins change it (ai.manage).
	// Nil in a save means "not sent": the draft keeps what it has.
	AITrainingOff *bool `json:"ai_training_off"`
	// FeedOff takes down the product feed Google Merchant Center fetches. Owners and admins (ai.manage), like the
	// training switch; nil in a save keeps what the draft has.
	FeedOff *bool `json:"feed_off"`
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
	out := map[string]any{"title": title, "title_template": tmpl, "description": desc}
	if in.AITrainingOff != nil {
		out["ai_training_off"] = *in.AITrainingOff
	}
	if in.FeedOff != nil {
		out["feed_off"] = *in.FeedOff
	}
	return out, bad
}

// seoOf reads the SEO defaults of a payload.
func seoOf(payload map[string]any) SEO {
	s, _ := payload["seo"].(map[string]any)
	off, _ := s["ai_training_off"].(bool)
	feedOff, _ := s["feed_off"].(bool)
	return SEO{Title: str(s["title"]), TitleTemplate: str(s["title_template"]), Description: str(s["description"]), AITrainingOff: &off, FeedOff: &feedOff}
}

// seoFlat adds the SEO defaults as readable fields for the history and the diff.
func seoFlat(s SEO, out map[string]any) {
	out["seo_title"], out["seo_template"], out["seo_description"] = s.Title, s.TitleTemplate, s.Description
	out["seo_ai_training"] = "Allowed"
	if s.AITrainingOff != nil && *s.AITrainingOff {
		out["seo_ai_training"] = "Closed"
	}
	out["seo_feed"] = "On"
	if s.FeedOff != nil && *s.FeedOff {
		out["seo_feed"] = "Off"
	}
}

// guardedSwitches are the SEO switches only owners and admins change (ai.manage).
var guardedSwitches = []string{"ai_training_off", "feed_off"}

// guardedSwitchesAllowed keeps each guarded switch as it is when a save leaves it out, and refuses a save that flips one by
// someone without ai.manage. An editor saving the other SEO fields sends them unchanged, which is fine.
func guardedSwitchesAllowed(actor Actor, base, parts map[string]any) error {
	next, ok := parts["seo"].(map[string]any)
	if !ok {
		return nil
	}
	was, _ := base["seo"].(map[string]any)
	for _, key := range guardedSwitches {
		before, _ := was[key].(bool)
		if _, sent := next[key]; !sent {
			next[key] = before
			continue
		}
		after, _ := next[key].(bool)
		if before != after && !auth.Can(actor.Role, auth.PermAIManage) {
			return &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Owners and admins change the AI and Google feed settings.",
				Fields: map[string]string{"seo." + key: "Owners and admins change the AI and Google feed settings."}}
		}
	}
	return nil
}
