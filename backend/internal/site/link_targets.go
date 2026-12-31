package site

import (
	"context"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// LinkTarget is one store page a link can lead to, as the link picker shows it: what kind of page, its name, its
// address on the store and a small photo when it has one.
type LinkTarget struct {
	Kind  string  `json:"kind"` // page (a fixed store page), content (a page made in Pages), category or product
	Label string  `json:"label"`
	Href  string  `json:"href"`
	Thumb *string `json:"thumb_url"`
}

// linkThumbWidth is the photo width the picker asks for: a small square beside the name.
const linkThumbWidth = 160

// LinkTargets lists every store page a menu, footer, announcement or campaign link can lead to right now, by the same
// rules publishing checks links with (pages.live): the fixed pages, the content pages of the working draft that are
// not hidden, and the categories and products on the store. A person picks from it instead of typing an address.
func (s *Service) LinkTargets(ctx context.Context) ([]LinkTarget, error) {
	doc, err := s.shownDoc(ctx)
	if err != nil {
		return nil, err
	}
	cols, err := s.q.LinkCollections(ctx)
	if err != nil {
		return nil, err
	}
	prods, err := s.q.LinkProducts(ctx)
	if err != nil {
		return nil, err
	}
	return linkTargets(doc.payload, cols, prods, s.linkThumb), nil
}

// linkTargets puts the list together: the fixed pages first (All categories only when a category is on the store,
// Contact only when it has details, the Journal only with a story), then the content pages that are not hidden, the categories, then the products.
func linkTargets(payload map[string]any, cols []dbq.LinkCollectionsRow, prods []dbq.LinkProductsRow, thumb func([]byte) *string) []LinkTarget {
	out := []LinkTarget{{Kind: "page", Label: "Home", Href: "/"}, {Kind: "page", Label: "Shop", Href: "/shop"}}
	if len(cols) > 0 {
		out = append(out, LinkTarget{Kind: "page", Label: "All categories", Href: "/collections"})
	}
	out = append(out, LinkTarget{Kind: "page", Label: "Search", Href: "/search"}, LinkTarget{Kind: "page", Label: "Track your order", Href: "/track"})
	if contactOf(payload).hasPage() {
		out = append(out, LinkTarget{Kind: "page", Label: "Contact", Href: "/contact"})
	}
	doc := pagesOf(payload)
	if journalLive(payload, doc) {
		out = append(out, LinkTarget{Kind: "page", Label: "Journal", Href: "/journal"})
	}
	out = append(out, LinkTarget{Kind: "page", Label: "Men, Lookbook", Href: "/lookbook"})
	if womenOf(payload).State == womenEveryone {
		out = append(out, LinkTarget{Kind: "page", Label: "Women", Href: "/women"}, LinkTarget{Kind: "page", Label: "Women, shop", Href: "/women/shop"},
			LinkTarget{Kind: "page", Label: "Women, Lookbook", Href: "/women/lookbook"})
		if hasStories(doc, catalog.SideWomen) {
			out = append(out, LinkTarget{Kind: "page", Label: "Women, Journal", Href: "/women/journal"})
		}
	}
	for _, p := range doc.List {
		if p.Hidden || p.Slug == "" {
			continue
		}
		label := p.Title
		if label == "" {
			label = p.Slug
		}
		out = append(out, LinkTarget{Kind: "content", Label: label, Href: "/pages/" + p.Slug})
	}
	for _, c := range cols {
		out = append(out, LinkTarget{Kind: "category", Label: c.Name, Href: "/collections/" + c.Slug, Thumb: thumb(c.ThumbVariants)})
	}
	for _, p := range prods {
		out = append(out, LinkTarget{Kind: "product", Label: p.Name, Href: "/products/" + p.Slug, Thumb: thumb(p.ThumbVariants)})
	}
	return out
}

func (s *Service) linkThumb(raw []byte) *string {
	if u := catalog.ImageURL(s.mediaBase, raw, linkThumbWidth); u != "" {
		return &u
	}
	return nil
}

// shownDoc is the site as the editor shows it: the working draft when there is one, else the published site, else
// an empty one.
func (s *Service) shownDoc(ctx context.Context) (document, error) {
	draft, hasDraft, err := s.draft(ctx)
	if err != nil || hasDraft {
		return draft, err
	}
	pub, hasPub, err := s.published(ctx)
	if err != nil || hasPub {
		return pub, err
	}
	return document{payload: map[string]any{}, meta: map[string]any{}}, nil
}

// brokenCodes are the readiness items that mean a link leads to a page that is not on the store.
var brokenCodes = map[string]bool{
	"TEXT_LINK_MISSING": true, "FOOTER_LINK_MISSING": true, "ANNOUNCEMENT_LINK_MISSING": true, "NAV_LINK_MISSING": true,
	"REDIRECT_LINK_MISSING": true, "FEATURED_PRODUCT_GONE": true, "SECTION_LINK_NOT_LIVE": true,
}

// LiveLinkProblems lists the links on the live site that lead to a page no longer on the store. Publishing refuses
// such a link, so these broke afterwards: a product hidden or deleted after the footer that links to it went out.
// The Blinking Dot reads it (news kind site_link_broken). Nothing published yet means nothing to report.
func LiveLinkProblems(ctx context.Context, q *dbq.Queries) ([]Item, error) {
	d, ok, err := loadDoc(q.GetPublishedSite(ctx))
	if err != nil || !ok {
		return nil, err
	}
	// shortcut: one small query per link on every news read; fine for a few dozen links and a small team, move it to a
	// worker job that stores the result if the site grows to hundreds of links.
	return linkProblems(ctx, pagesFor(q, d.payload), d.payload)
}

// pagesFor is how a payload's links are judged: its contact page and content pages, and the database for the rest.
func pagesFor(q *dbq.Queries, payload map[string]any) pages {
	c, doc := contactOf(payload), pagesOf(payload)
	return pages{q: q, contact: c.hasPage(), slugs: liveSlugs(doc), journal: journalLive(payload, doc),
		women: womenOf(payload).State == womenEveryone, womenJournal: hasStories(doc, catalog.SideWomen)}
}

// linkProblems runs the link checks of readinessOf over one site payload and keeps only the broken links.
func linkProblems(ctx context.Context, p pages, payload map[string]any) ([]Item, error) {
	f := footerOf(payload)
	doc := pagesOf(payload)
	out := []Item{}
	for _, part := range []func() ([]Item, error){
		func() ([]Item, error) { return textLinkReadiness(ctx, p, f.Note, "the footer note", "footer") },
		func() ([]Item, error) { return footerReadiness(ctx, p, f) },
		func() ([]Item, error) { return announcementReadiness(ctx, p, announcementOf(payload)) },
		func() ([]Item, error) { return navReadiness(ctx, p, navOf(payload)) },
		func() ([]Item, error) { return redirectsReadiness(ctx, p, redirectsOf(payload)) },
		func() ([]Item, error) { return pagesReadiness(ctx, p, doc, nil) },
	} {
		more, err := part()
		if err != nil {
			return nil, err
		}
		for _, it := range more {
			if brokenCodes[it.Code] {
				out = append(out, it)
			}
		}
	}
	return out, nil
}
