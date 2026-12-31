package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The working copy of a live product or collection (table catalog.entity_drafts) holds only the fields that
// differ from the live row, under the same names as a snapshot. Reading merges it over the live row, so the
// editor never needs to know which one it is looking at.

const (
	entityProduct    = "product"
	entityCollection = "collection"

	keyImages       = "image_asset_ids" // product pictures, in order
	keyLooks        = "looks"           // lookbook looks, in runway order: [{asset_id, piece_product_ids}]
	keyCover        = "cover_asset_id"  // collection cover
	keyProductIDs   = "product_ids"     // collection members, in order
	keyRestoredFrom = "_restored_from"  // set by a restore, read by the next publish
)

// workCopy is the payload of a working copy.
type workCopy map[string]json.RawMessage

// hasContent reports whether the working copy holds a real change (not only the restore marker).
func (wc workCopy) hasContent() bool {
	for k := range wc {
		if !strings.HasPrefix(k, "_") {
			return true
		}
	}
	return false
}

func (wc workCopy) set(key string, v any) {
	raw, _ := json.Marshal(v)
	wc[key] = raw
}

func (wc workCopy) strings(key string) ([]string, bool) {
	raw, ok := wc[key]
	if !ok {
		return nil, false
	}
	var out []string
	if json.Unmarshal(raw, &out) != nil {
		return nil, false
	}
	return out, true
}

func (wc workCopy) text(key string) (string, bool) {
	raw, ok := wc[key]
	if !ok {
		return "", false
	}
	var out string
	if json.Unmarshal(raw, &out) != nil {
		return "", false
	}
	return out, true
}

func (wc workCopy) restoredFrom() int {
	var n int
	if raw, ok := wc[keyRestoredFrom]; ok {
		_ = json.Unmarshal(raw, &n)
	}
	return n
}

// loadWorkCopy reads the working copy of an entity, or false when there is none.
func (s *Service) loadWorkCopy(ctx context.Context, entity, id string) (workCopy, bool, error) {
	row, err := s.q.GetEntityDraft(ctx, dbq.GetEntityDraftParams{Entity: entity, EntityID: id})
	if noRows(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read working copy: %w", err)
	}
	wc := workCopy{}
	if err := json.Unmarshal(row.Payload, &wc); err != nil {
		return nil, false, fmt.Errorf("read working copy: %w", err)
	}
	return wc, true, nil
}

// saveWorkCopy writes the working copy, or removes it when nothing is left in it.
func saveWorkCopy(ctx context.Context, q *dbq.Queries, actor Actor, entity, id string, wc workCopy, baseVersion int32) error {
	if len(wc) == 0 {
		return q.DeleteEntityDraft(ctx, dbq.DeleteEntityDraftParams{Entity: entity, EntityID: id})
	}
	raw, err := json.Marshal(wc)
	if err != nil {
		return err
	}
	return q.UpsertEntityDraft(ctx, dbq.UpsertEntityDraftParams{
		Entity: entity, EntityID: id, Payload: raw, BaseVersion: baseVersion, UpdatedBy: nilIfEmpty(actor.ID),
	})
}

// keepRestoreMarker writes back the restore marker after a fold removed the working copy, so the next publish
// is still recorded as a restore.
func keepRestoreMarker(ctx context.Context, q *dbq.Queries, actor Actor, entity, id string, wc workCopy, baseVersion int32) error {
	from, ok := wc[keyRestoredFrom]
	if !ok {
		return nil
	}
	return saveWorkCopy(ctx, q, actor, entity, id, workCopy{keyRestoredFrom: from}, baseVersion)
}

// keySet is the set of JSON names of a struct's fields.
func keySet(v any) map[string]bool {
	out := map[string]bool{}
	for k := range toMap(v) {
		out[k] = true
	}
	return out
}

var (
	editKeys       = keySet(productEdit{})
	collectionKeys = keySet(collectionEdit{})
)

// mergeInto puts the working copy's fields (those named in keys) over the live ones.
func mergeInto[T any](live T, wc workCopy, keys map[string]bool) T {
	m := map[string]json.RawMessage{}
	raw, _ := json.Marshal(live)
	_ = json.Unmarshal(raw, &m)
	for k, v := range wc {
		if keys[k] {
			m[k] = v
		}
	}
	raw, _ = json.Marshal(m)
	var out T // a fresh value: decoding onto live would write through its lists and pointers and change it too
	if err := json.Unmarshal(raw, &out); err != nil {
		return live
	}
	return out
}

// payloadOf is the fields of edit that differ from live, as a working copy.
func payloadOf[T any](live, edit T) workCopy {
	lm, em := jsonMap(live), jsonMap(edit)
	wc := workCopy{}
	for k, v := range em {
		if string(lm[k]) != string(v) {
			wc[k] = v
		}
	}
	return wc
}

func jsonMap(v any) map[string]json.RawMessage {
	raw, _ := json.Marshal(v)
	m := map[string]json.RawMessage{}
	_ = json.Unmarshal(raw, &m)
	return m
}

func mergeEdit(live productEdit, wc workCopy) productEdit { return mergeInto(live, wc, editKeys) }

func editPayload(live, edit productEdit) workCopy { return payloadOf(live, edit) }

// rowWithEdit is the row with the edit's fields on it, for showing a merged product.
func rowWithEdit(r dbq.CatalogProduct, e productEdit) dbq.CatalogProduct {
	p := e.params(r.ID)
	r.Name, r.Slug, r.Description, r.SkuPrefix, r.SubBrandID = p.Name, p.Slug, p.Description, p.SkuPrefix, p.SubBrandID
	r.UsesSize, r.UsesColour, r.SeoTitle, r.SeoDescription, r.HsnCode = p.UsesSize, p.UsesColour, p.SeoTitle, p.SeoDescription, p.HsnCode
	r.GstRateBp, r.GstOverRateBp, r.GstBandLimitPaise, r.AmazonAsin = p.GstRateBp, p.GstOverRateBp, p.GstBandLimitPaise, p.AmazonAsin
	r.CountryOfOrigin, r.MakerKind, r.MakerName, r.MakerAddress = p.CountryOfOrigin, p.MakerKind, p.MakerName, p.MakerAddress
	r.NetQuantityCount, r.NetQuantityUnit, r.MadeOn, r.MadeKind = p.NetQuantityCount, p.NetQuantityUnit, p.MadeOn, p.MadeKind
	r.CareName, r.CarePhone, r.CareEmail = p.CareName, p.CarePhone, p.CareEmail
	r.LookbookEnabled, r.SellState = p.LookbookEnabled, p.SellState
	r.Details, r.Questions = p.Details, p.Questions
	r.SizeChartID, r.FitNote, r.Pairs, r.MadeFor = p.SizeChartID, p.FitNote, p.Pairs, p.MadeFor
	return r
}

// resolveImages turns asset ids into pictures (only ones still in the library), in the order given.
func (s *Service) resolveImages(ctx context.Context, ids []string) ([]Image, error) {
	if len(ids) == 0 {
		return []Image{}, nil
	}
	rows, err := s.q.ListImageAssets(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read images: %w", err)
	}
	out := make([]Image, 0, len(rows))
	for _, a := range rows {
		if a.Status != "ready" || a.DeletedAt != nil {
			continue
		}
		out = append(out, Image{
			AssetID: a.ID, Position: len(out), AltText: a.AltText,
			URLOrig640: s.imageURL(a.Variants, 640), ThumbURL: s.imageURL(a.Variants, 320), SmallForGoogle: smallForGoogle(a.Variants),
		})
	}
	return out, nil
}

// Media usage of a working copy's pictures: its own field, so the live usage of the same picture stays.
const draftImageField = "draft_image"

func draftImageUsage(productID, assetID, name string) media.Usage {
	return media.Usage{AssetID: assetID, Entity: audit.EntityProduct, EntityID: productID, Field: draftImageField, Label: "Product: " + name + ", unpublished image"}
}

// liveImageIDs lists the ids of the product's live pictures, main first.
func liveImageIDs(ctx context.Context, q *dbq.Queries, productID string) ([]string, error) {
	rows, err := q.ListProductImageIDs(ctx, productID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.AssetID)
	}
	return out, nil
}

// useDraftImages swaps the media usage of a working copy's pictures from the old list to the new one.
func useDraftImages(ctx context.Context, q *dbq.Queries, productID, name string, oldIDs, newIDs []string) error {
	for _, id := range oldIDs {
		if !slices.Contains(newIDs, id) {
			if err := media.Unuse(ctx, q, draftImageUsage(productID, id, name)); err != nil {
				return err
			}
		}
	}
	for _, id := range newIDs {
		if err := media.Use(ctx, q, draftImageUsage(productID, id, name)); err != nil {
			return mediaProblem(err, id)
		}
	}
	return nil
}

// dropDraftImages removes the media usage of a working copy's pictures.
func dropDraftImages(ctx context.Context, q *dbq.Queries, productID, name string, wc workCopy) error {
	ids, _ := wc.strings(keyImages)
	return useDraftImages(ctx, q, productID, name, ids, nil)
}
