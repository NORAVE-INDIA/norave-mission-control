package site

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

func hero(id string) Section { return Section{ID: id, Type: typeHero, Headline: "Made to ride"} }
func page(id, slug string, ss ...Section) Page {
	return Page{ID: id, Slug: slug, Title: "Our story", Sections: ss}
}

func TestCheckSectionTypes(t *testing.T) {
	long := strings.Repeat("a", 5000)
	tests := []struct {
		name string
		in   Section
		bad  string // field that must be refused, "" for none
	}{
		{"hero fine", Section{ID: "s_aaaa", Type: typeHero, Headline: "Hi", CTA: &CTA{Label: "Shop", Href: "/products"}, Hat: true}, ""},
		{"hero headline too long", Section{ID: "s_aaaa", Type: typeHero, Headline: long}, "headline"},
		{"hero half a button", Section{ID: "s_aaaa", Type: typeHero, CTA: &CTA{Label: "Shop"}}, "cta"},
		{"hero script link", Section{ID: "s_aaaa", Type: typeHero, CTA: &CTA{Label: "Shop", Href: "javascript:alert(1)"}}, "cta.href"},
		{"hero empty button is none", Section{ID: "s_aaaa", Type: typeHero, CTA: &CTA{}}, ""},
		{"band", Section{ID: "s_aaaa", Type: typeBand}, ""},
		{"featured fine", Section{ID: "s_aaaa", Type: typeFeatured, ProductSlug: "classic-belt"}, ""},
		{"featured with button words", Section{ID: "s_aaaa", Type: typeFeatured, ProductSlug: "classic-belt", ButtonLabel: "See the belt"}, ""},
		{"featured button words too long", Section{ID: "s_aaaa", Type: typeFeatured, ButtonLabel: strings.Repeat("a", maxButtonLabel+1)}, "button_label"},
		{"signup fine", Section{ID: "s_aaaa", Type: typeSignup, Heading: "Hear first", Body: "We email only when a **new batch** opens.", ButtonLabel: "Notify me"}, ""},
		{"signup empty uses the store words", Section{ID: "s_aaaa", Type: typeSignup}, ""},
		{"signup words too long", Section{ID: "s_aaaa", Type: typeSignup, Body: strings.Repeat("a", maxSignupWords+1)}, "body"},
		{"signup asks for offers", Section{ID: "s_aaaa", Type: typeSignup, Offers: true, OffersLabel: "Also send me offers"}, ""},
		{"signup offers words too long", Section{ID: "s_aaaa", Type: typeSignup, Offers: true, OffersLabel: strings.Repeat("a", maxOffersBox+1)}, "offers_label"},
		{"signup offers off ignores its words", Section{ID: "s_aaaa", Type: typeSignup, OffersLabel: strings.Repeat("a", maxOffersBox+1)}, ""},
		{"featured bad slug", Section{ID: "s_aaaa", Type: typeFeatured, ProductSlug: "Classic Belt"}, "product_slug"},
		{"products", Section{ID: "s_aaaa", Type: typeProducts, Heading: "New in"}, ""},
		{"trending", Section{ID: "s_aaaa", Type: typeTrending}, ""},
		{"products as a list", Section{ID: "s_aaaa", Type: typeProducts, Layout: "list"}, ""},
		{"products as a grid", Section{ID: "s_aaaa", Type: typeProducts, Layout: "grid"}, ""},
		{"products with a wild layout", Section{ID: "s_aaaa", Type: typeProducts, Layout: "carousel"}, "layout"},
		{"products showing 8 with a view all", Section{ID: "s_aaaa", Type: typeProducts, Count: 8, ViewAll: "See every piece"}, ""},
		{"products showing too many", Section{ID: "s_aaaa", Type: typeProducts, Count: maxShowCount + 1}, "count"},
		{"products showing a negative count", Section{ID: "s_aaaa", Type: typeProducts, Count: -1}, "count"},
		{"products view all too long", Section{ID: "s_aaaa", Type: typeProducts, ViewAll: strings.Repeat("a", maxButtonLabel+1)}, "view_all"},
		{"lookbook", Section{ID: "s_aaaa", Type: typeLookbook, Heading: "Worn together"}, ""},
		{"category tiles", Section{ID: "s_aaaa", Type: typeTiles, Heading: "Shop by category"}, ""},
		{"category tiles without a heading", Section{ID: "s_aaaa", Type: typeTiles}, ""},
		{"category tiles with shop all words", Section{ID: "s_aaaa", Type: typeTiles, ViewAll: "Every piece"}, ""},
		{"category tiles shop all words too long", Section{ID: "s_aaaa", Type: typeTiles, ViewAll: strings.Repeat("a", maxButtonLabel+1)}, "view_all"},
		{"category tiles heading too long", Section{ID: "s_aaaa", Type: typeTiles, Heading: strings.Repeat("a", maxSectionHead+1)}, "heading"},
		{"lookbook heading empty", Section{ID: "s_aaaa", Type: typeLookbook}, ""},
		{"lookbook heading too long", Section{ID: "s_aaaa", Type: typeLookbook, Heading: strings.Repeat("a", maxLookbookHead+1)}, "heading"},
		{"photo fine", Section{ID: "s_aaaa", Type: typePhoto, AssetID: goodID, Alt: "A hat", Focus: &Focus{X: 10, Y: 90}}, ""},
		{"photo empty draft", Section{ID: "s_aaaa", Type: typePhoto}, ""},
		{"photo bad asset", Section{ID: "s_aaaa", Type: typePhoto, AssetID: "nope"}, "asset_id"},
		{"photo focus 101", Section{ID: "s_aaaa", Type: typePhoto, AssetID: goodID, Focus: &Focus{X: 101}}, "focus"},
		{"photo alt too long", Section{ID: "s_aaaa", Type: typePhoto, Alt: strings.Repeat("a", maxAlt+1)}, "alt"},
		{"text fine", Section{ID: "s_aaaa", Type: typeText, Body: "Hello **there**", Align: "center"}, ""},
		{"text bad align", Section{ID: "s_aaaa", Type: typeText, Align: "right"}, "align"},
		{"text with a heading", Section{ID: "s_aaaa", Type: typeText, Body: "# Title"}, "body"},
		{"unknown type", Section{ID: "s_aaaa", Type: "video"}, "type"},
		{"no type", Section{ID: "s_aaaa"}, "type"},
		{"bad id", Section{ID: "X", Type: typeBand}, "id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bad := map[string]string{}
			out := checkSection(tt.in, "pages.home.sections.0", bad)
			if tt.bad == "" && len(bad) > 0 {
				t.Fatalf("unexpected refusals %v", bad)
			}
			if tt.bad != "" && bad["pages.home.sections.0."+tt.bad] == "" {
				t.Fatalf("%s not refused: %v", tt.bad, bad)
			}
			if tt.in.Type == "video" && !strings.Contains(bad["pages.home.sections.0.type"], "not available") {
				t.Errorf("unknown type message: %v", bad)
			}
			if out.ID != strings.TrimSpace(tt.in.ID) || out.Type != tt.in.Type {
				t.Errorf("id and type must be kept: %+v", out)
			}
		})
	}
}

func TestCheckSectionDropsForeignFields(t *testing.T) {
	bad := map[string]string{}
	out := checkSection(Section{ID: "s_aaaa", Type: typeBand, Headline: "x", Image: "https://evil.test/x.png", AssetID: goodID, CTA: &CTA{Label: "a", Href: "/"}}, "p", bad)
	if out.Headline != "" || out.Image != "" || out.AssetID != "" || out.CTA != nil {
		t.Errorf("a band keeps no fields: %+v", out)
	}
	out = checkSection(Section{ID: "s_aaaa", Type: typePhoto, AssetID: strings.ToUpper(goodID), Image: "https://evil.test/x.png"}, "p", bad)
	if out.Image != "" || out.AssetID != goodID {
		t.Errorf("the address is never taken from the client, ids are lower case: %+v", out)
	}
}

func TestCheckPagesDocument(t *testing.T) {
	many := func(n int) []Section {
		out := make([]Section, n)
		for i := range out {
			out[i] = Section{ID: fmt.Sprintf("s_%04d", i), Type: typeBand}
		}
		return out
	}
	pageN := func(n int) []Page {
		out := make([]Page, n)
		for i := range out {
			out[i] = page(fmt.Sprintf("p_%04d", i), fmt.Sprintf("page-%d", i), Section{ID: "s_aaaa", Type: typeBand})
		}
		return out
	}
	tests := []struct {
		name string
		in   PagesDoc
		bad  string
	}{
		{"empty", PagesDoc{}, ""},
		{"fine", PagesDoc{Home: HomePage{Sections: []Section{hero("s_aaaa")}}, List: []Page{page("p_aaaa", "our-story", hero("s_bbbb"))}}, ""},
		{"shipping policy is allowed", PagesDoc{List: []Page{page("p_aaaa", "shipping-policy")}}, ""},
		{"21 sections", PagesDoc{Home: HomePage{Sections: many(21)}}, "pages.home.sections"},
		{"20 sections", PagesDoc{Home: HomePage{Sections: many(20)}}, ""},
		{"31 pages", PagesDoc{List: pageN(31)}, "pages.list"},
		{"30 pages", PagesDoc{List: pageN(30)}, ""},
		{"two heroes", PagesDoc{Home: HomePage{Sections: []Section{hero("s_aaaa"), hero("s_bbbb")}}}, "pages.home.sections.1.type"},
		{"two lookbooks", PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeLookbook}, {ID: "s_bbbb", Type: typeLookbook}}}}, "pages.home.sections.1.type"},
		{"two category tiles", PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeTiles}, {ID: "s_bbbb", Type: typeTiles}}}}, "pages.home.sections.1.type"},
		{"two signups", PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeSignup}, {ID: "s_bbbb", Type: typeSignup}}}}, "pages.home.sections.1.type"},
		{"two trending", PagesDoc{List: []Page{page("p_aaaa", "ab", Section{ID: "s_aaaa", Type: typeTrending}, Section{ID: "s_bbbb", Type: typeTrending})}}, "pages.list.0.sections.1.type"},
		{"hero on two pages is fine", PagesDoc{Home: HomePage{Sections: []Section{hero("s_aaaa")}}, List: []Page{page("p_aaaa", "ab", hero("s_aaaa"))}}, ""},
		{"duplicate section ids", PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeBand}, {ID: "s_aaaa", Type: typeText}}}}, "pages.home.sections.1.id"},
		{"duplicate page ids", PagesDoc{List: []Page{page("p_aaaa", "one-x"), page("p_aaaa", "two-x")}}, "pages.list.1.id"},
		{"duplicate slugs", PagesDoc{List: []Page{page("p_aaaa", "same"), page("p_bbbb", "same")}}, "pages.list.1.slug"},
		{"reserved slug", PagesDoc{List: []Page{page("p_aaaa", "products")}}, "pages.list.0.slug"},
		{"reserved contact", PagesDoc{List: []Page{page("p_aaaa", "contact")}}, "pages.list.0.slug"},
		{"slug upper case", PagesDoc{List: []Page{page("p_aaaa", "Our-Story")}}, "pages.list.0.slug"},
		{"slug with slash", PagesDoc{List: []Page{page("p_aaaa", "a/b")}}, "pages.list.0.slug"},
		{"slug too short", PagesDoc{List: []Page{page("p_aaaa", "a")}}, "pages.list.0.slug"},
		{"slug double dash", PagesDoc{List: []Page{page("p_aaaa", "a--b")}}, "pages.list.0.slug"},
		{"slug too long", PagesDoc{List: []Page{page("p_aaaa", strings.Repeat("a", 61))}}, "pages.list.0.slug"},
		{"no slug", PagesDoc{List: []Page{page("p_aaaa", "")}}, "pages.list.0.slug"},
		{"title too long", PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "ab", Title: strings.Repeat("a", 81)}}}, "pages.list.0.title"},
		{"seo title too long", PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "ab", SEO: PageSEO{Title: strings.Repeat("a", 71)}}}}, "pages.list.0.seo.title"},
		{"seo description too long", PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "ab", SEO: PageSEO{Description: strings.Repeat("a", 161)}}}}, "pages.list.0.seo.description"},
		{"bad page id", PagesDoc{List: []Page{page("P", "ab")}}, "pages.list.0.id"},
		{"error path of a section on a page", PagesDoc{List: []Page{page("p_aaaa", "ab", Section{ID: "s_aaaa", Type: typeHero, Headline: strings.Repeat("a", 500)})}}, "pages.list.0.sections.0.headline"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, bad := checkPages(tt.in)
			if tt.bad == "" && len(bad) > 0 {
				t.Fatalf("unexpected refusals %v", bad)
			}
			if tt.bad != "" && bad[tt.bad] == "" {
				t.Fatalf("%s not refused: %v", tt.bad, bad)
			}
			if _, ok := out["home"]; !ok {
				t.Errorf("the stored document has a home: %v", out)
			}
			if _, ok := out["list"].([]any); !ok {
				t.Errorf("the list is never null: %v", out["list"])
			}
		})
	}
}

func TestPagesRoundTrip(t *testing.T) {
	in := PagesDoc{
		Home:  HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeHero, Headline: "Hi", CTA: &CTA{Label: "Shop", Href: "/products"}, Hat: true}, {ID: "s_bbbb", Type: typeBand}}},
		Women: HomePage{Sections: []Section{{ID: "s_dddd", Type: typeJournal, Heading: "The Journal"}}},
		List: []Page{{ID: "p_aaaa", Slug: "our-story", Title: "Our story", SEO: PageSEO{Title: "T", Description: "D"}, Hidden: true,
			Sections: []Section{{ID: "s_cccc", Type: typePhoto, AssetID: goodID, Alt: "A", Focus: &Focus{X: 1, Y: 2}}}}},
	}
	m, bad := checkPages(in)
	if len(bad) > 0 {
		t.Fatal(bad)
	}
	got := pagesOf(map[string]any{"pages": m})
	if string(mustJSON(got)) != string(mustJSON(in)) {
		t.Errorf("round trip\n got %s\nwant %s", mustJSON(got), mustJSON(in))
	}
	if pg := pagesOf(map[string]any{}); pg.Home.Sections == nil || pg.Women.Sections == nil || pg.List == nil {
		t.Error("no pages reads as empty lists, not null")
	}
	if pg := pagesOf(map[string]any{"pages": "junk"}); len(pg.List) != 0 {
		t.Error("an unreadable value reads as no pages")
	}
	if s := Starter()["pages"]; s == nil || len(pagesOf(map[string]any{"pages": s}).List) != 0 {
		t.Errorf("the starter has empty pages: %v", s)
	}
}

func TestCheckPartsPages(t *testing.T) {
	if (DraftInput{Pages: &PagesDoc{}}).empty() {
		t.Error("a save with only pages is not empty")
	}
	parts, bad := checkParts(DraftInput{Pages: &PagesDoc{List: []Page{page("p_aaaa", "our-story", hero("s_aaaa"))}}})
	if len(bad) > 0 || parts["pages"] == nil {
		t.Fatalf("parts %v bad %v", parts, bad)
	}
	if _, ok := parts["home"]; ok {
		t.Error("only the pages part is carried")
	}
	_, bad = checkParts(DraftInput{Pages: &PagesDoc{List: []Page{page("p_aaaa", "cart")}}})
	if bad["pages.list.0.slug"] == "" {
		t.Errorf("a reserved slug is refused through checkParts: %v", bad)
	}
}

func flatOf(doc PagesDoc) map[string]any {
	out := map[string]any{}
	pagesFlat(doc, out)
	return out
}

func TestPagesFlat(t *testing.T) {
	doc := PagesDoc{
		Home: HomePage{Sections: []Section{hero("s_aaaa"), {ID: "s_bbbb", Type: typePhoto, AssetID: goodID, Alt: "A", Focus: &Focus{X: 30, Y: 40}}}},
		List: []Page{page("p_aaaa", "our-story", Section{ID: "s_cccc", Type: typeText, Body: "Story"}), {ID: "p_bbbb", Slug: "faq", Title: "FAQ", Hidden: true}},
	}
	f := flatOf(doc)
	if !strings.Contains(str(f["pages_home"]), "hero: | Made to ride") || strings.Count(str(f["pages_home"]), "\n") != 1 {
		t.Errorf("pages_home %q", f["pages_home"])
	}
	if f["pages_list"] != "Our story /pages/our-story\nFAQ /pages/faq [hidden]" {
		t.Errorf("pages_list %q", f["pages_list"])
	}
	if f["pages_media"] != "s_bbbb "+goodID+" 30% 40%" {
		t.Errorf("pages_media %q", f["pages_media"])
	}
	if !strings.Contains(str(f["pages_text.p_aaaa"]), "Story") {
		t.Errorf("page text %q", f["pages_text.p_aaaa"])
	}
	if len(flatOf(emptyPages())) != 0 {
		t.Error("no pages adds nothing to the flat form")
	}
	for i := 0; i < 5; i++ {
		if again := flatOf(doc); string(mustJSON(again)) != string(mustJSON(f)) {
			t.Error("flat form is not deterministic")
		}
	}
	// A photo only edit is a change.
	other := doc
	other.Home = HomePage{Sections: []Section{doc.Home.Sections[0], {ID: "s_bbbb", Type: typePhoto, AssetID: "018f0000-0000-7000-8000-0000000000bb", Alt: "A", Focus: &Focus{X: 30, Y: 40}}}}
	if sameFlat(flatOf(doc), flatOf(other)) {
		t.Error("changing only the photograph must count as a change")
	}
	if got := changedFields(flatOf(doc), flatOf(other)); !contains(got, "pages_media") {
		t.Errorf("changed fields %v", got)
	}
	other.Home.Sections[0] = Section{ID: "s_aaaa", Type: typeHero, Headline: "Changed"}
	if got := changedFields(flatOf(doc), flatOf(other)); !contains(got, "pages_home") {
		t.Errorf("changed fields %v", got)
	}
}

func TestPagesFlatCapped(t *testing.T) {
	body := strings.Repeat("word ", 400) // 2000 letters
	ss := make([]Section, maxSections)
	for i := range ss {
		ss[i] = Section{ID: fmt.Sprintf("s_%04d", i), Type: typeText, Body: body}
	}
	doc := PagesDoc{Home: HomePage{Sections: ss}}
	for i := 0; i < maxPages; i++ {
		doc.List = append(doc.List, Page{ID: fmt.Sprintf("p_%04d", i), Slug: fmt.Sprintf("page-%d", i), Title: "T", Sections: ss})
	}
	f := flatOf(doc)
	if len(f) != maxPages+3 { // home, list, names, one text per page
		t.Errorf("keys %d", len(f))
	}
	for k, v := range f {
		if s, ok := v.(string); ok && strings.HasPrefix(k, "pages_text.") && len([]rune(s)) > maxFlatPage+40 {
			t.Errorf("%s is %d letters", k, len([]rune(s)))
		}
	}
	if n := len([]rune(str(f["pages_home"]))); n > maxFlatHome+40 {
		t.Errorf("pages_home is %d letters", n)
	}
	// A change past the cap still shows.
	ss2 := append([]Section{}, ss...)
	ss2[19].Body = "changed"
	doc2 := doc
	doc2.Home = HomePage{Sections: ss2}
	if sameFlat(f, flatOf(doc2)) {
		t.Error("a change past the cap must still count as a change")
	}
}

func TestPageFieldsForDiff(t *testing.T) {
	a := flatOf(PagesDoc{List: []Page{page("p_aaaa", "our-story", Section{ID: "s_aaaa", Type: typeText, Body: "Old"})}})
	b := flatOf(PagesDoc{List: []Page{page("p_aaaa", "our-story", Section{ID: "s_aaaa", Type: typeText, Body: "New"})}})
	res := publish.Diff(append(append([]publish.Field{}, publish.SiteFields...), pageFields(a, b)...), a, b)
	if len(res.Changes) != 1 || res.Changes[0].Field != "pages_text.p_aaaa" || res.Changes[0].Label != "Page: Our story" {
		t.Fatalf("changes %+v", res.Changes)
	}
	// A page that is gone shows too, named by the side that still has it.
	res = publish.Diff(append(append([]publish.Field{}, publish.SiteFields...), pageFields(a, map[string]any{})...), a, map[string]any{})
	if len(res.Changes) == 0 || res.Changes[len(res.Changes)-1].Label != "Page: Our story" {
		t.Fatalf("removed page %+v", res.Changes)
	}
}

// One change to the pages must show in the three hard coded lists: the changed fields, the history table and a restore.
func TestPagesInEveryList(t *testing.T) {
	a := flatOf(emptyPages())
	b := flatOf(PagesDoc{Home: HomePage{Sections: []Section{hero("s_aaaa")}}})
	if got := changedFields(a, b); !contains(got, "pages_home") {
		t.Errorf("changedFields %v", got)
	}
	keys := publish.FieldKeys(publish.SiteFields)
	for _, k := range []string{"pages_home", "pages_media", "pages_list"} {
		if !contains(keys, k) {
			t.Errorf("SiteFields misses %s", k)
		}
	}
	old := map[string]any{"pages": map[string]any{"home": map[string]any{"sections": []any{map[string]any{"id": "s_aaaa", "type": "band"}}}, "list": []any{}}}
	got := pagesOf(restoredPayload(Starter(), map[string]any{}, old))
	if len(got.Home.Sections) != 1 {
		t.Errorf("a restore brings the pages back: %+v", got)
	}
	if len(pagesOf(restoredPayload(map[string]any{"pages": old["pages"]}, map[string]any{}, map[string]any{})).Home.Sections) != 1 {
		t.Error("a version from before pages keeps today's pages")
	}
}

func fakePages(slugs ...string) pages {
	set := map[string]bool{}
	for _, s := range slugs {
		set[s] = true
	}
	return pages{contact: true, slugs: set, product: func(_ context.Context, slug string) (bool, error) { return slug == "classic-belt", nil },
		collection:    func(_ context.Context, slug string) (bool, error) { return slug == "boots", nil },
		anyCollection: func(context.Context) (bool, error) { return true, nil }}
}

func codesOf(items []Item) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.Code)
	}
	return out
}

func TestSectionsHomeNeedsNoLegacyText(t *testing.T) {
	flat := flatOf(PagesDoc{Home: HomePage{Sections: []Section{hero("s_aaaa")}}})
	flat["headline"], flat["body"] = "", ""
	if got := readiness(flat); len(got) != 0 {
		t.Errorf("a sections home with an empty legacy home is ready: %v", got)
	}
	if got := readiness(map[string]any{}); len(got) != 3 {
		t.Errorf("a legacy home still needs its text: %v", got)
	}
	items, err := pagesReadiness(context.Background(), fakePages(), PagesDoc{Home: HomePage{Sections: []Section{hero("s_aaaa")}}}, nil)
	if err != nil || len(items) != 0 {
		t.Errorf("items %v err %v", items, err)
	}
	items, _ = pagesReadiness(context.Background(), fakePages(), emptyPages(), nil)
	if len(items) != 0 {
		t.Errorf("no sections means the legacy home: %v", items)
	}
}

func TestPagesReadinessCodes(t *testing.T) {
	ctx := context.Background()
	hidden := func(s Section) Section { s.Hidden = true; return s }
	tests := []struct {
		name string
		doc  PagesDoc
		pub  *PagesDoc
		live []string
		want []string
	}{
		{"all off", PagesDoc{Home: HomePage{Sections: []Section{hidden(hero("s_aaaa"))}}}, nil, nil, []string{"HOME_EMPTY"}},
		{"no hero", PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeBand}}}}, nil, nil, []string{"HOME_NO_HERO"}},
		{"hero without headline", PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeHero}}}}, nil, nil, []string{"SECTION_FIELD_MISSING"}},
		{"off section is not checked", PagesDoc{Home: HomePage{Sections: []Section{hero("s_aaaa"), hidden(Section{ID: "s_bbbb", Type: typeText})}}}, nil, nil, nil},
		{"text without body", PagesDoc{List: []Page{page("p_aaaa", "ab", Section{ID: "s_aaaa", Type: typeText})}}, nil, nil, []string{"SECTION_FIELD_MISSING", "PAGE_NO_SEO_DESCRIPTION"}},
		{"featured without product", PagesDoc{List: []Page{page("p_aaaa", "ab", Section{ID: "s_aaaa", Type: typeFeatured})}}, nil, nil, []string{"SECTION_FIELD_MISSING", "PAGE_NO_SEO_DESCRIPTION"}},
		{"featured product gone", PagesDoc{List: []Page{page("p_aaaa", "ab", Section{ID: "s_aaaa", Type: typeFeatured, ProductSlug: "old-belt"})}}, nil, nil, []string{"FEATURED_PRODUCT_GONE", "PAGE_NO_SEO_DESCRIPTION"}},
		{"featured product there", PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "ab", Title: "T", SEO: PageSEO{Description: "d"}, Sections: []Section{{ID: "s_aaaa", Type: typeFeatured, ProductSlug: "classic-belt"}}}}}, nil, nil, nil},
		{"photo without image", PagesDoc{List: []Page{page("p_aaaa", "ab", Section{ID: "s_aaaa", Type: typePhoto})}}, nil, nil, []string{"SECTION_IMAGE_MISSING", "PAGE_NO_SEO_DESCRIPTION"}},
		{"photo without alt", PagesDoc{List: []Page{page("p_aaaa", "ab", Section{ID: "s_aaaa", Type: typePhoto, AssetID: goodID})}}, nil, nil, []string{"SECTION_ALT_MISSING", "PAGE_NO_SEO_DESCRIPTION"}},
		{"page without title", PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "ab", SEO: PageSEO{Description: "d"}, Sections: []Section{{ID: "s_aaaa", Type: typeBand}}}}}, nil, nil, []string{"PAGE_TITLE_MISSING"}},
		{"empty page", PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "ab", Title: "T", SEO: PageSEO{Description: "d"}}}}, nil, nil, []string{"PAGE_EMPTY"}},
		{"hidden page is not checked", PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "ab", Hidden: true}}}, nil, nil, nil},
		{"button to a hidden page", PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeHero, Headline: "H", CTA: &CTA{Label: "Read", Href: "/pages/faq"}}}}}, nil, nil, []string{"SECTION_LINK_NOT_LIVE"}},
		{"button to a live page", PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeHero, Headline: "H", CTA: &CTA{Label: "Read", Href: "/pages/faq"}}}}}, nil, []string{"faq"}, nil},
		{"button to the contact page", PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeHero, Headline: "H", CTA: &CTA{Label: "Write", Href: "/contact"}}}}}, nil, nil, nil},
		{"text link to nowhere", PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeHero, Headline: "H", Body: "See [this](/pages/nope)."}}}}, nil, nil, []string{"TEXT_LINK_MISSING"}},
		{"slug changed", PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "new-x", Title: "T", SEO: PageSEO{Description: "d"}, Sections: []Section{{ID: "s_aaaa", Type: typeBand}}}}},
			&PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "old-x"}}}, nil, []string{"PAGE_SLUG_CHANGED"}},
		{"slug changed but was hidden", PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "new-x", Title: "T", SEO: PageSEO{Description: "d"}, Sections: []Section{{ID: "s_aaaa", Type: typeBand}}}}},
			&PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "old-x", Hidden: true}}}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := fakePages(tt.live...)
			items, err := pagesReadiness(ctx, p, tt.doc, tt.pub)
			if err != nil {
				t.Fatal(err)
			}
			got := codesOf(items)
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("codes %v, want %v\n%v", got, tt.want, items)
			}
			for _, it := range items {
				if strings.Contains(it.Message, "—") || strings.Contains(it.Message, "--") {
					t.Errorf("dash in copy: %s", it.Message)
				}
				wantLevel := levelRequired
				if it.Code == "PAGE_SLUG_CHANGED" || it.Code == "PAGE_NO_SEO_DESCRIPTION" {
					wantLevel = levelWarning
				}
				if it.Level != wantLevel {
					t.Errorf("%s has level %s", it.Code, it.Level)
				}
			}
		})
	}
}

func TestLiveContentPages(t *testing.T) {
	ctx := context.Background()
	p := fakePages("our-story")
	cases := map[string]bool{
		"/pages/our-story": true, "/pages/our-story/": true, "/pages/our-story#x": true, "/pages/our-story?a=1": true,
		"/pages/other": false, "/pages/": false, "/pages/our-story/x": false, "/contact": true, "/products/classic-belt": true, "/products/gone": false,
		"/collections": true, "/collections/": true, "/collections/boots": true, "/collections/boots/": true, "/collections/boots?x=1": true,
		"/collections/hats": false, "/collections/boots/x": false, "/search": true, "/search?q=belt": true, "/search/": true, "/searching": false,
		"/shop": true, "/shop?sort=price_asc": true, "/shop/": true, "/shop#top": true, "/shopping": false, "/shop/x": false,
		"/lookbook": true, "/lookbooks": false, "/track": true, "/track/": true, "/tracking": false,
	}
	for href, want := range cases {
		if got, err := p.live(ctx, href); err != nil || got != want {
			t.Errorf("live(%q) = %v %v, want %v", href, got, err, want)
		}
	}
	// A page that is hidden or missing from the document is not live; redirects learn the same set.
	doc := PagesDoc{List: []Page{{ID: "p_aaaa", Slug: "shown"}, {ID: "p_bbbb", Slug: "hid", Hidden: true}}}
	set := liveSlugs(doc)
	if !set["shown"] || set["hid"] {
		t.Errorf("live slugs %v", set)
	}
	none := pages{anyCollection: func(context.Context) (bool, error) { return false, nil }}
	if got, err := none.live(ctx, "/collections"); err != nil || got {
		t.Errorf("no categories on the store: live(/collections) = %v %v", got, err)
	}
	rp := pages{contact: true, slugs: set}
	items, _ := redirectsReadiness(ctx, rp, []Redirect{{From: "/pages/shown", To: "/"}, {From: "/old", To: "/pages/hid"}, {From: "/older", To: "/pages/shown"}})
	got := codesOf(items)
	if strings.Join(got, ",") != "REDIRECT_HIDES_PAGE,REDIRECT_LINK_MISSING" {
		t.Errorf("redirect items %v", got)
	}
	nav, _ := navReadiness(ctx, rp, []FooterLink{{Label: "Hid", Href: "/pages/hid", On: true}, {Label: "Shown", Href: "/pages/shown", On: true}})
	if len(nav) != 1 {
		t.Errorf("nav items %v", nav)
	}
}

func TestApplyImagesAndDropGone(t *testing.T) {
	variants := []byte(`[{"ratio":"orig","width":1920,"height":1080,"key":"m/a/1920.webp","bytes":1}]`)
	ready := dbq.ListImageAssetsRow{ID: goodID, Status: "ready", Variants: variants}
	doc := PagesDoc{
		Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typePhoto, AssetID: goodID, Image: "https://old.example/x.png"}, {ID: "s_bbbb", Type: typePhoto}}},
		List: []Page{page("p_aaaa", "ab", Section{ID: "s_cccc", Type: typePhoto, AssetID: goodID})},
	}
	list := photos(&doc)
	if len(list) != 3 || list[2].path != "pages.list.0.sections.0" || list[2].scope != "p_aaaa" {
		t.Fatalf("photos %+v", list)
	}
	if err := applyImages(list, map[string]dbq.ListImageAssetsRow{goodID: ready}, "https://media.example"); err != nil {
		t.Fatal(err)
	}
	if doc.Home.Sections[0].Image != "https://media.example/m/a/1920.webp" || doc.List[0].Sections[0].Image != doc.Home.Sections[0].Image || doc.Home.Sections[1].Image != "" {
		t.Errorf("images %+v", doc)
	}
	trashed := ready
	d := time.Now()
	trashed.DeletedAt = &d
	for name, rows := range map[string]map[string]dbq.ListImageAssetsRow{"missing": {}, "trashed": {goodID: trashed}, "pending": {goodID: {ID: goodID, Status: "pending"}}} {
		var pr *httpapi.Problem
		err := applyImages(photos(&doc), rows, "https://media.example")
		if !errors.As(err, &pr) || pr.Code != "MEDIA_UNUSABLE" || pr.Status != 422 || pr.Fields["pages.home.sections.0.asset_id"] == "" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := applyImages(photos(&doc), map[string]dbq.ListImageAssetsRow{goodID: {ID: goodID, Status: "ready", Variants: []byte(`[]`)}}, "https://media.example"); err == nil {
		t.Error("a photograph with no public address is refused")
	}
	skipped := dropGone(photos(&doc), map[string]dbq.ListImageAssetsRow{})
	if len(skipped) != 2 || skipped[0].Field != "pages.home.sections.0.asset_id" || doc.Home.Sections[0].AssetID != "" || doc.List[0].Sections[0].Image != "" {
		t.Errorf("skipped %+v doc %+v", skipped, doc)
	}
}

func TestSectionLineKeepsLineBreaks(t *testing.T) {
	cases := []struct {
		name string
		a, b string
		same bool
	}{
		{"paragraph split is a change", "A B", "A\n\nB", false},
		{"single break is a change", "A B", "A\nB", false},
		{"identical text matches", "A\nB", "A\nB", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := sectionLine(Section{Type: "text", Body: c.a})
			b := sectionLine(Section{Type: "text", Body: c.b})
			if (a == b) != c.same {
				t.Fatalf("same=%v want %v: %q vs %q", a == b, c.same, a, b)
			}
			if strings.Contains(a+b, "\n") {
				t.Fatalf("line must stay one line: %q %q", a, b)
			}
		})
	}
}

func TestProductsLayoutDefaultsToGrid(t *testing.T) {
	for in, want := range map[string]string{"": "grid", "grid": "grid", "list": "list"} {
		bad := map[string]string{}
		out := checkSection(Section{ID: "s_aaaa", Type: typeProducts, Layout: in}, "p", bad)
		if out.Layout != want || len(bad) != 0 {
			t.Errorf("layout %q became %q (%v), want %q", in, out.Layout, bad, want)
		}
	}
	// Only a products section keeps a layout.
	if out := checkSection(Section{ID: "s_aaaa", Type: typeText, Layout: "list"}, "p", map[string]string{}); out.Layout != "" {
		t.Errorf("a text section keeps no layout: %+v", out)
	}
}

func TestProductsCountAndViewAll(t *testing.T) {
	bad := map[string]string{}
	out := checkSection(Section{ID: "s_aaaa", Type: typeProducts, Count: 12, ViewAll: "  Every piece "}, "p", bad)
	if out.Count != 12 || out.ViewAll != "Every piece" || len(bad) != 0 {
		t.Errorf("kept %d %q (%v), want 12 \"Every piece\"", out.Count, out.ViewAll, bad)
	}
	// Zero means the store's default, so a section saved before the choice existed keeps working.
	if out := checkSection(Section{ID: "s_aaaa", Type: typeProducts}, "p", map[string]string{}); out.Count != 0 || out.ViewAll != "" {
		t.Errorf("an empty section keeps no count or label: %+v", out)
	}
	// Only a products section keeps them.
	if out := checkSection(Section{ID: "s_aaaa", Type: typeText, Count: 4, ViewAll: "x"}, "p", map[string]string{}); out.Count != 0 || out.ViewAll != "" {
		t.Errorf("a text section keeps no count or label: %+v", out)
	}
}

func TestLayoutAndLookbookShowInTheFlatForm(t *testing.T) {
	grid := PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeProducts, Layout: "grid"}, {ID: "s_bbbb", Type: typeLookbook, Heading: "Worn together"}}}}
	list := PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeProducts, Layout: "list"}, {ID: "s_bbbb", Type: typeLookbook, Heading: "Worn together"}}}}
	if !strings.Contains(str(flatOf(grid)["pages_home"]), "lookbook: | Worn together") {
		t.Errorf("lookbook line: %q", flatOf(grid)["pages_home"])
	}
	if sameFlat(flatOf(grid), flatOf(list)) {
		t.Error("switching a products section to a list must count as a change")
	}
	// A section saved before the choice existed (no layout) reads the same as a grid.
	old := PagesDoc{Home: HomePage{Sections: []Section{{ID: "s_aaaa", Type: typeProducts}, {ID: "s_bbbb", Type: typeLookbook, Heading: "Worn together"}}}}
	if !sameFlat(flatOf(old), flatOf(grid)) {
		t.Error("no layout and grid are the same thing")
	}
}

func TestDocumentSection(t *testing.T) {
	long := strings.Repeat("Words. ", 30000/7+10)
	cases := []struct {
		name  string
		in    Section
		field string // "" when it passes
	}{
		{"fine", Section{ID: "s_aaaa", Type: typeDocument, Heading: "Privacy", Updated: "2026-11-16", Body: "Intro.\n\n## What we keep\n\nLists:\n\n- a\n- b\n\n### Cookies\n\nMore."}, ""},
		{"no day is fine", Section{ID: "s_aaaa", Type: typeDocument, Heading: "Terms", Body: "## One\n\nText"}, ""},
		{"bad day", Section{ID: "s_aaaa", Type: typeDocument, Heading: "Terms", Updated: "16-11-2026", Body: "Text"}, "updated"},
		{"first level heading", Section{ID: "s_aaaa", Type: typeDocument, Heading: "Terms", Body: "# Terms\n\nText"}, "body"},
		{"fourth level heading", Section{ID: "s_aaaa", Type: typeDocument, Heading: "Terms", Body: "#### Small\n\nText"}, "body"},
		{"too long", Section{ID: "s_aaaa", Type: typeDocument, Heading: "Terms", Body: long}, "body"},
		{"heading in the title", Section{ID: "s_aaaa", Type: typeDocument, Heading: "[Terms](https://x.com)", Body: "Text"}, "heading"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bad := map[string]string{}
			out := checkSection(c.in, "p", bad)
			if c.field == "" {
				if len(bad) != 0 {
					t.Fatalf("refused: %v", bad)
				}
				if out.Updated != c.in.Updated || out.Body != c.in.Body {
					t.Fatalf("lost a field: %+v", out)
				}
				return
			}
			if bad["p."+c.field] == "" {
				t.Fatalf("want a refusal on %s, got %v", c.field, bad)
			}
		})
	}
	// Headings stay refused in a text section.
	bad := map[string]string{}
	checkSection(Section{ID: "s_aaaa", Type: typeText, Body: "## Part\n\nText"}, "p", bad)
	if bad["p.body"] == "" {
		t.Fatal("a text section must still refuse headings")
	}
	// The change list names the day.
	if line := sectionLine(Section{Type: typeDocument, Heading: "Terms", Updated: "2026-11-16"}); !strings.Contains(line, "updated 2026-11-16") {
		t.Fatalf("change line: %s", line)
	}
}

func TestPersonSection(t *testing.T) {
	cases := []struct {
		name  string
		in    Section
		field string // "" when it passes
	}{
		{"name only", Section{ID: "s_aaaa", Type: typePerson, Heading: "Simran Dhindsa"}, ""},
		{"everything", Section{ID: "s_aaaa", Type: typePerson, Heading: "Harman Dhindsa", Eyebrow: "Partner", Body: "Looks after **the makers**.", AssetID: goodID, Alt: "Harman in the workshop", Focus: &Focus{X: 40, Y: 30}}, ""},
		{"long name", Section{ID: "s_aaaa", Type: typePerson, Heading: strings.Repeat("a", 81)}, "heading"},
		{"long role", Section{ID: "s_aaaa", Type: typePerson, Heading: "A", Eyebrow: strings.Repeat("r", 61)}, "eyebrow"},
		{"long words", Section{ID: "s_aaaa", Type: typePerson, Heading: "A", Body: strings.Repeat("w", 601)}, "body"},
		{"heading in the words", Section{ID: "s_aaaa", Type: typePerson, Heading: "A", Body: "## Me\n\nText"}, "body"},
		{"not a library photo", Section{ID: "s_aaaa", Type: typePerson, Heading: "A", AssetID: "https://x.example/me.jpg"}, "asset_id"},
		{"focus off the photo", Section{ID: "s_aaaa", Type: typePerson, Heading: "A", AssetID: goodID, Focus: &Focus{X: 120, Y: 30}}, "focus"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bad := map[string]string{}
			out := checkSection(c.in, "p", bad)
			if c.field == "" {
				if len(bad) != 0 {
					t.Fatalf("refused: %v", bad)
				}
				if out.Heading != c.in.Heading || out.Eyebrow != c.in.Eyebrow || out.Body != c.in.Body || out.AssetID != c.in.AssetID || out.Alt != c.in.Alt {
					t.Fatalf("lost a field: %+v", out)
				}
				return
			}
			if bad["p."+c.field] == "" {
				t.Fatalf("want a refusal on %s, got %v", c.field, bad)
			}
		})
	}
	// A person keeps no caption, and the portrait goes through the same photograph handling as a photo section.
	if out := checkSection(Section{ID: "s_aaaa", Type: typePerson, Heading: "A", Caption: "x"}, "p", map[string]string{}); out.Caption != "" {
		t.Errorf("caption kept: %q", out.Caption)
	}
	doc := PagesDoc{List: []Page{page("p_aaaa", "about", Section{ID: "s_aaaa", Type: typeText, Body: "x"}, Section{ID: "s_bbbb", Type: typePerson, Heading: "A", AssetID: goodID})}}
	if list := photos(&doc); len(list) != 1 || list[0].path != "pages.list.0.sections.1" {
		t.Fatalf("a person's portrait is not handled as a photograph: %+v", list)
	}
}

func TestPersonReadiness(t *testing.T) {
	ctx := context.Background()
	codes := func(s Section) []string {
		items, err := sectionItems(ctx, pages{}, []Section{s}, "the page \"About\"")
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range items {
			out = append(out, it.Code)
		}
		return out
	}
	if got := codes(Section{Type: typePerson}); len(got) != 1 || got[0] != "SECTION_FIELD_MISSING" {
		t.Errorf("no name: %v", got)
	}
	if got := codes(Section{Type: typePerson, Heading: "A"}); len(got) != 0 {
		t.Errorf("a person needs no portrait yet: %v", got)
	}
	if got := codes(Section{Type: typePerson, Heading: "A", AssetID: goodID}); len(got) != 1 || got[0] != "SECTION_ALT_MISSING" {
		t.Errorf("portrait without words: %v", got)
	}
}

func TestTilesWarnWhileNoCategoryIsOnTheStore(t *testing.T) {
	ctx := context.Background()
	tiles := []Section{{ID: "s_aaaa", Type: typeTiles}}
	none := fakePages()
	none.anyCollection = func(context.Context) (bool, error) { return false, nil }
	items, err := sectionItems(ctx, none, tiles, "the home page")
	if err != nil || len(items) != 1 || items[0].Code != "TILES_EMPTY" || items[0].Level != levelWarning {
		t.Fatalf("no category on the store: %+v %v", items, err)
	}
	if items, err := sectionItems(ctx, fakePages(), tiles, "the home page"); err != nil || len(items) != 0 {
		t.Errorf("a category on the store: %+v %v", items, err)
	}
}

// Step 15g: switching a signup's offers box on, or changing its words, shows as a change.
func TestSectionLineShowsTheOffersBox(t *testing.T) {
	off := sectionLine(Section{Type: typeSignup})
	on := sectionLine(Section{Type: typeSignup, Offers: true})
	worded := sectionLine(Section{Type: typeSignup, Offers: true, OffersLabel: "Offers too"})
	if off == on || on == worded || !strings.Contains(worded, "asks for offers Offers too") {
		t.Errorf("lines: %q, %q, %q", off, on, worded)
	}
}
