package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// A restore never edits history. It loads an old version into the working copy (a draft is changed in place),
// and the next Publish writes a new version marked as restored from it. Variants, prices and stock are never
// touched.

// ProductRestore is the answer of a product restore.
type ProductRestore struct {
	Product *Product  `json:"product"`
	Skipped []Skipped `json:"skipped"`
}

// CollectionRestore is the answer of a collection restore.
type CollectionRestore struct {
	Collection *Collection `json:"collection"`
	Skipped    []Skipped   `json:"skipped"`
}

// snapStrings reads a list of ids from a stored snapshot.
func snapStrings(snap map[string]any, key string) ([]string, bool) {
	list, ok := snap[key].([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(list))
	for _, v := range list {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out, true
}

// restoreFields turns the restorable fields of a snapshot into a working copy payload.
func restoreFields(fields []publish.Field, keys map[string]bool, snap map[string]any) workCopy {
	wc := workCopy{}
	for _, f := range fields {
		if f.NoRestore || !keys[f.Key] {
			continue
		}
		if v, ok := snap[f.Key]; ok {
			raw, _ := json.Marshal(v)
			wc[f.Key] = raw
		}
	}
	return wc
}

// usableAssets keeps the asset ids that are still ready and not in the trash, and reports the others.
func (s *Service) usableAssets(ctx context.Context, ids []string, field string) (keep []string, skipped []Skipped, err error) {
	if len(ids) == 0 {
		return []string{}, nil, nil
	}
	rows, err := s.q.ListImageAssets(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	ok := map[string]bool{}
	for _, r := range rows {
		ok[r.ID] = r.Status == "ready" && r.DeletedAt == nil
	}
	for _, id := range ids {
		if ok[id] {
			keep = append(keep, id)
		} else {
			skipped = append(skipped, Skipped{Field: field, Reason: "A photograph is not in the library any more, so it was left out."})
		}
	}
	return keep, skipped, nil
}

// RestoreProductVersion loads version n into the working copy of the product (into the columns of a draft).
func (s *Service) RestoreProductVersion(ctx context.Context, actor Actor, id string, n, version int) (*ProductRestore, error) {
	var skipped []Skipped
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockEditableProduct(ctx, q, id)
		if err != nil {
			return err
		}
		if int32(version) != row.Version { //nolint:gosec // version is small
			return stale(row.Version)
		}
		tx := s.with(q)
		_, snap, err := tx.loadVersion(ctx, entityProduct, id, n)
		if err != nil {
			return err
		}
		if row.Status == publish.Draft {
			if row, err = s.foldWorkCopy(ctx, q, actor, row); err != nil {
				return err
			}
		}
		wc, has, err := tx.loadWorkCopy(ctx, entityProduct, id)
		if err != nil {
			return err
		}
		if !has {
			wc = workCopy{}
		}
		live := editFromRow(row)
		current := mergeEdit(live, wc)
		from := restoreFields(publish.ProductFields, editKeys, snap)
		if skipped, err = s.checkRestoredProduct(ctx, q, row, current, from); err != nil {
			return err
		}
		desired := mergeEdit(current, from)
		var images []string
		if ids, ok := snapStrings(snap, keyImages); ok {
			var more []Skipped
			if images, more, err = tx.usableAssets(ctx, ids, keyImages); err != nil {
				return err
			}
			skipped = append(skipped, more...)
		}
		var looks []LookInput
		if raw, ok := snapLooks(snap); ok {
			var more []Skipped
			if looks, more, err = tx.usableLooks(ctx, raw); err != nil {
				return err
			}
			skipped = append(skipped, more...)
		}
		if row.Status == publish.Active {
			err = s.restoreIntoWorkCopy(ctx, q, actor, row, wc, live, desired, images, looks, n)
		} else {
			err = s.restoreIntoDraft(ctx, q, actor, row, live, desired, images, looks, n)
		}
		if err != nil {
			return err
		}
		fields := make([]string, 0, len(skipped))
		for _, sk := range skipped {
			fields = append(fields, sk.Field)
		}
		return record(ctx, q, actor, audit.ActionProductVersionRestored, audit.EntityProduct, id,
			map[string]any{"name": row.Name}, map[string]any{"name": row.Name, "from_version": n, "skipped": fields})
	})
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Product version %d restored by %s: %s", n, actor.Name, id))
	p, err := s.GetProduct(ctx, id)
	if err != nil {
		return nil, err
	}
	if skipped == nil {
		skipped = []Skipped{}
	}
	return &ProductRestore{Product: p, Skipped: skipped}, nil
}

// checkRestoredProduct drops the restored fields that cannot be used now (a web address someone else has, a
// sub brand that is gone) from `from`, and says so.
func (s *Service) checkRestoredProduct(ctx context.Context, q *dbq.Queries, row dbq.CatalogProduct, current productEdit, from workCopy) ([]Skipped, error) {
	var skipped []Skipped
	if slug, ok := from.text("slug"); ok && slug != current.Slug {
		slugs := productSlugs(q)
		if err := slugs.lock(ctx, q); err != nil {
			return nil, err
		}
		free, err := slugs.free(ctx, slug, row.ID)
		if err != nil {
			return nil, err
		}
		if !free {
			delete(from, "slug")
			skipped = append(skipped, Skipped{Field: "slug", Reason: "That web address is used now, so the current one was kept."})
		}
	}
	if sb, ok := from.text("sub_brand_id"); ok && sb != "" && sb != current.SubBrandID {
		if _, err := q.ShareSubBrand(ctx, sb); noRows(err) {
			delete(from, "sub_brand_id")
			skipped = append(skipped, Skipped{Field: "sub_brand_id", Reason: "That sub brand is gone, so the current one was kept."})
		} else if err != nil {
			return nil, err
		}
	}
	if sc, ok := from.text("size_chart_id"); ok && sc != "" && sc != current.SizeChartID {
		if _, err := q.ShareSizeChart(ctx, sc); noRows(err) {
			delete(from, "size_chart_id")
			skipped = append(skipped, Skipped{Field: "size_chart_id", Reason: "That size chart is gone, so the current one was kept."})
		} else if err != nil {
			return nil, err
		}
	}
	return skipped, nil
}

// restoreIntoWorkCopy saves the restored content as the working copy of a live product.
func (s *Service) restoreIntoWorkCopy(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogProduct, wc workCopy, live, desired productEdit, images []string, looks []LookInput, n int) error {
	next := editPayload(live, desired)
	for k, v := range wc {
		if !editKeys[k] {
			next[k] = v
		}
	}
	if images != nil {
		liveIDs, err := liveImageIDs(ctx, q, row.ID)
		if err != nil {
			return err
		}
		old, _ := wc.strings(keyImages)
		if slices.Equal(images, liveIDs) {
			delete(next, keyImages)
			images = nil
		} else {
			next.set(keyImages, images)
		}
		if err := useDraftImages(ctx, q, row.ID, row.Name, old, images); err != nil {
			return err
		}
	}
	if looks != nil {
		liveList, err := liveLooks(ctx, q, row.ID)
		if err != nil {
			return err
		}
		old, _ := wc.looks()
		if sameLooks(looks, liveList) {
			delete(next, keyLooks)
			looks = nil
		} else {
			next.set(keyLooks, looks)
		}
		if err := useDraftLooks(ctx, q, row.ID, row.Name, old, looks); err != nil {
			return err
		}
	}
	next.set(keyRestoredFrom, n)
	if err := saveWorkCopy(ctx, q, actor, entityProduct, row.ID, next, row.PublishedVersion); err != nil {
		return err
	}
	return q.BumpProductVersion(ctx, row.ID)
}

// restoreIntoDraft changes a draft in place and marks the next publish as a restore.
func (s *Service) restoreIntoDraft(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogProduct, live, desired productEdit, images []string, looks []LookInput, n int) error {
	if desired.Slug != live.Slug {
		if err := s.moveSlug(ctx, q, row, desired.Slug); err != nil {
			return err
		}
	}
	if err := q.UpdateProduct(ctx, desired.params(row.ID)); err != nil {
		return batchOpenOr(fmt.Errorf("update product: %w", err))
	}
	if images != nil {
		if err := replaceLiveImages(ctx, q, row.ID, desired.Name, images); err != nil {
			return err
		}
	} else if desired.Name != live.Name {
		if err := relabelImages(ctx, q, row.ID, desired.Name); err != nil {
			return err
		}
	}
	if looks != nil {
		if err := replaceLiveLooks(ctx, q, row.ID, desired.Name, looks); err != nil {
			return err
		}
	} else if desired.Name != live.Name {
		if err := relabelLooks(ctx, q, row.ID, desired.Name); err != nil {
			return err
		}
	}
	marker := workCopy{}
	marker.set(keyRestoredFrom, n)
	return saveWorkCopy(ctx, q, actor, entityProduct, row.ID, marker, row.PublishedVersion)
}

// RestoreCollectionVersion loads version n into the working copy of the collection (into the columns of a draft).
func (s *Service) RestoreCollectionVersion(ctx context.Context, actor Actor, id string, n, version int) (*CollectionRestore, error) {
	var skipped []Skipped
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockEditableCollection(ctx, q, id)
		if err != nil {
			return err
		}
		if int32(version) != row.Version { //nolint:gosec // version is small
			return stale(row.Version)
		}
		tx := s.with(q)
		_, snap, err := tx.loadVersion(ctx, entityCollection, id, n)
		if err != nil {
			return err
		}
		if row.Status == publish.Draft {
			if row, err = s.foldCollection(ctx, q, actor, row); err != nil {
				return err
			}
		}
		wc, has, err := tx.loadWorkCopy(ctx, entityCollection, id)
		if err != nil {
			return err
		}
		if !has {
			wc = workCopy{}
		}
		live := collectionFromRow(row)
		current := mergeInto(live, wc, collectionKeys)
		from := restoreFields(publish.CollectionFields, collectionKeys, snap)
		if slug, ok := from.text("slug"); ok && slug != current.Slug {
			if err := ensureCollectionSlug(ctx, q, id, slug); err != nil {
				delete(from, "slug")
				skipped = append(skipped, Skipped{Field: "slug", Reason: "That web address is used now, so the current one was kept."})
			}
		}
		if cover, ok := from.text(keyCover); ok && cover != "" {
			keep, more, err := tx.usableAssets(ctx, []string{cover}, keyCover)
			if err != nil {
				return err
			}
			if len(keep) == 0 {
				delete(from, keyCover)
				skipped = append(skipped, more...)
			}
		}
		desired := mergeInto(current, from, collectionKeys)
		var members []string
		if ids, ok := snapStrings(snap, keyProductIDs); ok {
			usable, err := q.UsableProductIDs(ctx, ids)
			if err != nil {
				return err
			}
			members = []string{}
			for _, p := range ids {
				if slices.Contains(usable, p) {
					members = append(members, p)
				} else {
					skipped = append(skipped, Skipped{Field: keyProductIDs, Reason: "A product is deleted, so it was left out."})
				}
			}
		}
		if row.Status == publish.Active {
			err = s.restoreCollectionIntoWorkCopy(ctx, q, actor, row, wc, live, desired, members, n)
		} else {
			err = s.restoreCollectionIntoDraft(ctx, q, actor, row, live, desired, members, n)
		}
		if err != nil {
			return err
		}
		fields := make([]string, 0, len(skipped))
		for _, sk := range skipped {
			fields = append(fields, sk.Field)
		}
		return record(ctx, q, actor, audit.ActionCollectionVersionRestore, audit.EntityCollection, id,
			map[string]any{"name": row.Name}, map[string]any{"name": row.Name, "from_version": n, "skipped": fields})
	})
	if err != nil {
		return nil, err
	}
	c, err := s.GetCollection(ctx, id)
	if err != nil {
		return nil, err
	}
	if skipped == nil {
		skipped = []Skipped{}
	}
	return &CollectionRestore{Collection: c, Skipped: skipped}, nil
}

func (s *Service) restoreCollectionIntoWorkCopy(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogCollection, wc workCopy, live, desired collectionEdit, members []string, n int) error {
	next := payloadOf(live, desired)
	for k, v := range wc {
		if !collectionKeys[k] {
			next[k] = v
		}
	}
	if err := dropDraftCover(ctx, q, row.ID, row.Name, wc); err != nil {
		return err
	}
	if _, drafted := next[keyCover]; drafted && desired.CoverAssetID != "" {
		if err := media.Use(ctx, q, draftCoverUsage(row.ID, desired.CoverAssetID, desired.Name)); err != nil {
			return mediaProblem(err, desired.CoverAssetID)
		}
	}
	if members != nil {
		liveIDs, err := q.CollectionProductIDs(ctx, row.ID)
		if err != nil {
			return err
		}
		if slices.Equal(members, liveIDs) {
			delete(next, keyProductIDs)
		} else {
			next.set(keyProductIDs, members)
		}
	}
	next.set(keyRestoredFrom, n)
	if err := saveWorkCopy(ctx, q, actor, entityCollection, row.ID, next, row.PublishedVersion); err != nil {
		return err
	}
	return q.BumpCollectionVersion(ctx, row.ID)
}

func (s *Service) restoreCollectionIntoDraft(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogCollection, live, desired collectionEdit, members []string, n int) error {
	if desired.Slug != live.Slug {
		if err := moveCollectionSlug(ctx, q, row, desired.Slug); err != nil {
			return err
		}
	}
	if err := swapCover(ctx, q, row.ID, live, desired); err != nil {
		return err
	}
	err := q.UpdateCollection(ctx, dbq.UpdateCollectionParams{
		ID: row.ID, Name: desired.Name, Slug: desired.Slug, Description: desired.Description, CoverAssetID: nilIfEmpty(desired.CoverAssetID),
		SeoTitle: nilIfEmpty(desired.SEOTitle), SeoDescription: nilIfEmpty(desired.SEODescription),
	})
	if err != nil {
		return fmt.Errorf("update collection: %w", err)
	}
	if members != nil {
		if err := q.DeleteCollectionProducts(ctx, row.ID); err != nil {
			return err
		}
		for i, p := range members {
			if err := q.InsertCollectionProduct(ctx, dbq.InsertCollectionProductParams{CollectionID: row.ID, ProductID: p, Position: int32(i)}); err != nil { //nolint:gosec // at most 500
				return err
			}
		}
	}
	marker := workCopy{}
	marker.set(keyRestoredFrom, n)
	return saveWorkCopy(ctx, q, actor, entityCollection, row.ID, marker, row.PublishedVersion)
}
