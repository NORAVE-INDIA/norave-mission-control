package site

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// checkPages validates the whole pages document a person sent and returns it as the payload stores it under
// "pages". It checks shape and limits only: what a page still needs before it can go live (a headline, a photo)
// is readiness, so a half written page can be saved.
func checkPages(in PagesDoc) (map[string]any, map[string]string) {
	bad := map[string]string{}
	doc := emptyPages()
	doc.Home.Sections = checkSections(in.Home.Sections, "pages.home.sections", bad)
	refuseTypes(in.Home.Sections, "pages.home.sections", "This section is only for the women's front page.", bad, typeJournal)
	doc.Women.Sections = checkSections(in.Women.Sections, "pages.women.sections", bad)
	refuseTypes(in.Women.Sections, "pages.women.sections", "This section is only for the men's front page.", bad, typeDoor, typeFeatured)
	if len(in.List) > maxPages {
		bad["pages.list"] = fmt.Sprintf("Keep to %d pages.", maxPages)
	}
	ids, slugs := map[string]bool{}, map[string]bool{}
	for i, p := range in.List {
		path := fmt.Sprintf("pages.list.%d", i)
		page := Page{Hidden: p.Hidden, Sections: checkSections(p.Sections, path+".sections", bad)}
		refuseTypes(p.Sections, path+".sections", "This section is only for a front page.", bad, typeDoor, typeJournal)
		page.ID = strings.TrimSpace(p.ID)
		if !idPattern.MatchString(page.ID) {
			bad[path+".id"] = "This page has no valid id. Reload and try again."
		} else if ids[page.ID] {
			bad[path+".id"] = "Two pages have the same id. Reload and try again."
		}
		ids[page.ID] = true
		page.Slug = strings.TrimSpace(p.Slug)
		switch {
		case len(page.Slug) < minSlug || len(page.Slug) > maxSlug || !slugPattern.MatchString(page.Slug):
			bad[path+".slug"] = fmt.Sprintf("Use %d to %d lowercase letters or numbers, with single dashes between words.", minSlug, maxSlug)
		case reservedSlugs[page.Slug]:
			bad[path+".slug"] = "The store already uses this web address. Choose another."
		case slugs[page.Slug]:
			bad[path+".slug"] = "Another page already has this web address."
		}
		slugs[page.Slug] = true
		page.Title = cleanLine(p.Title, maxPageTitle, path+".title", "title", bad)
		page.SEO.Title = cleanLine(p.SEO.Title, maxPageSEOTitle, path+".seo.title", "search title", bad)
		page.SEO.Description = cleanLine(p.SEO.Description, maxPageSEODesc, path+".seo.description", "search description", bad)
		page.Story = checkStory(p.Story, path+".story", bad)
		doc.List = append(doc.List, page)
	}
	return pagesMap(doc), bad
}

// refuseTypes refuses the section types a page may not carry.
func refuseTypes(ss []Section, path, message string, bad map[string]string, types ...string) {
	for i, s := range ss {
		if slices.Contains(types, s.Type) {
			bad[fmt.Sprintf("%s.%d.type", path, i)] = message
		}
	}
}

// pagesMap is a document as the generic map the payload holds.
func pagesMap(doc PagesDoc) map[string]any {
	out := map[string]any{}
	_ = json.Unmarshal(mustJSON(doc), &out)
	return out
}

// pagesOf reads the pages of a payload. A payload without pages, or with something unreadable, has none.
func pagesOf(payload map[string]any) PagesDoc {
	doc := emptyPages()
	raw, ok := payload["pages"]
	if !ok || raw == nil {
		return doc
	}
	if err := json.Unmarshal(mustJSON(raw), &doc); err != nil {
		return emptyPages()
	}
	if doc.Home.Sections == nil {
		doc.Home.Sections = []Section{}
	}
	if doc.Women.Sections == nil {
		doc.Women.Sections = []Section{}
	}
	if doc.List == nil {
		doc.List = []Page{}
	}
	for i := range doc.List {
		if doc.List[i].Sections == nil {
			doc.List[i].Sections = []Section{}
		}
	}
	return doc
}

// liveSlugs are the web addresses of the pages that are on the store: present and not hidden.
func liveSlugs(doc PagesDoc) map[string]bool {
	out := map[string]bool{}
	for _, p := range doc.List {
		if !p.Hidden && p.Slug != "" {
			out[p.Slug] = true
		}
	}
	return out
}
