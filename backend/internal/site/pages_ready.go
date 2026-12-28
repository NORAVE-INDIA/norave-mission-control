package site

import (
	"context"
	"fmt"
	"unicode"
	"unicode/utf8"
)

// sectionLabels are the plain names of the section types.
var sectionLabels = map[string]string{
	typeHero: "Hero", typeBand: "Band", typeFeatured: "Featured product", typeProducts: "Products",
	typeTrending: "Trending", typePhoto: "Photo", typeText: "Text", typeLookbook: "Lookbook", typeDocument: "Document",
	typePerson: "Person", typeTiles: "Category tiles", typeSignup: "Signup",
	typeDoor: "Door to Women", typeJournal: "Journal",
}

// sectionsHome says whether the home page is built from sections. The flat form carries pages_home only then.
func sectionsHome(flat map[string]any) bool { return str(flat["pages_home"]) != "" }

func visible(ss []Section) []Section {
	out := []Section{}
	for _, s := range ss {
		if !s.Hidden {
			out = append(out, s)
		}
	}
	return out
}

// sectionItems lists what the shown sections of one place still need. where reads "the home page" or
// `the page "Our story"`; a section is named by its place in the list.
func sectionItems(ctx context.Context, p pages, ss []Section, where string) ([]Item, error) {
	out := []Item{}
	add := func(code, msg string, i int, s Section) {
		out = append(out, Item{code, fmt.Sprintf("%s, section %d (%s): %s", capitalFirst(where), i+1, sectionLabels[s.Type], msg), "pages", levelRequired})
	}
	missing := func(i int, s Section, what string) { add("SECTION_FIELD_MISSING", "add "+what+".", i, s) }
	for i, s := range ss {
		if s.Hidden {
			continue
		}
		switch s.Type {
		case typeHero:
			if s.Headline == "" {
				missing(i, s, "a headline")
			}
		case typeText:
			if s.Body == "" {
				missing(i, s, "the text")
			}
		case typeDocument:
			if s.Heading == "" {
				missing(i, s, "a title")
			}
			if s.Body == "" {
				missing(i, s, "the text")
			}
		case typePerson:
			if s.Heading == "" {
				missing(i, s, "a name")
			}
			// The portrait is optional (the store shows the initials until there is one); a chosen one needs words.
			if s.AssetID != "" && s.Alt == "" {
				add("SECTION_ALT_MISSING", "describe the photograph for people who cannot see it.", i, s)
			}
		case typeFeatured:
			if s.ProductSlug == "" {
				missing(i, s, "a product")
			} else if live, err := p.live(ctx, "/products/"+s.ProductSlug); err != nil {
				return nil, err
			} else if !live {
				add("FEATURED_PRODUCT_GONE", "the product is not on the store. Choose another or switch the section off.", i, s)
			}
		case typeTiles:
			// Not a blocker: the tiles fill in by themselves once a category is on the store.
			if live, err := p.live(ctx, "/collections"); err != nil {
				return nil, err
			} else if !live {
				out = append(out, Item{"TILES_EMPTY", fmt.Sprintf("%s, section %d (%s): shows nothing until a category with a cover is on the store. Publish one under Collections.",
					capitalFirst(where), i+1, sectionLabels[s.Type]), "pages", levelWarning})
			}
		case typeDoor:
			if s.Heading == "" {
				missing(i, s, "a heading")
			}
			if s.AssetID != "" && s.Alt == "" {
				add("SECTION_ALT_MISSING", "describe the photograph for people who cannot see it.", i, s)
			}
			if !p.women {
				out = append(out, Item{"DOOR_WAITS", fmt.Sprintf("%s, section %d (%s): stays out of sight until the women's side is open to everyone.",
					capitalFirst(where), i+1, sectionLabels[s.Type]), "pages", levelWarning})
			}
		case typePhoto:
			switch {
			case s.AssetID == "":
				add("SECTION_IMAGE_MISSING", "choose a photograph.", i, s)
			case s.Alt == "":
				add("SECTION_ALT_MISSING", "describe the photograph for people who cannot see it.", i, s)
			}
		}
		if s.CTA != nil {
			live, err := p.live(ctx, s.CTA.Href)
			if err != nil {
				return nil, err
			}
			if !live {
				add("SECTION_LINK_NOT_LIVE", fmt.Sprintf("the button leads to %s, which is not on the store. Change the link or remove the button.", s.CTA.Href), i, s)
			}
		}
		more, err := textLinkReadiness(ctx, p, s.Body, where+", section "+fmt.Sprint(i+1), "pages")
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}

func capitalFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// pagesReadiness is everything the pages still need: the home sections when the home is built from them, and
// every page that is not hidden. pub is the published pages (nil when none), to warn about a changed address.
func pagesReadiness(ctx context.Context, p pages, doc PagesDoc, pub *PagesDoc) ([]Item, error) {
	out := []Item{}
	if len(doc.Home.Sections) > 0 {
		shown := visible(doc.Home.Sections)
		switch {
		case len(shown) == 0:
			out = append(out, Item{"HOME_EMPTY", "Every section of the home page is switched off. Switch one on.", "pages", levelRequired})
		case !hasType(shown, typeHero):
			out = append(out, Item{"HOME_NO_HERO", "Add a Hero section to the home page, or switch one on.", "pages", levelRequired})
		}
		more, err := sectionItems(ctx, p, doc.Home.Sections, "the home page")
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	old := map[string]Page{}
	if pub != nil {
		for _, pg := range pub.List {
			old[pg.ID] = pg
		}
	}
	for _, pg := range doc.List {
		if pg.Hidden {
			continue
		}
		where := fmt.Sprintf("the page %q", pg.Title)
		if pg.Title == "" {
			where = "the page /pages/" + pg.Slug
			out = append(out, Item{"PAGE_TITLE_MISSING", fmt.Sprintf("Give the page /pages/%s a title.", pg.Slug), "pages", levelRequired})
		}
		if len(visible(pg.Sections)) == 0 {
			out = append(out, Item{"PAGE_EMPTY", fmt.Sprintf("Add a section to %s, or hide the page.", where), "pages", levelRequired})
		}
		more, err := sectionItems(ctx, p, pg.Sections, where)
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
		out = append(out, storyItems(pg, where)...)
		if was, ok := old[pg.ID]; ok && !was.Hidden && was.Slug != pg.Slug {
			out = append(out, Item{"PAGE_SLUG_CHANGED", fmt.Sprintf("The web address of %s changed from /pages/%s to /pages/%s. Add a redirect so old links still work.", where, was.Slug, pg.Slug), "pages", levelWarning})
		}
		if pg.SEO.Description == "" {
			out = append(out, Item{"PAGE_NO_SEO_DESCRIPTION", fmt.Sprintf("Add a search description to %s.", where), "pages", levelWarning})
		}
	}
	return out, nil
}

func hasType(ss []Section, t string) bool {
	for _, s := range ss {
		if s.Type == t {
			return true
		}
	}
	return false
}
