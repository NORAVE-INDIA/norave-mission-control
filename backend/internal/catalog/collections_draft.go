package catalog

import (
	"context"
	"fmt"
	"slices"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The working copy of a live collection: its text, cover and member list wait here until someone publishes.

// Sections a collection readiness item points at.
const (
	sectionCover    = "cover"
	sectionProducts = "products"
)

// draftCoverUsage is the media usage of a cover that is only in the working copy.
func draftCoverUsage(id, assetID, name string) media.Usage {
	return media.Usage{AssetID: assetID, Entity: audit.EntityCollection, EntityID: id, Field: "draft_cover_image", Label: "Collection: " + name + ", unpublished cover image"}
}

func dropDraftCover(ctx context.Context, q *dbq.Queries, id, name string, wc workCopy) error {
	if old, ok := wc.text(keyCover); ok && old != "" {
		return media.Unuse(ctx, q, draftCoverUsage(id, old, name))
	}
	return nil
}

func checkCollectionSlugFree(ctx context.Context, q *dbq.Queries, id, slug string) error {
	return ensureCollectionSlug(ctx, q, id, slug)
}

// saveCollectionDraft stores the edit of a live collection in its working copy.
func (s *Service) saveCollectionDraft(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogCollection, wc workCopy,
	live, before, edit collectionEdit, b, a map[string]any) error {
	if edit.Slug != before.Slug {
		if err := checkCollectionSlugFree(ctx, q, row.ID, edit.Slug); err != nil {
			return err
		}
	}
	next := payloadOf(live, edit)
	for k, v := range wc {
		if !collectionKeys[k] {
			next[k] = v
		}
	}
	if edit.CoverAssetID != before.CoverAssetID || edit.Name != before.Name {
		if err := dropDraftCover(ctx, q, row.ID, before.Name, wc); err != nil {
			return err
		}
		if _, drafted := next[keyCover]; drafted && edit.CoverAssetID != "" {
			if err := media.Use(ctx, q, draftCoverUsage(row.ID, edit.CoverAssetID, edit.Name)); err != nil {
				return mediaProblem(err, edit.CoverAssetID)
			}
		}
	}
	if err := saveWorkCopy(ctx, q, actor, entityCollection, row.ID, next, row.PublishedVersion); err != nil {
		return err
	}
	if err := q.BumpCollectionVersion(ctx, row.ID); err != nil {
		return err
	}
	b["name"], a["name"] = before.Name, edit.Name
	return record(ctx, q, actor, audit.ActionCollectionUpdated, audit.EntityCollection, row.ID, b, a)
}

// saveCollectionMembers stores a new product list of a live collection in its working copy.
func (s *Service) saveCollectionMembers(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogCollection, ids []string) error {
	wc, has, err := s.with(q).loadWorkCopy(ctx, entityCollection, row.ID)
	if err != nil {
		return err
	}
	if !has {
		wc = workCopy{}
	}
	live, err := q.CollectionProductIDs(ctx, row.ID)
	if err != nil {
		return err
	}
	shown, ok := wc.strings(keyProductIDs)
	if !ok {
		shown = live
	}
	if slices.Equal(ids, live) {
		delete(wc, keyProductIDs)
	} else {
		wc.set(keyProductIDs, ids)
	}
	if err := saveWorkCopy(ctx, q, actor, entityCollection, row.ID, wc, row.PublishedVersion); err != nil {
		return err
	}
	if err := q.TouchCollection(ctx, row.ID); err != nil {
		return err
	}
	return record(ctx, q, actor, audit.ActionCollectionProducts, audit.EntityCollection, row.ID,
		map[string]any{"name": row.Name, "product_ids": shown}, map[string]any{"name": row.Name, "product_ids": ids})
}

// foldCollection writes the old working copy of an unpublished collection into its columns.
func (s *Service) foldCollection(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogCollection) (dbq.CatalogCollection, error) {
	wc, has, err := s.with(q).loadWorkCopy(ctx, entityCollection, row.ID)
	if err != nil || !has {
		return row, err
	}
	if err := s.applyCollectionWorkCopy(ctx, q, row, wc); err != nil {
		return row, err
	}
	if err := keepRestoreMarker(ctx, q, actor, entityCollection, row.ID, wc, row.PublishedVersion); err != nil {
		return row, err
	}
	return q.LockCollection(ctx, row.ID)
}

// applyCollectionWorkCopy writes a working copy into the live collection and removes it.
func (s *Service) applyCollectionWorkCopy(ctx context.Context, q *dbq.Queries, row dbq.CatalogCollection, wc workCopy) error {
	live := collectionFromRow(row)
	merged := mergeInto(live, wc, collectionKeys)
	if merged.Slug != live.Slug {
		if err := moveCollectionSlug(ctx, q, row, merged.Slug); err != nil {
			return err
		}
	}
	if err := dropDraftCover(ctx, q, row.ID, live.Name, wc); err != nil {
		return err
	}
	if len(payloadOf(live, merged)) > 0 {
		if err := swapCover(ctx, q, row.ID, live, merged); err != nil {
			return err
		}
		err := q.UpdateCollection(ctx, dbq.UpdateCollectionParams{
			ID: row.ID, Name: merged.Name, Slug: merged.Slug, Description: merged.Description, CoverAssetID: nilIfEmpty(merged.CoverAssetID),
			SeoTitle: nilIfEmpty(merged.SEOTitle), SeoDescription: nilIfEmpty(merged.SEODescription),
		})
		if err != nil {
			return fmt.Errorf("update collection: %w", err)
		}
	}
	if ids, ok := wc.strings(keyProductIDs); ok {
		if err := q.DeleteCollectionProducts(ctx, row.ID); err != nil {
			return err
		}
		for i, p := range ids {
			if err := q.InsertCollectionProduct(ctx, dbq.InsertCollectionProductParams{CollectionID: row.ID, ProductID: p, Position: int32(i)}); err != nil { //nolint:gosec // at most 500
				return err
			}
		}
	}
	return q.DeleteEntityDraft(ctx, dbq.DeleteEntityDraftParams{Entity: entityCollection, EntityID: row.ID})
}

// collectionReadiness lists what a collection still needs. Description, cover and a product are required; a
// search description and published products are advice.
func (s *Service) collectionReadiness(ctx context.Context, c *Collection) ([]ReadinessItem, error) {
	out := []ReadinessItem{}
	if c.Description == "" {
		out = append(out, ReadinessItem{"NO_DESCRIPTION", "Add a description.", sectionBasics, levelRequired})
	}
	if c.Cover == nil {
		out = append(out, ReadinessItem{"NO_COVER", "Add a cover photograph.", sectionCover, levelRequired})
	}
	if len(c.Products) == 0 {
		out = append(out, ReadinessItem{"NO_PRODUCTS", "Add at least one product.", sectionProducts, levelRequired})
	}
	if c.SEODescription == "" {
		out = append(out, ReadinessItem{"NO_SEO_DESCRIPTION", "Add a search description.", sectionSEO, levelWarning})
	}
	if len(c.Products) > 0 {
		ids := make([]string, 0, len(c.Products))
		for _, p := range c.Products {
			ids = append(ids, p.ID)
		}
		n, err := s.q.CountUnpublishedProducts(ctx, ids)
		if err != nil {
			return nil, err
		}
		c.UnpublishedInside = int(n)
		if n > 0 {
			word := "products in it are"
			if n == 1 {
				word = "product in it is"
			}
			out = append(out, ReadinessItem{"UNPUBLISHED_PRODUCTS", fmt.Sprintf("%d %s not published and will not show.", n, word), sectionProducts, levelWarning})
		}
	}
	return out, nil
}
