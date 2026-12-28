package site

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// sectionChecker validates the fields of one section type. It returns the section holding only the fields its
// type uses, and writes its refusals under path (for example pages.home.sections.2).
type sectionChecker func(in Section, path string, bad map[string]string) Section

// sectionCheckers is the list of section types. To add a type: a checker here, its label in sectionLabels and its
// requirements in sectionItems (pages_ready.go).
var sectionCheckers = map[string]sectionChecker{
	typeHero:     checkHeroSection,
	typeBand:     func(in Section, _ string, _ map[string]string) Section { return Section{} },
	typeFeatured: checkFeaturedSection,
	typeProducts: checkProductsSection,
	typeTrending: func(in Section, _ string, _ map[string]string) Section { return Section{} },
	typePhoto:    checkPhotoSection,
	typeText:     checkTextSection,
	typeLookbook: checkLookbookSection,
	typeDocument: checkDocumentSection,
	typePerson:   checkPersonSection,
	typeTiles:    checkTilesSection,
	typeSignup:   checkSignupSection,
	typeDoor:     checkDoorSection,
	typeJournal:  checkTilesSection, // a heading and the words of the link under it
}

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9_]{4,24}$`)
	slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// markdownValue cleans one text and checks it as Markdown of the given kind, with its refusal under field.
func markdownValue(raw string, kind mdKind, label string, max int, field string, bad map[string]string) string {
	v, ok := catalog.CleanText(raw, kind != mdLine)
	if !ok {
		bad[field] = "Remove the special characters."
		return v
	}
	if msg := markdownField(v, kind, label, max); msg != "" {
		bad[field] = msg
	}
	return v
}

// checkSectionCTA validates a button: both its text and its link, or neither.
func checkSectionCTA(in *CTA, field string, bad map[string]string) *CTA {
	if in == nil {
		return nil
	}
	label := cleanLine(in.Label, maxButtonLabel, field+".label", "button text", bad)
	href := strings.TrimSpace(in.Href)
	switch {
	case label == "" && href == "":
		return nil
	case label == "" || href == "":
		bad[field] = "Fill in both the button text and the link, or leave both empty."
	case !validLink(href):
		bad[field+".href"] = "Use a page on this store like /products or an https address."
	}
	return &CTA{Label: label, Href: href}
}

func checkHeroSection(in Section, p string, bad map[string]string) Section {
	return Section{
		Eyebrow:  markdownValue(in.Eyebrow, mdLine, "eyebrow", maxEyebrow, p+".eyebrow", bad),
		Headline: markdownValue(in.Headline, mdLine, "headline", maxHeadline, p+".headline", bad),
		Body:     markdownValue(in.Body, mdText, "text", maxHeroBody, p+".body", bad),
		CTA:      checkSectionCTA(in.CTA, p+".cta", bad),
		Hat:      in.Hat,
	}
}

func checkFeaturedSection(in Section, p string, bad map[string]string) Section {
	slug := strings.TrimSpace(in.ProductSlug)
	if slug != "" && (len(slug) > maxProductSlug || !slugPattern.MatchString(slug)) {
		bad[p+".product_slug"] = "Choose a product from the list."
	}
	return Section{ProductSlug: slug, ButtonLabel: cleanLine(in.ButtonLabel, maxButtonLabel, p+".button_label", "button words", bad)}
}

// Layouts of a products section. A section saved before the choice existed is a grid.
const (
	layoutGrid = "grid"
	layoutList = "list"
)

func checkProductsSection(in Section, p string, bad map[string]string) Section {
	layout := in.Layout
	switch layout {
	case "":
		layout = layoutGrid
	case layoutGrid, layoutList:
	default:
		bad[p+".layout"] = "Choose grid or list."
		layout = layoutGrid
	}
	count := in.Count
	if count < 0 || count > maxShowCount {
		bad[p+".count"] = fmt.Sprintf("Show from 1 to %d pieces.", maxShowCount)
		count = 0
	}
	return Section{
		Heading: markdownValue(in.Heading, mdLine, "heading", maxSectionHead, p+".heading", bad),
		Layout:  layout,
		Count:   count,
		ViewAll: cleanLine(in.ViewAll, maxButtonLabel, p+".view_all", "link text", bad),
	}
}

// checkLookbookSection keeps the heading of the runway of looks. The looks themselves are set under Lookbook.
func checkLookbookSection(in Section, p string, bad map[string]string) Section {
	return Section{Heading: markdownValue(in.Heading, mdLine, "heading", maxLookbookHead, p+".heading", bad)}
}

// checkTilesSection keeps the heading above the category tiles and the words of the link to the shop page under
// them. The tiles come from the categories on the store.
func checkTilesSection(in Section, p string, bad map[string]string) Section {
	return Section{
		Heading: markdownValue(in.Heading, mdLine, "heading", maxSectionHead, p+".heading", bad),
		ViewAll: cleanLine(in.ViewAll, maxButtonLabel, p+".view_all", "link text", bad),
	}
}

// checkSignupSection keeps the words of the Notify me form for every new batch. Left empty, the store uses its own
// words about every new batch, so the line on how the details are used is always there.
func checkSignupSection(in Section, p string, bad map[string]string) Section {
	out := Section{
		Heading:     markdownValue(in.Heading, mdLine, "heading", maxSectionHead, p+".heading", bad),
		Body:        markdownValue(in.Body, mdText, "text", maxSignupWords, p+".body", bad),
		ButtonLabel: cleanLine(in.ButtonLabel, maxButtonLabel, p+".button_label", "button words", bad),
		Offers:      in.Offers,
	}
	// The box's words matter only while the box is on; switched off, they are not kept.
	if in.Offers {
		out.OffersLabel = cleanLine(in.OffersLabel, maxOffersBox, p+".offers_label", "words beside the box", bad)
	}
	return out
}

func checkPhotoSection(in Section, p string, bad map[string]string) Section {
	out := Section{Alt: cleanLine(in.Alt, maxAlt, p+".alt", "description", bad), Caption: markdownValue(in.Caption, mdLine, "caption", maxCaption, p+".caption", bad)}
	if id := strings.TrimSpace(in.AssetID); id != "" {
		if auth.IsUUID(id) {
			out.AssetID = strings.ToLower(id)
		} else {
			bad[p+".asset_id"] = "Choose a photograph from the library."
		}
	}
	f := Focus{X: 50, Y: 50}
	if in.Focus != nil {
		f = *in.Focus
	}
	if f.X < 0 || f.X > 100 || f.Y < 0 || f.Y > 100 {
		bad[p+".focus"] = "The focus point is a number from 0 to 100 for across and down."
		f = Focus{X: 50, Y: 50}
	}
	out.Focus = &f
	return out
}

func checkTextSection(in Section, p string, bad map[string]string) Section {
	out := Section{
		Eyebrow: markdownValue(in.Eyebrow, mdLine, "eyebrow", maxEyebrow, p+".eyebrow", bad),
		Heading: markdownValue(in.Heading, mdLine, "heading", maxSectionHead, p+".heading", bad),
		Body:    markdownValue(in.Body, mdText, "text", maxTextBody, p+".body", bad),
		CTA:     checkSectionCTA(in.CTA, p+".cta", bad),
		Align:   in.Align,
	}
	switch out.Align {
	case "":
		out.Align = "left"
	case "left", "center":
	default:
		bad[p+".align"] = "Choose left or center."
		out.Align = "left"
	}
	return out
}

// checkDocumentSection validates a long reading page (Privacy, Terms): a title, the day it was last changed and
// the body with ## and ### headings.
func checkDocumentSection(in Section, p string, bad map[string]string) Section {
	out := Section{
		Heading: markdownValue(in.Heading, mdLine, "title", maxSectionHead, p+".heading", bad),
		Body:    markdownValue(in.Body, mdDoc, "text", maxDocBody, p+".body", bad),
		Updated: strings.TrimSpace(in.Updated),
	}
	if out.Updated != "" {
		if _, err := time.Parse("2006-01-02", out.Updated); err != nil {
			bad[p+".updated"] = "Use a day like 2026-11-16."
		}
	}
	return out
}

// checkPersonSection is one person on a page such as About: the name (heading), the role (eyebrow), a few words
// (body) and a portrait from the library, checked exactly like a photo section's photograph. A person has no caption.
func checkPersonSection(in Section, p string, bad map[string]string) Section {
	in.Caption = "" // a person has no caption, so a stale one is never refused
	out := checkPhotoSection(in, p, bad)
	out.Heading = markdownValue(in.Heading, mdLine, "name", maxNameOnPage, p+".heading", bad)
	out.Eyebrow = markdownValue(in.Eyebrow, mdLine, "role", maxPersonRole, p+".eyebrow", bad)
	out.Body = markdownValue(in.Body, mdText, "words", maxPersonWords, p+".body", bad)
	return out
}

// checkDoorSection is the way to the women's side: a small line, a heading, the button's words and a photograph. It
// always leads to /women, so it has no link of its own.
func checkDoorSection(in Section, p string, bad map[string]string) Section {
	in.Caption = ""
	out := checkPhotoSection(in, p, bad)
	out.Eyebrow = markdownValue(in.Eyebrow, mdLine, "eyebrow", maxEyebrow, p+".eyebrow", bad)
	out.Heading = markdownValue(in.Heading, mdLine, "heading", maxSectionHead, p+".heading", bad)
	out.ButtonLabel = cleanLine(in.ButtonLabel, maxButtonLabel, p+".button_label", "button words", bad)
	return out
}

// checkSection validates one section and returns it clean.
func checkSection(in Section, path string, bad map[string]string) Section {
	id := strings.TrimSpace(in.ID)
	if !idPattern.MatchString(id) {
		bad[path+".id"] = "This section has no valid id. Reload and try again."
	}
	check, known := sectionCheckers[in.Type]
	if !known {
		bad[path+".type"] = "That section type is not available."
		return Section{ID: id, Type: in.Type, Hidden: in.Hidden}
	}
	out := check(in, path, bad)
	out.ID, out.Type, out.Hidden = id, in.Type, in.Hidden
	return out
}

// checkSections validates the sections of one page (or the home page): the count, unique ids, and at most one
// hero, one trending and one lookbook section, so one heavy scene is active at a time.
func checkSections(in []Section, path string, bad map[string]string) []Section {
	if len(in) > maxSections {
		bad[path] = fmt.Sprintf("Keep to %d sections.", maxSections)
	}
	out := make([]Section, 0, len(in))
	ids := map[string]bool{}
	once := map[string]bool{}
	for i, s := range in {
		sp := fmt.Sprintf("%s.%d", path, i)
		clean := checkSection(s, sp, bad)
		if clean.ID != "" && ids[clean.ID] {
			bad[sp+".id"] = "Two sections have the same id. Reload and try again."
		}
		ids[clean.ID] = true
		if clean.Type == typeHero || clean.Type == typeTrending || clean.Type == typeLookbook || clean.Type == typeTiles || clean.Type == typeSignup || clean.Type == typeDoor || clean.Type == typeJournal {
			if once[clean.Type] {
				bad[sp+".type"] = fmt.Sprintf("A page can have only one %s section.", clean.Type)
			}
			once[clean.Type] = true
		}
		out = append(out, clean)
	}
	return out
}
