package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// A snapshot is the content of one version: every field of the table in publish.ProductFields (or
// publish.CollectionFields) by its API name, plus a few display only extras (sub brand name, variant list,
// alt texts, product names). It never holds a secret.

// productSnapshot builds the snapshot of a product from its fields, pictures and variants.
func productSnapshot(edit productEdit, imgs []Image, looks []Look, subBrandName string, variants []Variant) map[string]any {
	m := toMap(edit)
	ids := make([]string, 0, len(imgs))
	alts := map[string]string{}
	for _, i := range imgs {
		ids = append(ids, i.AssetID)
		alts[i.AssetID] = i.AltText
	}
	m[keyImages], m["image_alts"], m["sub_brand_name"] = ids, alts, subBrandName
	m["sell_state_name"] = sellStateName(edit.SellState)
	m["made_for_name"] = madeForName(edit.MadeFor)
	m["details_text"], m["questions_text"] = detailsText(edit.Details), questionsText(edit.Questions)
	lookSnapshotFields(m, looks)
	list := make([]map[string]any, 0, len(variants))
	for _, v := range variants {
		item := map[string]any{"sku": v.SKU, "size": v.Size, "colour": v.Colour, "status": v.Status}
		if v.Price != nil {
			item["price_paise"], item["mrp_paise"] = v.Price.PricePaise, v.Price.MRPPaise
		}
		list = append(list, item)
	}
	m["variants"] = list
	return m
}

func toMap(v any) map[string]any {
	raw, _ := json.Marshal(v)
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	return m
}

// contentSnapshot reads the product as it is now: the live row, or with merge the live row under its working
// copy. It is what a diff, a publish and a restore compare.
func (s *Service) contentSnapshot(ctx context.Context, id string, merge bool) (map[string]any, error) {
	row, err := s.q.GetProduct(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read product: %w", err)
	}
	edit := editFromRow(row)
	var wc workCopy
	if merge {
		var has bool
		if wc, has, err = s.loadWorkCopy(ctx, entityProduct, id); err != nil {
			return nil, err
		}
		if has {
			edit = mergeEdit(edit, wc)
		}
	}
	ids, ok := wc.strings(keyImages)
	if !ok {
		if ids, err = liveImageIDs(ctx, s.q, id); err != nil {
			return nil, err
		}
	}
	imgs, err := s.resolveImages(ctx, ids)
	if err != nil {
		return nil, err
	}
	rawLooks, ok := wc.looks()
	if !ok {
		if rawLooks, err = liveLooks(ctx, s.q, id); err != nil {
			return nil, err
		}
	}
	looks, err := s.lookViews(ctx, rawLooks)
	if err != nil {
		return nil, err
	}
	sub := ""
	if edit.SubBrandID != "" {
		if sub, err = s.q.GetProductSubBrandName(ctx, edit.SubBrandID); err != nil && !noRows(err) {
			return nil, err
		}
	}
	vs, err := s.variantViews(ctx, id)
	if err != nil {
		return nil, err
	}
	m := productSnapshot(edit, imgs, looks, sub, vs)
	if edit.SizeChartID != "" {
		c, err := s.q.GetSizeChart(ctx, edit.SizeChartID)
		if err != nil && !noRows(err) {
			return nil, err
		}
		m["size_chart_name"] = c.Name // empty when the chart is gone
	}
	picks, err := s.pairPicks(ctx, listOf(edit.Pairs))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(picks))
	for _, p := range picks {
		names = append(names, p.Name)
	}
	m["pairs_names"] = strings.Join(names, ", ") // the history names the picks, not their ids
	return m, nil
}

// collectionSnapshot builds the snapshot of a collection.
func collectionSnapshot(e collectionEdit, coverAlt string, productIDs []string, names map[string]string) map[string]any {
	return map[string]any{
		"name": e.Name, "slug": e.Slug, "description": e.Description, "seo_title": e.SEOTitle, "seo_description": e.SEODescription,
		keyCover: e.CoverAssetID, "cover_alt": coverAlt, keyProductIDs: productIDs, "product_names": names,
	}
}

// encodeSnapshot turns a snapshot into JSON, or 422 TOO_LARGE.
func encodeSnapshot(snap map[string]any) ([]byte, error) {
	raw, err := publish.Encode(snap)
	if err != nil {
		return nil, tooLarge()
	}
	return raw, nil
}

// changedKeys lists the field keys that differ between two snapshots, in table order.
func changedKeys(fields []publish.Field, before, after map[string]any) []string {
	out := []string{}
	for _, c := range publish.Diff(fields, before, after).Changes {
		out = append(out, c.Field)
	}
	return out
}

// loadVersion reads a stored version, or 404 VERSION_NOT_FOUND.
func (s *Service) loadVersion(ctx context.Context, entity, id string, n int) (dbq.GetPublishVersionRow, map[string]any, error) {
	v, err := s.q.GetPublishVersion(ctx, dbq.GetPublishVersionParams{Entity: entity, EntityID: id, Version: int32(n)}) //nolint:gosec // checked by the handler
	if noRows(err) {
		return v, nil, versionNotFound()
	}
	if err != nil {
		return v, nil, err
	}
	snap, err := publish.Decode(v.Snapshot)
	return v, snap, err
}
