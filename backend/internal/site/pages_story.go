package site

import (
	"fmt"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// A Journal story (R5) is a page that also shows on the store's /journal, with a cover, a date and a short excerpt.
// It stays at its own address, /pages/<slug>.

// Story is the Journal part of a page. It is kept while switched off, so switching it back on brings its words back.
// Cover is a photo section, so the library, publishing and a restore treat it like any photograph of a page.
type Story struct {
	On bool `json:"on"`
	// Date is the story's day (YYYY-MM-DD). Left empty, publishing it for the first time sets that day.
	Date    string  `json:"date,omitempty"`
	Excerpt string  `json:"excerpt,omitempty"`
	Cover   Section `json:"cover"`
	// Side is whose Journal it is in: men, women, or empty for both.
	Side string `json:"side,omitempty"`
}

// coverID is the section id every cover carries; it only needs to be unique inside its page.
const coverID = "cover"

// ist is the store's clock: a story's day is the day it is there.
var ist = time.FixedZone("IST", 5*3600+30*60)

// shownStory says whether a page is a story on the store's Journal.
func shownStory(p Page) bool { return p.Story != nil && p.Story.On && !p.Hidden && p.Slug != "" }

// hasStories says whether the Journal of one side (men or women) has a story on the store.
func hasStories(doc PagesDoc, side string) bool {
	for _, p := range doc.List {
		if shownStory(p) && (p.Story.Side == "" || p.Story.Side == side) {
			return true
		}
	}
	return false
}

// journalLive reports whether the store's /journal has a story: his and the ones for either, and hers too until her side
// is open to everyone and has a Journal of its own.
func journalLive(payload map[string]any, doc PagesDoc) bool {
	return hasStories(doc, catalog.SideMen) || womenOf(payload).State != womenEveryone && hasStories(doc, catalog.SideWomen)
}

// checkStory validates a page's Journal part. One that is off and holds nothing is left out, so a page that never
// was a story is stored as it always was.
func checkStory(in *Story, path string, bad map[string]string) *Story {
	if in == nil {
		return nil
	}
	out := &Story{
		On: in.On, Date: strings.TrimSpace(in.Date),
		Excerpt: cleanLine(in.Excerpt, maxExcerpt, path+".excerpt", "excerpt", bad),
		Cover:   checkPhotoSection(Section{AssetID: in.Cover.AssetID, Alt: in.Cover.Alt, Focus: in.Cover.Focus}, path+".cover", bad),
	}
	out.Cover.ID, out.Cover.Type = coverID, typePhoto
	switch in.Side {
	case catalog.SideMen, catalog.SideWomen:
		out.Side = in.Side
	case "", catalog.SideBoth:
	default:
		bad[path+".side"] = "Choose Men, Women or Both."
	}
	if out.Date != "" {
		if _, err := time.Parse(time.DateOnly, out.Date); err != nil {
			bad[path+".date"] = "Choose the day from the calendar."
		} else if out.Date > time.Now().In(ist).Format(time.DateOnly) {
			bad[path+".date"] = "Choose today or an earlier day."
		}
	}
	if !out.On && out.Date == "" && out.Excerpt == "" && out.Cover.AssetID == "" && out.Cover.Alt == "" {
		return nil
	}
	return out
}

// dateStories gives today's date to every story going on the store without one.
func dateStories(doc *PagesDoc, now time.Time) {
	for i := range doc.List {
		if p := doc.List[i]; shownStory(p) && p.Story.Date == "" {
			p.Story.Date = now.In(ist).Format(time.DateOnly)
		}
	}
}

// storyLine is a page's Journal part as one readable line for the history; empty for a page without one.
func storyLine(s *Story) string {
	if s == nil {
		return ""
	}
	line := "journal story"
	if !s.On {
		line += " (off)"
	}
	if s.Side != "" {
		line += " for " + s.Side
	}
	for _, f := range []string{s.Date, s.Excerpt, s.Cover.Alt} {
		if f != "" {
			line += " | " + f
		}
	}
	return line + "\n"
}

// storyItems lists what a story still needs before it can go on the store.
func storyItems(p Page, where string) []Item {
	if !shownStory(p) {
		return nil
	}
	switch {
	case p.Story.Cover.AssetID == "":
		return []Item{{"STORY_COVER_MISSING", fmt.Sprintf("%s: choose a cover photograph for the Journal.", capitalFirst(where)), "pages", levelRequired}}
	case p.Story.Cover.Alt == "":
		return []Item{{"STORY_COVER_ALT_MISSING", fmt.Sprintf("%s: describe the Journal cover for people who cannot see it.", capitalFirst(where)), "pages", levelRequired}}
	}
	return nil
}
