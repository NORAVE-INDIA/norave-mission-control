package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// MaxCollections is the most live collections a store can have.
const MaxCollections = 200

// ListCollections returns the live collections in display order (all of them, a store has few and the cap is
// 200) or one page of the trash, which can grow without limit.
func (s *Service) ListCollections(ctx context.Context, trash bool, q string, page, size int) (CollectionList, error) {
	var search *string
	if t := strings.TrimSpace(q); t != "" {
		e := likeEscape(t)
		search = &e
	}
	params := dbq.ListCollectionsParams{Trashed: trash, Q: search, PageSize: MaxCollections + 1}
	if trash {
		params.PageSize, params.PageOffset = int32(size), int32((page-1)*size) //nolint:gosec // bounded by the handler
	}
	rows, err := s.q.ListCollections(ctx, params)
	if err != nil {
		return CollectionList{}, fmt.Errorf("list collections: %w", err)
	}
	if !trash && len(rows) > MaxCollections {
		return CollectionList{}, problem(http.StatusUnprocessableEntity, "TOO_MANY_COLLECTIONS", "There are more than 200 collections. Delete some first.")
	}
	out := CollectionList{Items: make([]CollectionSummary, 0, len(rows)), Page: page, Size: size}
	if !trash {
		out.Page, out.Size = 1, MaxCollections
	}
	for _, r := range rows {
		out.Total = r.TotalRows
		out.Items = append(out.Items, CollectionSummary{
			ID: r.ID, Name: r.Name, Slug: r.Slug, Status: r.Status, Position: int(r.Position), ProductCount: int(r.ProductCount),
			CoverThumbURL: s.imageURLPtr(r.CoverVariants, 320), UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: utc(r.DeletedAt),
		})
	}
	if len(rows) == 0 && trash && page > 1 {
		// A page past the end: ask for the first row only, to learn how many collections match.
		params.PageSize, params.PageOffset = 1, 0
		first, err := s.q.ListCollections(ctx, params)
		if err != nil {
			return CollectionList{}, fmt.Errorf("count collections: %w", err)
		}
		if len(first) > 0 {
			out.Total = first[0].TotalRows
		}
	}
	return out, nil
}

// CreateCollection adds a draft collection at the end of the list.
func (s *Service) CreateCollection(ctx context.Context, actor Actor, rawName string) (*Collection, error) {
	name, ok := CleanText(rawName, false)
	if !ok || name == "" || tooLong(name, 100) {
		return nil, fieldProblem("name", "Enter a name of 1 to 100 characters.")
	}
	var id string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockCollectionList(ctx); err != nil {
			return err
		}
		if n, err := q.CountLiveCollections(ctx); err != nil {
			return err
		} else if n >= MaxCollections {
			return problem(http.StatusUnprocessableEntity, "TOO_MANY_COLLECTIONS", "There are already 200 collections. Delete some first.")
		}
		slugs := collectionSlugs(q)
		if err := slugs.lock(ctx, q); err != nil {
			return err
		}
		slug, err := slugs.unique(ctx, MakeSlug(name))
		if err != nil {
			return err
		}
		pos, err := q.NextCollectionPosition(ctx)
		if err != nil {
			return err
		}
		id, err = q.InsertCollection(ctx, dbq.InsertCollectionParams{Name: name, Slug: slug, Position: pos})
		if err != nil {
			return fmt.Errorf("create collection: %w", err)
		}
		return record(ctx, q, actor, audit.ActionCollectionCreated, audit.EntityCollection, id, nil, map[string]any{"name": name, "slug": slug})
	})
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Collection created by %s: %s", actor.Name, name))
	return s.GetCollection(ctx, id)
}

// GetCollection reads the full picture of a collection, in the trash or not.
func (s *Service) GetCollection(ctx context.Context, id string) (*Collection, error) {
	if !auth.IsUUID(id) {
		return nil, notFound("collection")
	}
	r, err := s.q.GetCollection(ctx, id)
	if noRows(err) {
		return nil, notFound("collection")
	}
	if err != nil {
		return nil, fmt.Errorf("read collection: %w", err)
	}
	c := &Collection{
		ID: r.ID, Name: r.Name, Slug: r.Slug, Status: r.Status, Description: r.Description, Position: int(r.Position),
		SEOTitle: deref(r.SeoTitle), SEODescription: deref(r.SeoDescription), Version: int(r.Version),
		FirstPublishedAt: utc(r.FirstPublishedAt), CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: utc(r.DeletedAt),
		CanEdit: r.Status == "draft" && r.DeletedAt == nil, Products: []CollectionProduct{}, SlugHistory: []SlugHistoryItem{},
	}
	if r.CoverAssetID != nil {
		a, err := s.q.GetCoverAsset(ctx, *r.CoverAssetID)
		if err != nil {
			return nil, fmt.Errorf("read cover: %w", err)
		}
		c.Cover = &CollectionCover{AssetID: a.ID, AltText: a.AltText, URL: s.imageURL(a.Variants, 960), ThumbURL: s.imageURL(a.Variants, 320)}
	}
	prods, err := s.q.ListCollectionProducts(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read collection products: %w", err)
	}
	for _, p := range prods {
		c.Products = append(c.Products, CollectionProduct{
			ID: p.ID, Name: p.Name, Slug: p.Slug, ImageURL: s.imageURLPtr(p.ImageVariants, 320), StockState: p.StockState, Position: int(p.Position),
		})
	}
	hist, err := s.q.ListCollectionSlugHistory(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read old addresses: %w", err)
	}
	for _, h := range hist {
		c.SlugHistory = append(c.SlugHistory, SlugHistoryItem{OldSlug: h.OldSlug, CreatedAt: h.CreatedAt.UTC()})
	}
	return c, nil
}

// CollectionPatch is the body of PATCH /collections/{id}. Every key except version is optional, and a null
// cover_asset_id clears the cover.
type CollectionPatch struct {
	Version        int           `json:"version" validate:"required,min=1"`
	Name           Field[string] `json:"name"`
	Slug           Field[string] `json:"slug"`
	Description    Field[string] `json:"description"`
	SEOTitle       Field[string] `json:"seo_title"`
	SEODescription Field[string] `json:"seo_description"`
	CoverAssetID   Field[string] `json:"cover_asset_id"`
}

// collectionEdit is the working copy of a collection's editable fields.
type collectionEdit struct{ Name, Slug, Description, SEOTitle, SEODescription, CoverAssetID string }

var collectionRules = []textRule[CollectionPatch, collectionEdit]{
	{key: "name", sent: func(p *CollectionPatch) Field[string] { return p.Name }, dst: func(e *collectionEdit) *string { return &e.Name }, max: 100, required: true},
	{key: "slug", sent: func(p *CollectionPatch) Field[string] { return p.Slug }, dst: func(e *collectionEdit) *string { return &e.Slug }, max: MaxSlugLen, required: true,
		check: func(v string, _ time.Time) (string, string) {
			if !ValidSlug(v) {
				return "", "Use lower case letters, numbers and single hyphens."
			}
			return v, ""
		}},
	{key: "description", sent: func(p *CollectionPatch) Field[string] { return p.Description }, dst: func(e *collectionEdit) *string { return &e.Description }, max: 2000, multiline: true},
	{key: "seo_title", sent: func(p *CollectionPatch) Field[string] { return p.SEOTitle }, dst: func(e *collectionEdit) *string { return &e.SEOTitle }, max: 70},
	{key: "seo_description", sent: func(p *CollectionPatch) Field[string] { return p.SEODescription }, dst: func(e *collectionEdit) *string { return &e.SEODescription }, max: 160},
}

// lockDraftCollection locks a collection row. One in the trash or missing is not found, and one that is not a
// draft cannot be changed in S5a.
func lockDraftCollection(ctx context.Context, q *dbq.Queries, id string) (dbq.CatalogCollection, error) {
	if !auth.IsUUID(id) {
		return dbq.CatalogCollection{}, notFound("collection")
	}
	c, err := q.LockCollection(ctx, id)
	if noRows(err) || (err == nil && c.DeletedAt != nil) {
		return dbq.CatalogCollection{}, notFound("collection")
	}
	if err != nil {
		return dbq.CatalogCollection{}, err
	}
	if c.Status != "draft" {
		return dbq.CatalogCollection{}, notDraft()
	}
	return c, nil
}

func coverUsage(id, assetID, name string) media.Usage {
	return media.Usage{AssetID: assetID, Entity: audit.EntityCollection, EntityID: id, Field: "cover_image", Label: "Collection: " + name + ", cover image"}
}

// UpdateCollection saves the fields in the patch under the same version rule as products.
func (s *Service) UpdateCollection(ctx context.Context, actor Actor, id string, patch CollectionPatch) (*Collection, error) {
	changed := false
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockDraftCollection(ctx, q, id)
		if err != nil {
			return err
		}
		if int32(patch.Version) != row.Version { //nolint:gosec // version is small
			return stale(row.Version)
		}
		before := collectionEdit{row.Name, row.Slug, row.Description, deref(row.SeoTitle), deref(row.SeoDescription), deref(row.CoverAssetID)}
		edit := before
		bad := applyTexts(collectionRules, &patch, &edit, s.now())
		if patch.CoverAssetID.Set {
			edit.CoverAssetID = ""
			if v := patch.CoverAssetID.Value; v != nil {
				if !auth.IsUUID(*v) {
					bad["cover_asset_id"] = "Choose an image from the library."
				} else {
					edit.CoverAssetID = *v
				}
			}
		}
		if len(bad) > 0 {
			return fieldsProblem(bad)
		}
		b, a := diffCollection(before, edit)
		if len(a) == 0 {
			// Nothing changed: no new version, no new updated time, no audit row.
			return nil
		}
		changed = true
		if edit.Slug != before.Slug {
			if err := moveCollectionSlug(ctx, q, row, edit.Slug); err != nil {
				return err
			}
		}
		if err := swapCover(ctx, q, id, before, edit); err != nil {
			return err
		}
		err = q.UpdateCollection(ctx, dbq.UpdateCollectionParams{
			ID: id, Name: edit.Name, Slug: edit.Slug, Description: edit.Description, CoverAssetID: nilIfEmpty(edit.CoverAssetID),
			SeoTitle: nilIfEmpty(edit.SEOTitle), SeoDescription: nilIfEmpty(edit.SEODescription),
		})
		if err != nil {
			return fmt.Errorf("update collection: %w", err)
		}
		b["name"], a["name"] = before.Name, edit.Name
		return record(ctx, q, actor, audit.ActionCollectionUpdated, audit.EntityCollection, id, b, a)
	})
	if err != nil {
		return nil, err
	}
	if changed {
		slog.InfoContext(ctx, fmt.Sprintf("Collection saved by %s: %s", actor.Name, id))
	}
	return s.GetCollection(ctx, id)
}

// swapCover keeps the media usage of the cover in step with a change of cover or name.
func swapCover(ctx context.Context, q *dbq.Queries, id string, before, edit collectionEdit) error {
	if before.CoverAssetID != "" && (edit.CoverAssetID != before.CoverAssetID) {
		if err := media.Unuse(ctx, q, coverUsage(id, before.CoverAssetID, before.Name)); err != nil {
			return err
		}
	}
	switch {
	case edit.CoverAssetID != "" && edit.CoverAssetID != before.CoverAssetID:
		if err := media.Use(ctx, q, coverUsage(id, edit.CoverAssetID, edit.Name)); err != nil {
			return mediaProblem(err, edit.CoverAssetID)
		}
	case edit.CoverAssetID != "" && edit.Name != before.Name:
		u := coverUsage(id, edit.CoverAssetID, edit.Name)
		return q.RelabelMediaUsage(ctx, dbq.RelabelMediaUsageParams{AssetID: u.AssetID, Entity: u.Entity, EntityID: u.EntityID, Field: u.Field, Label: u.Label})
	}
	return nil
}

func diffCollection(before, after collectionEdit) (b, a map[string]any) {
	b, a = map[string]any{}, map[string]any{}
	for _, f := range []struct {
		key      string
		old, now string
	}{
		{"name", before.Name, after.Name}, {"slug", before.Slug, after.Slug}, {"description", before.Description, after.Description},
		{"seo_title", before.SEOTitle, after.SEOTitle}, {"seo_description", before.SEODescription, after.SEODescription},
		{"cover_asset_id", before.CoverAssetID, after.CoverAssetID},
	} {
		if f.old != f.now {
			b[f.key], a[f.key] = f.old, f.now
		}
	}
	return b, a
}

// moveCollectionSlug claims a new web address, keeping the old one for redirects once the collection was published.
func moveCollectionSlug(ctx context.Context, q *dbq.Queries, row dbq.CatalogCollection, slug string) error {
	slugs := collectionSlugs(q)
	if err := slugs.lock(ctx, q); err != nil {
		return err
	}
	if ok, err := slugs.free(ctx, slug, row.ID); err != nil {
		return err
	} else if !ok {
		return slugTaken()
	}
	if row.FirstPublishedAt != nil {
		if err := q.InsertCollectionSlugHistory(ctx, dbq.InsertCollectionSlugHistoryParams{OldSlug: row.Slug, CollectionID: row.ID}); err != nil {
			return err
		}
	}
	return q.DeleteCollectionSlugHistory(ctx, dbq.DeleteCollectionSlugHistoryParams{OldSlug: slug, CollectionID: row.ID})
}

// SetCollectionProducts replaces the products of a collection. The order is the display order. It takes the
// collection row lock, last write wins, and never changes the version.
func (s *Service) SetCollectionProducts(ctx context.Context, actor Actor, id string, ids []string) (*Collection, error) {
	if len(ids) > maxCollectionSize {
		return nil, fieldProblem("product_ids", fmt.Sprintf("A collection holds at most %d products.", maxCollectionSize))
	}
	seen := map[string]bool{}
	for _, p := range ids {
		if !auth.IsUUID(p) || seen[p] {
			return nil, fieldProblem("product_ids", "Send each product once, by its id.")
		}
		seen[p] = true
	}
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		col, err := lockDraftCollection(ctx, q, id)
		if err != nil {
			return err
		}
		usable, err := q.UsableProductIDs(ctx, ids)
		if err != nil {
			return err
		}
		if !sameSet(usable, ids) {
			return unprocessable("PRODUCT_UNUSABLE", "product_ids", "One of the products is deleted or does not exist.")
		}
		old, err := q.CollectionProductIDs(ctx, id)
		if err != nil {
			return err
		}
		if err := q.DeleteCollectionProducts(ctx, id); err != nil {
			return err
		}
		for i, p := range ids {
			if err := q.InsertCollectionProduct(ctx, dbq.InsertCollectionProductParams{CollectionID: id, ProductID: p, Position: int32(i)}); err != nil { //nolint:gosec // at most 500
				return err
			}
		}
		if err := q.TouchCollection(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionCollectionProducts, audit.EntityCollection, id,
			map[string]any{"name": col.Name, "product_ids": old}, map[string]any{"name": col.Name, "product_ids": ids})
	})
	if err != nil {
		return nil, err
	}
	return s.GetCollection(ctx, id)
}

// ReorderCollections sets the display order of every live collection. ids must be all of them.
func (s *Service) ReorderCollections(ctx context.Context, actor Actor, ids []string) error {
	return s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockCollectionList(ctx); err != nil {
			return err
		}
		current, err := q.LiveCollectionIDs(ctx)
		if err != nil {
			return err
		}
		if !sameSet(current, ids) {
			return problem(http.StatusConflict, "STALE_ORDER", "The list changed. Reload and try again.")
		}
		for i, id := range ids {
			if err := q.SetCollectionPosition(ctx, dbq.SetCollectionPositionParams{ID: id, Position: int32(i)}); err != nil { //nolint:gosec // at most 200
				return err
			}
		}
		return record(ctx, q, actor, audit.ActionCollectionReordered, audit.EntityCollection, "", map[string]any{"name": "Collection order", "order": current}, map[string]any{"name": "Collection order", "order": ids})
	})
}

// DeleteCollection moves a draft collection to the trash and frees its cover. Its products stay linked, so a
// restore brings the list back.
func (s *Service) DeleteCollection(ctx context.Context, actor Actor, id string) error {
	return s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockDraftCollection(ctx, q, id)
		if err != nil {
			return err
		}
		if row.CoverAssetID != nil {
			if err := media.Unuse(ctx, q, coverUsage(id, *row.CoverAssetID, row.Name)); err != nil {
				return err
			}
		}
		if err := q.SoftDeleteCollection(ctx, dbq.SoftDeleteCollectionParams{ID: id, By: nilIfEmpty(actor.ID)}); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionCollectionDeleted, audit.EntityCollection, id, map[string]any{"name": row.Name, "slug": row.Slug}, nil)
	})
}

// RestoreCollection brings a collection back from the trash, at the end of the list.
func (s *Service) RestoreCollection(ctx context.Context, actor Actor, id string, in RestoreInput) (*Collection, error) {
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if !auth.IsUUID(id) {
			return notFound("collection in the trash")
		}
		row, err := q.LockCollection(ctx, id)
		if noRows(err) || (err == nil && row.DeletedAt == nil) {
			return notFound("collection in the trash")
		}
		if err != nil {
			return err
		}
		slug := row.Slug
		if in.Slug != "" {
			if !ValidSlug(in.Slug) {
				return fieldProblem("slug", "Use lower case letters, numbers and single hyphens.")
			}
			slug = in.Slug
		}
		if err := q.LockCollectionList(ctx); err != nil {
			return err
		}
		if n, err := q.CountLiveCollections(ctx); err != nil {
			return err
		} else if n >= MaxCollections {
			return problem(http.StatusUnprocessableEntity, "TOO_MANY_COLLECTIONS", "There are already 200 collections. Delete some first.")
		}
		if slug != row.Slug {
			if err := moveCollectionSlug(ctx, q, row, slug); err != nil {
				return err
			}
		} else if err := ensureCollectionSlug(ctx, q, id, slug); err != nil {
			return err
		}
		pos, err := q.NextCollectionPosition(ctx)
		if err != nil {
			return err
		}
		if err := q.RestoreCollection(ctx, dbq.RestoreCollectionParams{ID: id, Slug: slug, Position: pos}); err != nil {
			return err
		}
		if row.CoverAssetID != nil {
			if err := media.Use(ctx, q, coverUsage(id, *row.CoverAssetID, row.Name)); errors.Is(err, media.ErrNotUsable) {
				err = q.ClearCollectionCover(ctx, id)
				if err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
		}
		return record(ctx, q, actor, audit.ActionCollectionRestored, audit.EntityCollection, id, nil, map[string]any{"name": row.Name, "slug": slug})
	})
	if err != nil {
		return nil, err
	}
	return s.GetCollection(ctx, id)
}

// ensureCollectionSlug checks that the old address of a restored collection is still free.
func ensureCollectionSlug(ctx context.Context, q *dbq.Queries, id, slug string) error {
	slugs := collectionSlugs(q)
	if err := slugs.lock(ctx, q); err != nil {
		return err
	}
	ok, err := slugs.free(ctx, slug, id)
	if err != nil {
		return err
	}
	if !ok {
		return slugTaken()
	}
	return nil
}
