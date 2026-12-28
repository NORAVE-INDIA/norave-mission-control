package catalog

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// Sorts the products list accepts.
const (
	SortUpdated  = "updated"
	SortName     = "name"
	SortNameDesc = "name_desc"
	SortCreated  = "created"
	SortStock    = "stock"
)

// ProductListQuery is a page of products. The handler has already checked every value.
type ProductListQuery struct {
	Page, Size int
	Q          string
	Status     string // "" or draft, active, archived
	Stock      string // "" or ok, low, none
	SubBrand   string
	Collection string
	NoCategory bool   // in no category the team sees (collection=none)
	For        string // "" or men, women (each with everyone's pieces), everyone (only the pieces on both sides)
	Trash      bool
	Sort       string
}

// likeEscape makes text safe inside an ILIKE pattern.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ListProducts returns one page of products with their variant totals.
func (s *Service) ListProducts(ctx context.Context, q ProductListQuery) (ProductList, error) {
	params := dbq.ListProductsParams{
		Trashed: q.Trash, Status: nilIfEmpty(q.Status), Stock: nilIfEmpty(q.Stock), SubBrand: nilIfEmpty(q.SubBrand),
		Collection: nilIfEmpty(q.Collection), NoCategory: q.NoCategory, MadeFor: nilIfEmpty(q.For), Sort: q.Sort, At: s.now(),
		PageSize: int32(q.Size), PageOffset: int32((q.Page - 1) * q.Size), //nolint:gosec // bounded by the handler
	}
	if t := strings.TrimSpace(q.Q); t != "" {
		e := likeEscape(t)
		params.Q = &e
	}
	rows, err := s.q.ListProducts(ctx, params)
	if err != nil {
		return ProductList{}, fmt.Errorf("list products: %w", err)
	}
	out := ProductList{Items: make([]ProductSummary, 0, len(rows)), Page: q.Page, Size: q.Size}
	var activeIDs []string
	for _, r := range rows {
		out.Total = r.TotalRows
		out.Items = append(out.Items, s.summaryOf(r))
		if r.Status == publish.Active {
			activeIDs = append(activeIDs, r.ID)
		}
	}
	if len(activeIDs) > 0 {
		with, err := s.q.EntitiesWithDraft(ctx, dbq.EntitiesWithDraftParams{Entity: entityProduct, Ids: activeIDs})
		if err != nil {
			return ProductList{}, fmt.Errorf("list working copies: %w", err)
		}
		for i := range out.Items {
			out.Items[i].HasUnpublished = slices.Contains(with, out.Items[i].ID)
		}
	}
	if len(rows) == 0 && q.Page > 1 {
		// A page past the end: ask for the first row only, to learn how many products match.
		params.PageSize, params.PageOffset = 1, 0
		first, err := s.q.ListProducts(ctx, params)
		if err != nil {
			return ProductList{}, fmt.Errorf("count products: %w", err)
		}
		if len(first) > 0 {
			out.Total = first[0].TotalRows
		}
	}
	return out, nil
}

func (s *Service) summaryOf(r dbq.ListProductsRow) ProductSummary {
	sum := ProductSummary{
		ID: r.ID, Name: r.Name, Slug: r.Slug, Status: r.Status, SubBrandName: r.SubBrandName,
		ImageURL: s.imageURLPtr(r.ImageVariants, 320), VariantCount: int(r.VariantCount), OnSale: r.OnSale,
		AvailableTotal: int(r.AvailableTotal), StockState: r.StockState, Categories: r.CategoryNames, SellState: r.SellState, MadeFor: r.MadeFor, UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: utc(r.DeletedAt),
	}
	// A price is above zero, so zero means no variant has a price yet.
	if r.PriceMin > 0 {
		lo, hi := r.PriceMin, r.PriceMax
		sum.PriceMinPaise, sum.PriceMaxPaise = &lo, &hi
	}
	return sum
}
