package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// lowerIDs returns a lower case copy of the ids.
func lowerIDs(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = strings.ToLower(id)
	}
	return out
}

// SetImages replaces the pictures of a product. The order of ids is the display order and the first is the
// main picture. It takes the product row lock, last write wins, and it never changes the version, so a
// person's unsaved Basics text does not go stale from their own picture changes.
func (s *Service) SetImages(ctx context.Context, actor Actor, productID string, ids []string) (*Product, error) {
	if len(ids) > MaxImages {
		return nil, unprocessable("TOO_MANY_IMAGES", "asset_ids", fmt.Sprintf("A product can have at most %d images.", MaxImages))
	}
	// Ids are compared in lower case, so the same picture sent as upper and lower case is a repeat (422), not a database error.
	ids = lowerIDs(ids)
	seen := map[string]bool{}
	for _, id := range ids {
		if !auth.IsUUID(id) || seen[id] {
			return nil, fieldProblem("asset_ids", "Send each image once, by its id.")
		}
		seen[id] = true
	}
	var count int
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockEditableProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		if row.Status == publish.Active {
			count = len(ids)
			return s.setDraftImages(ctx, q, actor, row, ids)
		}
		if row, err = s.foldWorkCopy(ctx, q, actor, row); err != nil {
			return err
		}
		old, err := unuseImages(ctx, q, productID)
		if err != nil {
			return err
		}
		if err := q.DeleteProductImages(ctx, productID); err != nil {
			return err
		}
		for i, id := range ids {
			u := media.Usage{AssetID: id, Entity: audit.EntityProduct, EntityID: productID, Field: usageField(i), Label: imageLabel(row.Name, i)}
			if err := media.Use(ctx, q, u); err != nil {
				return mediaProblem(err, id)
			}
			if err := q.InsertProductImage(ctx, dbq.InsertProductImageParams{ProductID: productID, AssetID: id, Position: int32(i)}); err != nil { //nolint:gosec // at most 10
				return fmt.Errorf("save image: %w", err)
			}
		}
		if err := q.TouchProduct(ctx, productID); err != nil {
			return err
		}
		oldIDs := make([]string, 0, len(old))
		for _, o := range old {
			oldIDs = append(oldIDs, o.AssetID)
		}
		count = len(ids)
		return record(ctx, q, actor, audit.ActionProductImagesUpdated, audit.EntityProduct, productID,
			map[string]any{"name": row.Name, "asset_ids": oldIDs}, map[string]any{"name": row.Name, "asset_ids": ids})
	})
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Product images saved by %s: %d images on product %s", actor.Name, count, productID))
	return s.GetProduct(ctx, productID)
}

// setDraftImages saves the pictures of a live product into its working copy. The live pictures stay as they
// are until someone publishes.
func (s *Service) setDraftImages(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogProduct, ids []string) error {
	wc, has, err := s.with(q).loadWorkCopy(ctx, entityProduct, row.ID)
	if err != nil {
		return err
	}
	if !has {
		wc = workCopy{}
	}
	live, err := liveImageIDs(ctx, q, row.ID)
	if err != nil {
		return err
	}
	shown, ok := wc.strings(keyImages)
	if !ok {
		shown = live
	}
	if err := useDraftImages(ctx, q, row.ID, row.Name, shown, ids); err != nil {
		return err
	}
	if slices.Equal(ids, live) {
		delete(wc, keyImages)
		if err := useDraftImages(ctx, q, row.ID, row.Name, ids, nil); err != nil {
			return err
		}
	} else {
		wc.set(keyImages, ids)
	}
	if err := saveWorkCopy(ctx, q, actor, entityProduct, row.ID, wc, row.PublishedVersion); err != nil {
		return err
	}
	if err := q.TouchProduct(ctx, row.ID); err != nil {
		return err
	}
	return record(ctx, q, actor, audit.ActionProductImagesUpdated, audit.EntityProduct, row.ID,
		map[string]any{"name": row.Name, "asset_ids": shown}, map[string]any{"name": row.Name, "asset_ids": ids})
}

// foldWorkCopy writes the old working copy of an unpublished product into its columns, so a draft never has
// two places that hold its content. It returns the row as it is afterwards.
func (s *Service) foldWorkCopy(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogProduct) (dbq.CatalogProduct, error) {
	wc, has, err := s.with(q).loadWorkCopy(ctx, entityProduct, row.ID)
	if err != nil || !has {
		return row, err
	}
	if err := s.applyWorkCopy(ctx, q, row, wc); err != nil {
		return row, err
	}
	if err := keepRestoreMarker(ctx, q, actor, entityProduct, row.ID, wc, row.PublishedVersion); err != nil {
		return row, err
	}
	return q.LockProduct(ctx, row.ID)
}
