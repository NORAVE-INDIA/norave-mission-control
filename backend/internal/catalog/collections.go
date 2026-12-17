package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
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
	var activeIDs []string
	for _, r := range rows {
		if r.Status == publish.Active {
			activeIDs = append(activeIDs, r.ID)
		}
		out.Total = r.TotalRows
		out.Items = append(out.Items, CollectionSummary{
			ID: r.ID, Name: r.Name, Slug: r.Slug, Status: r.Status, Position: int(r.Position), ProductCount: int(r.ProductCount), LiveCount: int(r.LiveCount),
			CoverThumbURL: s.imageURLPtr(r.CoverVariants, 320), UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: utc(r.DeletedAt),
		})
	}
	if len(activeIDs) > 0 {
		with, err := s.q.EntitiesWithDraft(ctx, dbq.EntitiesWithDraftParams{Entity: entityCollection, Ids: activeIDs})
		if err != nil {
			return CollectionList{}, fmt.Errorf("list working copies: %w", err)
		}
		for i := range out.Items {
			out.Items[i].HasUnpublished = slices.Contains(with, out.Items[i].ID)
		}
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

// GetCollection reads the full picture of a collection, in the trash or not. A live collection with a working
// copy is shown merged.
func (s *Service) GetCollection(ctx context.Context, id string) (*Collection, error) {
	return s.getCollection(ctx, id, true)
}

// getCollection is GetCollection; merge false shows the live row only.
func (s *Service) getCollection(ctx context.Context, id string, merge bool) (*Collection, error) {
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
	var wc workCopy
	has := false
	if merge {
		if wc, has, err = s.loadWorkCopy(ctx, entityCollection, id); err != nil {
			return nil, err
		}
	}
	edit := collectionFromRow(r)
	if has {
		edit = mergeInto(edit, wc, collectionKeys)
	}
	c := &Collection{
		ID: r.ID, Name: edit.Name, Slug: edit.Slug, Status: r.Status, Description: edit.Description, Position: int(r.Position),
		SEOTitle: edit.SEOTitle, SEODescription: edit.SEODescription, Version: int(r.Version),
		FirstPublishedAt: utc(r.FirstPublishedAt), CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: utc(r.DeletedAt),
		CanEdit: r.Status != publish.Archived && r.DeletedAt == nil, Products: []CollectionProduct{}, SlugHistory: []SlugHistoryItem{},
		PublishedVersion: int(r.PublishedVersion), PublishedAt: utc(r.PublishedAt), ArchivedAt: utc(r.ArchivedAt),
		HasUnpublished: has && wc.hasContent() && r.Status == publish.Active, Readiness: []ReadinessItem{},
	}
	c.CanPublish, c.Restorable = permissionsFor(ctx, r.Status, r.DeletedAt != nil, r.PublishedVersion > 0)
	if edit.CoverAssetID != "" {
		a, err := s.q.GetCoverAsset(ctx, edit.CoverAssetID)
		if err != nil {
			return nil, fmt.Errorf("read cover: %w", err)
		}
		c.Cover = &CollectionCover{AssetID: a.ID, AltText: a.AltText, URL: s.imageURL(a.Variants, 960), ThumbURL: s.imageURL(a.Variants, 320)}
	}
	if err := s.fillCollectionProducts(ctx, c, wc); err != nil {
		return nil, err
	}
	hist, err := s.q.ListCollectionSlugHistory(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read old addresses: %w", err)
	}
	for _, h := range hist {
		c.SlugHistory = append(c.SlugHistory, SlugHistoryItem{OldSlug: h.OldSlug, CreatedAt: h.CreatedAt.UTC()})
	}
	if c.Readiness, err = s.collectionReadiness(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func collectionFromRow(r dbq.CatalogCollection) collectionEdit {
	return collectionEdit{r.Name, r.Slug, r.Description, deref(r.SeoTitle), deref(r.SeoDescription), deref(r.CoverAssetID)}
}

// fillCollectionProducts reads the products of the collection, from the working copy when it has a list.
func (s *Service) fillCollectionProducts(ctx context.Context, c *Collection, wc workCopy) error {
	if ids, ok := wc.strings(keyProductIDs); ok {
		rows, err := s.q.ListProductsByIDs(ctx, ids)
		if err != nil {
			return fmt.Errorf("read collection products: %w", err)
		}
		for _, p := range rows {
			c.Products = append(c.Products, CollectionProduct{
				ID: p.ID, Name: p.Name, Slug: p.Slug, ImageURL: s.imageURLPtr(p.ImageVariants, 320), StockState: p.StockState, Position: int(p.Position), Status: p.Status,
			})
		}
		return nil
	}
	prods, err := s.q.ListCollectionProducts(ctx, c.ID)
	if err != nil {
		return fmt.Errorf("read collection products: %w", err)
	}
	for _, p := range prods {
		c.Products = append(c.Products, CollectionProduct{
			ID: p.ID, Name: p.Name, Slug: p.Slug, ImageURL: s.imageURLPtr(p.ImageVariants, 320), StockState: p.StockState, Position: int(p.Position), Status: p.Status,
		})
	}
	return nil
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
type collectionEdit struct {
	Name           string `json:"name"`
	Slug           string `json:"slug"`
	Description    string `json:"description"`
	SEOTitle       string `json:"seo_title"`
	SEODescription string `json:"seo_description"`
	CoverAssetID   string `json:"cover_asset_id"`
}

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

// lockCollection locks a collection row. One in the trash or missing is not found.
func lockCollection(ctx context.Context, q *dbq.Queries, id string) (dbq.CatalogCollection, error) {
	if !auth.IsUUID(id) {
		return dbq.CatalogCollection{}, notFound("collection")
	}
	c, err := q.LockCollection(ctx, id)
	if noRows(err) || (err == nil && c.DeletedAt != nil) {
		return dbq.CatalogCollection{}, notFound("collection")
	}
	return c, err
}

// lockEditableCollection locks a collection that can be changed: a draft, or a live one (whose changes go to
// its working copy). An archived one is refused.
func lockEditableCollection(ctx context.Context, q *dbq.Queries, id string) (dbq.CatalogCollection, error) {
	c, err := lockCollection(ctx, q, id)
	if err != nil {
		return c, err
	}
	if c.Status == publish.Archived {
		return dbq.CatalogCollection{}, archivedProblem()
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
		row, err := lockEditableCollection(ctx, q, id)
		if err != nil {
			return err
		}
		if int32(patch.Version) != row.Version { //nolint:gosec // version is small
			return stale(row.Version)
		}
		wc, has, err := s.with(q).loadWorkCopy(ctx, entityCollection, id)
		if err != nil {
			return err
		}
		if has && row.Status == publish.Draft {
			if row, err = s.foldCollection(ctx, q, actor, row); err != nil {
				return err
			}
			wc, has = nil, false
		}
		live := collectionFromRow(row)
		before := live
		if has {
			before = mergeInto(live, wc, collectionKeys)
		}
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
		if row.Status == publish.Active {
			return s.saveCollectionDraft(ctx, q, actor, row, wc, live, before, edit, b, a)
		}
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
		col, err := lockEditableCollection(ctx, q, id)
		if err != nil {
			return err
		}
		return s.setMembers(ctx, q, actor, col, ids)
	})
	if err != nil {
		return nil, err
	}
	return s.GetCollection(ctx, id)
}

// setMembers saves a locked collection's member list: into the working copy of a live one, or straight into a
// draft. Every id must be a product that is not deleted.
func (s *Service) setMembers(ctx context.Context, q *dbq.Queries, actor Actor, col dbq.CatalogCollection, ids []string) error {
	usable, err := q.UsableProductIDs(ctx, ids)
	if err != nil {
		return err
	}
	if !sameSet(usable, ids) {
		return unprocessable("PRODUCT_UNUSABLE", "product_ids", "One of the products is deleted or does not exist.")
	}
	if col.Status == publish.Active {
		return s.saveCollectionMembers(ctx, q, actor, col, ids)
	}
	if _, err := s.foldCollection(ctx, q, actor, col); err != nil {
		return err
	}
	old, err := q.CollectionProductIDs(ctx, col.ID)
	if err != nil {
		return err
	}
	if err := q.DeleteCollectionProducts(ctx, col.ID); err != nil {
		return err
	}
	for i, p := range ids {
		if err := q.InsertCollectionProduct(ctx, dbq.InsertCollectionProductParams{CollectionID: col.ID, ProductID: p, Position: int32(i)}); err != nil { //nolint:gosec // at most 500
			return err
		}
	}
	if err := q.TouchCollection(ctx, col.ID); err != nil {
		return err
	}
	return record(ctx, q, actor, audit.ActionCollectionProducts, audit.EntityCollection, col.ID,
		map[string]any{"name": col.Name, "product_ids": old}, map[string]any{"name": col.Name, "product_ids": ids})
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
		if err := record(ctx, q, actor, audit.ActionCollectionReordered, audit.EntityCollection, "", map[string]any{"name": "Collection order", "order": current}, map[string]any{"name": "Collection order", "order": ids}); err != nil {
			return err
		}
		return enqueueCollectionOrder(ctx, q, actor.ID)
	})
}

// DeleteCollection moves a draft collection to the trash and frees its cover. Its products stay linked, so a
// restore brings the list back.
func (s *Service) DeleteCollection(ctx context.Context, actor Actor, id string) error {
	return s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockCollection(ctx, q, id)
		if err != nil {
			return err
		}
		if row.Status == publish.Active {
			return notDraft()
		}
		if wc, has, err := s.with(q).loadWorkCopy(ctx, entityCollection, id); err != nil {
			return err
		} else if has {
			if err := dropDraftCover(ctx, q, id, row.Name, wc); err != nil {
				return err
			}
			if err := saveWorkCopy(ctx, q, actor, entityCollection, id, nil, 0); err != nil {
				return err
			}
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
