package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// CreateProductInput is a new draft product.
type CreateProductInput struct {
	Name       string
	SKUPrefix  string
	SubBrandID string
}

// CreateProduct makes a draft with a web address made from its name.
func (s *Service) CreateProduct(ctx context.Context, actor Actor, in CreateProductInput) (*Product, error) {
	bad := map[string]string{}
	name, ok := CleanText(in.Name, false)
	switch {
	case !ok:
		bad["name"] = "Remove the special characters."
	case name == "" || tooLong(name, 200):
		bad["name"] = "Enter a name of 1 to 200 characters."
	}
	prefix := strings.ToUpper(strings.TrimSpace(in.SKUPrefix))
	if prefix != "" && !ValidSKUPrefix(prefix) {
		bad["sku_prefix"] = "Use 2 to 20 capital letters, numbers or hyphens, for example NRV-HAT."
	}
	subBrand := strings.TrimSpace(in.SubBrandID)
	if subBrand != "" && !auth.IsUUID(subBrand) {
		bad["sub_brand_id"] = "Choose a sub brand from the list."
	}
	if len(bad) > 0 {
		return nil, fieldsProblem(bad)
	}

	var id string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if subBrand != "" {
			if _, err := q.ShareSubBrand(ctx, subBrand); err != nil {
				if noRows(err) {
					return fieldProblem("sub_brand_id", "That sub brand does not exist.")
				}
				return err
			}
		}
		slugs := productSlugs(q)
		if err := slugs.lock(ctx, q); err != nil {
			return err
		}
		slug, err := slugs.unique(ctx, MakeSlug(name))
		if err != nil {
			return err
		}
		id, err = q.InsertProduct(ctx, dbq.InsertProductParams{Name: name, Slug: slug, SkuPrefix: nilIfEmpty(prefix), SubBrandID: nilIfEmpty(subBrand)})
		if err != nil {
			return fmt.Errorf("create product: %w", err)
		}
		return record(ctx, q, actor, audit.ActionProductCreated, audit.EntityProduct, id, nil,
			map[string]any{"name": name, "slug": slug, "sku_prefix": prefix, "sub_brand_id": subBrand})
	})
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Product created by %s: %s", actor.Name, name))
	return s.GetProduct(ctx, id)
}

// GetProduct reads the full picture of a product, in the trash or not. A live product with a working copy is
// shown merged, so the editor sees what it has edited.
func (s *Service) GetProduct(ctx context.Context, id string) (*Product, error) {
	return s.getProduct(ctx, id, true)
}

// getProduct is GetProduct; merge false shows the live row only, as the store sees it.
func (s *Service) getProduct(ctx context.Context, id string, merge bool) (*Product, error) {
	if !auth.IsUUID(id) {
		return nil, notFound("product")
	}
	row, err := s.q.GetProduct(ctx, id)
	if noRows(err) {
		return nil, notFound("product")
	}
	if err != nil {
		return nil, fmt.Errorf("read product: %w", err)
	}
	var wc workCopy
	has := false
	if merge {
		if wc, has, err = s.loadWorkCopy(ctx, entityProduct, id); err != nil {
			return nil, err
		}
	}
	shown := row
	if has {
		shown = rowWithEdit(row, mergeEdit(editFromRow(row), wc))
	}
	p := productView(shown)
	p.PublishedVersion, p.PublishedAt, p.ArchivedAt = int(row.PublishedVersion), utc(row.PublishedAt), utc(row.ArchivedAt)
	p.HasUnpublished = has && wc.hasContent() && row.Status == publish.Active
	p.CanPublish, p.Restorable = permissionsFor(ctx, row.Status, row.DeletedAt != nil, row.PublishedVersion > 0)
	if shown.SubBrandID != nil {
		name, err := s.q.GetProductSubBrandName(ctx, *shown.SubBrandID)
		if err != nil {
			return nil, fmt.Errorf("read sub brand: %w", err)
		}
		p.SubBrand = &SubBrand{ID: *shown.SubBrandID, Name: name, DisplayName: displayName(name)}
	}
	if err := s.fillProduct(ctx, p, wc); err != nil {
		return nil, err
	}
	if p.Pairs, err = s.pairPicks(ctx, listOf(shown.Pairs)); err != nil {
		return nil, err
	}
	p.Readiness = Readiness(p)
	return p, nil
}

// permissionsFor says whether the signed in person may publish this thing and restore a version of it. Without
// a person on the context (a job, a test) both are false.
func permissionsFor(ctx context.Context, status string, deleted, hasVersions bool) (canPublish, restorable bool) {
	pr, ok := auth.FromContext(ctx)
	if !ok || deleted || status == publish.Archived {
		return false, false
	}
	return auth.Can(pr.Role, auth.PermPublishRun), hasVersions && auth.Can(pr.Role, auth.PermPublishRestore)
}

// fillProduct reads the parts that hang off a product: images, options, variants, collections, old addresses.
// A working copy that holds pictures replaces the live ones.
func (s *Service) fillProduct(ctx context.Context, p *Product, wc workCopy) error {
	if ids, ok := wc.strings(keyImages); ok {
		imgs, err := s.resolveImages(ctx, ids)
		if err != nil {
			return err
		}
		p.Images = imgs
	} else {
		imgs, err := s.q.ListProductImages(ctx, p.ID)
		if err != nil {
			return fmt.Errorf("read images: %w", err)
		}
		for _, i := range imgs {
			p.Images = append(p.Images, Image{
				AssetID: i.AssetID, Position: int(i.Position), AltText: i.AltText,
				URLOrig640: s.imageURL(i.Variants, 640), ThumbURL: s.imageURL(i.Variants, 320), SmallForGoogle: smallForGoogle(i.Variants),
			})
		}
	}
	rawLooks, ok := wc.looks()
	if !ok {
		var err error
		if rawLooks, err = liveLooks(ctx, s.q, p.ID); err != nil {
			return err
		}
	}
	looks, err := s.lookViews(ctx, rawLooks)
	if err != nil {
		return err
	}
	p.Lookbook.Looks = looks
	opts, err := s.q.ListProductOptions(ctx, p.ID)
	if err != nil {
		return fmt.Errorf("read options: %w", err)
	}
	for _, o := range opts {
		if o.Kind == "size" {
			p.Options.Sizes = append(p.Options.Sizes, o.Value)
		} else {
			p.Options.Colours = append(p.Options.Colours, o.Value)
		}
	}
	vs, err := s.variantViews(ctx, p.ID)
	if err != nil {
		return err
	}
	p.Variants = vs
	cols, err := s.q.ListProductCollections(ctx, p.ID)
	if err != nil {
		return fmt.Errorf("read collections: %w", err)
	}
	for _, c := range cols {
		p.Collections = append(p.Collections, NameRef{ID: c.ID, Name: c.Name})
		p.InStoreCategory = p.InStoreCategory || c.Status == publish.Active
	}
	hist, err := s.q.ListProductSlugHistory(ctx, p.ID)
	if err != nil {
		return fmt.Errorf("read old addresses: %w", err)
	}
	for _, h := range hist {
		p.SlugHistory = append(p.SlugHistory, SlugHistoryItem{OldSlug: h.OldSlug, CreatedAt: h.CreatedAt.UTC()})
	}
	return nil
}

func displayName(name string) string { return name + " by NORAVÉ" }

// productView maps the row to the API shape. Lists start empty so JSON shows [] and not null.
func productView(r dbq.CatalogProduct) *Product {
	p := &Product{
		ID: r.ID, Name: r.Name, Slug: r.Slug, Status: r.Status, Description: r.Description, SKUPrefix: deref(r.SkuPrefix),
		SubBrandID: r.SubBrandID, UsesSize: r.UsesSize, UsesColour: r.UsesColour, SellState: r.SellState, SEOTitle: deref(r.SeoTitle),
		SEODescription: deref(r.SeoDescription), HSNCode: deref(r.HsnCode), GSTRatePercent: percentOf(r.GstRateBp),
		GSTOverRatePercent: percentOf(r.GstOverRateBp), GSTBandLimitPaise: r.GstBandLimitPaise, AmazonASIN: deref(r.AmazonAsin),
		CountryOfOrigin: r.CountryOfOrigin, MakerKind: deref(r.MakerKind), MakerName: deref(r.MakerName), MakerAddress: deref(r.MakerAddress),
		NetQuantityCount: intOf(r.NetQuantityCount), NetQuantityUnit: deref(r.NetQuantityUnit), MadeKind: deref(r.MadeKind),
		CareName: deref(r.CareName), CarePhone: deref(r.CarePhone), CareEmail: deref(r.CareEmail), Version: int(r.Version),
		Details: detailsOf(r.Details), Questions: questionsOf(r.Questions), SizeChartID: r.SizeChartID, FitNote: r.FitNote, MadeFor: r.MadeFor,
		FirstPublishedAt: utc(r.FirstPublishedAt), CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: utc(r.DeletedAt),
		CanEdit: r.Status != publish.Archived && r.DeletedAt == nil,
		Images:  []Image{}, Lookbook: Lookbook{Enabled: r.LookbookEnabled, Looks: []Look{}},
		Options: Options{Sizes: []string{}, Colours: []string{}}, Variants: []Variant{},
		Collections: []NameRef{}, SlugHistory: []SlugHistoryItem{}, Readiness: []ReadinessItem{}, Pairs: []PairPick{},
	}
	if r.AmazonAsin != nil {
		u := AmazonURL(*r.AmazonAsin)
		p.AmazonURL = &u
	}
	if r.MadeOn.Valid {
		m := r.MadeOn.Time.Format("2006-01")
		p.MadeMonth = &m
	}
	return p
}

// Wear it with (U4) ------------------------------------------------------------------------------------------

// MaxPairs is how many pieces a product may name to wear with it (U4).
const MaxPairs = 4

// cleanPairs checks the Wear it with picks: at most four product ids, each once. That a pick is not the product
// itself and still exists is checked with the database (checkPairs).
func cleanPairs(in []string) ([]string, string) {
	if len(in) > MaxPairs {
		return nil, fmt.Sprintf("Pick at most %d pieces to wear with it.", MaxPairs)
	}
	out := make([]string, 0, len(in))
	for _, id := range in {
		id = strings.ToLower(strings.TrimSpace(id))
		if !auth.IsUUID(id) || slices.Contains(out, id) {
			return nil, "Pick each piece once, from the list."
		}
		out = append(out, id)
	}
	return out, ""
}

// listOf keeps a list as [] and never null, so a saved copy and an audit row compare equal.
func listOf(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// checkPairs refuses a Wear it with pick that is the product itself or no longer exists. A pick that is only a draft
// or archived is kept: the store leaves it out until it is live, and the editor says so.
func checkPairs(ctx context.Context, q *dbq.Queries, self string, ids []string) error {
	if slices.Contains(ids, self) {
		return fieldProblem("pairs", "A piece cannot be worn with itself. Pick another.")
	}
	if len(ids) == 0 {
		return nil
	}
	found, err := q.ListPairPicks(ctx, ids)
	if err != nil {
		return fmt.Errorf("read the wear it with picks: %w", err)
	}
	if len(found) != len(ids) {
		return fieldProblem("pairs", "One of the picked pieces was deleted. Pick again.")
	}
	return nil
}

// PairPick is one Wear it with pick as the editor shows it: a deleted pick is already left out.
type PairPick struct {
	ProductID string  `json:"product_id"`
	Name      string  `json:"name"`
	Slug      string  `json:"slug"`
	Status    string  `json:"status"`
	ImageURL  *string `json:"image_url"`
	OnStore   bool    `json:"on_store"` // live, so the store shows it
}

// pairPicks reads the picks in the chosen order, leaving out any deleted since.
func (s *Service) pairPicks(ctx context.Context, ids []string) ([]PairPick, error) {
	out := []PairPick{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.ListPairPicks(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read the wear it with picks: %w", err)
	}
	by := make(map[string]dbq.ListPairPicksRow, len(rows))
	for _, r := range rows {
		by[r.ID] = r
	}
	for _, id := range ids {
		if r, ok := by[id]; ok {
			out = append(out, PairPick{ProductID: r.ID, Name: r.Name, Slug: r.Slug, Status: r.Status,
				ImageURL: s.imageURLPtr(r.ImageVariants, 320), OnStore: r.Status == publish.Active})
		}
	}
	return out, nil
}
