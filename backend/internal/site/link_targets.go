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
// Contact only when it has details), then the content pages that are not hidden, the categories, then the products.
func linkTargets(payload map[string]any, cols []dbq.LinkCollectionsRow, prods []dbq.LinkProductsRow, thumb func([]byte) *string) []LinkTarget {
	out := []LinkTarget{{Kind: "page", Label: "Home", Href: "/"}, {Kind: "page", Label: "Shop", Href: "/shop"}}
	if len(cols) > 0 {
		out = append(out, LinkTarget{Kind: "page", Label: "All categories", Href: "/collections"})
	}
	out = append(out, LinkTarget{Kind: "page", Label: "Search", Href: "/search"}, LinkTarget{Kind: "page", Label: "Track your order", Href: "/track"})
	if contactOf(payload).hasPage() {
		out = append(out, LinkTarget{Kind: "page", Label: "Contact", Href: "/contact"})
	}
	for _, p := range pagesOf(payload).List {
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
