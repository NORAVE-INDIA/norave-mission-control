package site

import (
	"context"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func noThumb([]byte) *string { return nil }

func hrefs(ts []LinkTarget) map[string]LinkTarget {
	out := map[string]LinkTarget{}
	for _, t := range ts {
		out[t.Href] = t
	}
	return out
}

// Every page the picker offers passes the same check publishing runs, so a picked link is never refused.
func TestLinkTargetsAreAllLive(t *testing.T) {
	payload := map[string]any{
		"contact": map[string]any{"email": "care@example.invalid"},
		"pages": map[string]any{"list": []any{
			map[string]any{"slug": "our-story", "title": "Our story", "sections": []any{}},
			map[string]any{"slug": "old-sale", "title": "Old sale", "hidden": true, "sections": []any{}},
		}},
	}
	cols := []dbq.LinkCollectionsRow{{Slug: "belts", Name: "Belts"}}
	prods := []dbq.LinkProductsRow{{Slug: "black-croc-leather-belt", Name: "Black Croc Leather Belt"}}
	got := linkTargets(payload, cols, prods, noThumb)

	doc := pagesOf(payload)
	p := pages{
		contact:       contactOf(payload).hasPage(),
		slugs:         liveSlugs(doc),
		product:       func(_ context.Context, slug string) (bool, error) { return slug == "black-croc-leather-belt", nil },
		collection:    func(_ context.Context, slug string) (bool, error) { return slug == "belts", nil },
		anyCollection: func(context.Context) (bool, error) { return true, nil },
	}
	for _, target := range got {
		live, err := p.live(context.Background(), target.Href)
		if err != nil || !live {
			t.Errorf("%s (%s) is offered but publishing would refuse it", target.Label, target.Href)
		}
	}

	by := hrefs(got)
	for href, kind := range map[string]string{"/": "page", "/shop": "page", "/collections": "page", "/contact": "page", "/pages/our-story": "content", "/collections/belts": "category", "/products/black-croc-leather-belt": "product"} {
		if by[href].Kind != kind {
			t.Errorf("%s: kind %q, want %q", href, by[href].Kind, kind)
		}
	}
	if _, ok := by["/pages/old-sale"]; ok {
		t.Error("a hidden page is offered")
	}
	if by["/products/black-croc-leather-belt"].Label != "Black Croc Leather Belt" {
		t.Errorf("product label %q", by["/products/black-croc-leather-belt"].Label)
	}
}

// With no category on the store and no contact details, those two pages are not offered.
func TestLinkTargetsLeaveOutPagesThatAreNotThere(t *testing.T) {
	by := hrefs(linkTargets(map[string]any{}, nil, nil, noThumb))
	for _, href := range []string{"/collections", "/contact"} {
		if _, ok := by[href]; ok {
			t.Errorf("%s is offered but is not on the store", href)
		}
	}
	for _, href := range []string{"/", "/shop", "/search", "/track", "/lookbook"} {
		if _, ok := by[href]; !ok {
			t.Errorf("%s is missing", href)
		}
	}
}

// The production footer of 18 Dec 2026: a link to a product that left the store after the footer was published. Only
// the broken link comes back, not the live ones or the other readiness notes of the site.
func TestLinkProblemsKeepsOnlyBrokenLinks(t *testing.T) {
	payload := map[string]any{
		"nav":          []any{map[string]any{"label": "Shop", "href": "/shop"}},
		"announcement": map[string]any{"text": "New belts", "href": "/products/black-croc-leather-belt"},
		"footer": map[string]any{"columns": []any{map[string]any{"title": "Shop", "links": []any{
			map[string]any{"label": "Belt and wallet gift set", "href": "/products/belt-and-wallet-gift-set"},
			map[string]any{"label": "Waits switched off", "href": "/products/not-made-yet", "hidden": true},
		}}}},
	}
	p := pagesFor(nil, payload)
	p.product = func(_ context.Context, slug string) (bool, error) { return slug == "black-croc-leather-belt", nil }
	p.collection = func(context.Context, string) (bool, error) { return false, nil }
	p.anyCollection = func(context.Context) (bool, error) { return false, nil }
	got, err := linkProblems(context.Background(), p, payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Code != "FOOTER_LINK_MISSING" || got[0].Section != "footer" {
		t.Fatalf("got %+v, want only the gift set footer link", got)
	}
}
