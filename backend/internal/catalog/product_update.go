package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// UpdateProduct saves the fields in the patch. The version in the patch must be the current one, so two people
// editing the same product never overwrite each other without being told. A draft is written to its columns;
// a live product's changes go to its working copy and reach the store only when someone publishes.
func (s *Service) UpdateProduct(ctx context.Context, actor Actor, id string, patch ProductPatch) (*Product, error) {
	var name string
	changed := false
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockEditableProduct(ctx, q, id)
		if err != nil {
			return err
		}
		if int32(patch.Version) != row.Version { //nolint:gosec // version is small
			return stale(row.Version)
		}
		wc, has, err := s.with(q).loadWorkCopy(ctx, entityProduct, id)
		if err != nil {
			return err
		}
		if has && row.Status == publish.Draft {
			// An unpublished product keeps its old working copy; the first edit folds it into the columns.
			if row, err = s.foldWorkCopy(ctx, q, actor, row); err != nil {
				return err
			}
			wc, has = nil, false
		}
		live := editFromRow(row)
		before := live
		if has {
			before = mergeEdit(live, wc)
		}
		edit := before
		bad := edit.apply(patch, s.now())
		for field, msg := range CheckGSTBand(edit.GSTRate, edit.GSTOver, edit.BandLimit) {
			if _, taken := bad[field]; !taken {
				bad[field] = msg
			}
		}
		if len(bad) > 0 {
			return fieldsProblem(bad)
		}
		if !MakerMatchesDate(edit.MakerKind, edit.MadeKind) {
			return problem(http.StatusUnprocessableEntity, "MAKER_DATE_MISMATCH", "An importer pairs with import, a manufacturer or packer with manufacture.")
		}
		name = edit.Name
		b, a := diffEdits(before, edit)
		if len(a) == 0 {
			// Nothing changed: no new version, no new updated time, no audit row.
			return nil
		}
		changed = true
		if err := s.checkProductRules(ctx, q, row, before, edit); err != nil {
			return err
		}
		if row.Status == publish.Active {
			next := editPayload(live, edit)
			for k, v := range wc {
				if !editKeys[k] {
					next[k] = v
				}
			}
			if err := saveWorkCopy(ctx, q, actor, entityProduct, id, next, row.PublishedVersion); err != nil {
				return err
			}
			if err := q.BumpProductVersion(ctx, id); err != nil {
				return err
			}
		} else {
			if err := q.UpdateProduct(ctx, edit.params(id)); err != nil {
				return batchOpenOr(fmt.Errorf("update product: %w", err))
			}
			if edit.Name != before.Name {
				if err := relabelImages(ctx, q, id, edit.Name); err != nil {
					return err
				}
				if err := relabelLooks(ctx, q, id, edit.Name); err != nil {
					return err
				}
			}
		}
		b["name"], a["name"] = before.Name, edit.Name
		return record(ctx, q, actor, audit.ActionProductUpdated, audit.EntityProduct, id, b, a)
	})
	if err != nil {
		return nil, err
	}
	if changed {
		slog.InfoContext(ctx, fmt.Sprintf("Product saved by %s: %s", actor.Name, name))
	}
	return s.GetProduct(ctx, id)
}

// checkProductRules holds the rules that need the database: the prefix lock, options in use, the sub brand
// and the web address (with its history).
func (s *Service) checkProductRules(ctx context.Context, q *dbq.Queries, row dbq.CatalogProduct, before, edit productEdit) error {
	if edit.SKUPrefix != before.SKUPrefix {
		n, err := q.CountProductVariants(ctx, row.ID)
		if err != nil {
			return err
		}
		if n > 0 {
			return unprocessable("SKU_PREFIX_LOCKED", "sku_prefix", "The SKU prefix cannot change once variants exist.")
		}
	}
	if before.UsesSize && !edit.UsesSize {
		if n, err := q.CountActiveVariantsWithSize(ctx, row.ID); err != nil {
			return err
		} else if n > 0 {
			return unprocessable("OPTION_IN_USE", "uses_size", "Active variants still use sizes. Archive them first.")
		}
	}
	if before.UsesColour && !edit.UsesColour {
		if n, err := q.CountActiveVariantsWithColour(ctx, row.ID); err != nil {
			return err
		} else if n > 0 {
			return unprocessable("OPTION_IN_USE", "uses_colour", "Active variants still use colours. Archive them first.")
		}
	}
	if edit.SubBrandID != "" && edit.SubBrandID != before.SubBrandID {
		if _, err := q.ShareSubBrand(ctx, edit.SubBrandID); err != nil {
			if noRows(err) {
				return fieldProblem("sub_brand_id", "That sub brand does not exist.")
			}
			return err
		}
	}
	if edit.SizeChartID != "" && edit.SizeChartID != before.SizeChartID {
		if _, err := q.ShareSizeChart(ctx, edit.SizeChartID); err != nil {
			if noRows(err) {
				return fieldProblem("size_chart_id", "That size chart does not exist.")
			}
			return err
		}
	}
	if !slices.Equal(edit.Pairs, before.Pairs) {
		if err := checkPairs(ctx, q, row.ID, edit.Pairs); err != nil {
			return err
		}
	}
	if edit.Slug != before.Slug {
		if row.Status == publish.Active {
			// A live product's new address is only claimed when the change is published.
			return s.checkSlugFree(ctx, q, row.ID, edit.Slug)
		}
		return s.moveSlug(ctx, q, row, edit.Slug)
	}
	return nil
}

// checkSlugFree refuses an address another row uses, without claiming it.
func (s *Service) checkSlugFree(ctx context.Context, q *dbq.Queries, id, slug string) error {
	slugs := productSlugs(q)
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

// moveSlug claims a new web address. A product that was published keeps its old address for redirects, and
// going back to an old address of its own frees that history row.
func (s *Service) moveSlug(ctx context.Context, q *dbq.Queries, row dbq.CatalogProduct, slug string) error {
	slugs := productSlugs(q)
	if err := slugs.lock(ctx, q); err != nil {
		return err
	}
	ok, err := slugs.free(ctx, slug, row.ID)
	if err != nil {
		return err
	}
	if !ok {
		return slugTaken()
	}
	if row.FirstPublishedAt != nil {
		if err := q.InsertProductSlugHistory(ctx, dbq.InsertProductSlugHistoryParams{OldSlug: row.Slug, ProductID: row.ID}); err != nil {
			return err
		}
	}
	return q.DeleteProductSlugHistory(ctx, dbq.DeleteProductSlugHistoryParams{OldSlug: slug, ProductID: row.ID})
}

// relabelImages rewrites the media usage labels after a rename.
func relabelImages(ctx context.Context, q *dbq.Queries, productID, name string) error {
	imgs, err := q.ListProductImageIDs(ctx, productID)
	if err != nil {
		return err
	}
	for _, i := range imgs {
		pos := int(i.Position)
		err := q.RelabelMediaUsage(ctx, dbq.RelabelMediaUsageParams{
			AssetID: i.AssetID, Entity: audit.EntityProduct, EntityID: productID, Field: usageField(pos), Label: imageLabel(name, pos),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// unuseImages takes every picture of a product out of the media usage list.
func unuseImages(ctx context.Context, q *dbq.Queries, productID string) ([]dbq.ListProductImageIDsRow, error) {
	imgs, err := q.ListProductImageIDs(ctx, productID)
	if err != nil {
		return nil, err
	}
	for _, i := range imgs {
		u := media.Usage{AssetID: i.AssetID, Entity: audit.EntityProduct, EntityID: productID, Field: usageField(int(i.Position))}
		if err := media.Unuse(ctx, q, u); err != nil {
			return nil, err
		}
	}
	return imgs, nil
}

// DeleteProduct moves a draft to the trash. Its pictures are freed and its address is released, but its SKUs
// stay reserved forever.
func (s *Service) DeleteProduct(ctx context.Context, actor Actor, id string) error {
	var name string
	var queued []string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockProduct(ctx, q, id)
		if err != nil {
			return err
		}
		if row.Status == publish.Active {
			return notDraft()
		}
		held, err := q.ProductHeldStock(ctx, id)
		if err != nil {
			return err
		}
		if held > 0 {
			return hasReservations()
		}
		if _, err := unuseImages(ctx, q, id); err != nil {
			return err
		}
		if wc, has, err := s.with(q).loadWorkCopy(ctx, entityProduct, id); err != nil {
			return err
		} else if has {
			if err := dropDraftImages(ctx, q, id, row.Name, wc); err != nil {
				return err
			}
			if err := saveWorkCopy(ctx, q, actor, entityProduct, id, nil, 0); err != nil {
				return err
			}
		}
		by := nilIfEmpty(actor.ID)
		if err := q.SoftDeleteProduct(ctx, dbq.SoftDeleteProductParams{ID: id, By: by}); err != nil {
			return err
		}
		if row.PublishedVersion > 0 {
			// A page the store cached before has to go.
			oid, err := enqueueProduct(ctx, q, outbox.ProductDeleted, row.ID, actor.ID, 0)
			if err != nil {
				return err
			}
			queued = append(queued, oid)
		}
		name = row.Name
		return record(ctx, q, actor, audit.ActionProductDeleted, audit.EntityProduct, id, map[string]any{"name": row.Name, "slug": row.Slug}, nil)
	})
	if err != nil {
		return err
	}
	s.dispatch(ctx, queued)
	slog.InfoContext(ctx, fmt.Sprintf("Product moved to trash by %s: %s", actor.Name, name))
	return nil
}

// RestoreInput may carry a new web address for a product whose old one was taken meanwhile.
type RestoreInput struct{ Slug string }

// RestoreProduct brings a product back from the trash. Pictures that are still in the library come back, the
// others are dropped and counted.
func (s *Service) RestoreProduct(ctx context.Context, actor Actor, id string, in RestoreInput) (*Product, error) {
	skipped := 0
	var name string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := q.LockProduct(ctx, id)
		if noRows(err) || (err == nil && row.DeletedAt == nil) {
			return notFound("product in the trash")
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
		slugs := productSlugs(q)
		if err := slugs.lock(ctx, q); err != nil {
			return err
		}
		if ok, err := slugs.free(ctx, slug, id); err != nil {
			return err
		} else if !ok {
			return slugTaken()
		}
		if slug != row.Slug && row.FirstPublishedAt != nil {
			if err := q.InsertProductSlugHistory(ctx, dbq.InsertProductSlugHistoryParams{OldSlug: row.Slug, ProductID: id}); err != nil {
				return err
			}
		}
		if err := q.DeleteProductSlugHistory(ctx, dbq.DeleteProductSlugHistoryParams{OldSlug: slug, ProductID: id}); err != nil {
			return err
		}
		// A sub brand deleted while the product was in the trash is not brought back with it.
		var subBrand *string
		if row.SubBrandID != nil {
			if _, err := q.ShareSubBrand(ctx, *row.SubBrandID); err == nil {
				subBrand = row.SubBrandID
			} else if !noRows(err) {
				return err
			}
		}
		if err := q.RestoreProduct(ctx, dbq.RestoreProductParams{ID: id, Slug: slug, SubBrandID: subBrand}); err != nil {
			return err
		}
		skipped, err = restoreImages(ctx, q, id, row.Name)
		if err != nil {
			return err
		}
		name = row.Name
		return record(ctx, q, actor, audit.ActionProductRestored, audit.EntityProduct, id, nil, map[string]any{"name": row.Name, "slug": slug, "skipped_images": skipped})
	})
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Product restored by %s: %s", actor.Name, name))
	p, err := s.GetProduct(ctx, id)
	if err != nil {
		return nil, err
	}
	p.SkippedImages = skipped
	return p, nil
}

// restoreImages drops the pictures that are gone or in the trash, closes the gaps in the order and records the
// usage of the rest again. It returns how many were dropped.
func restoreImages(ctx context.Context, q *dbq.Queries, productID, name string) (int, error) {
	dropped, err := q.DropUnusableProductImages(ctx, productID)
	if err != nil {
		return 0, err
	}
	imgs, err := q.ListProductImageIDs(ctx, productID)
	if err != nil {
		return 0, err
	}
	for i, img := range imgs {
		if err := q.SetProductImagePosition(ctx, dbq.SetProductImagePositionParams{ProductID: productID, AssetID: img.AssetID, Position: int32(i)}); err != nil { //nolint:gosec // at most 10
			return 0, err
		}
		u := media.Usage{AssetID: img.AssetID, Entity: audit.EntityProduct, EntityID: productID, Field: usageField(i), Label: imageLabel(name, i)}
		if err := media.Use(ctx, q, u); err != nil {
			return 0, mediaProblem(err, img.AssetID)
		}
	}
	return len(dropped), nil
}

// DuplicateProduct makes a new draft from an existing product: same text, tax, legal and SEO fields, options
// and pictures. It has no variants, prices, stock, SKU prefix or ASIN, so SKUs cannot repeat by accident.
// With forSide (men or women) it is that side's own version: named and addressed for it, and with its sizes, size chart,
// fit note, picks and search words still to be chosen, as those are what differs.
func (s *Service) DuplicateProduct(ctx context.Context, actor Actor, id, forSide string) (*Product, error) {
	var newID string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		src, err := q.GetProduct(ctx, id)
		if noRows(err) || (err == nil && src.DeletedAt != nil) {
			return notFound("product")
		}
		if err != nil {
			return err
		}
		if forSide != "" && src.MadeFor == forSide {
			return problem(http.StatusConflict, "WRONG_SIDE", fmt.Sprintf("%s is made for %s already.", src.Name, forSide))
		}
		name, wanted := copyNames(src.Name, src.Slug, forSide)
		slugs := productSlugs(q)
		if err := slugs.lock(ctx, q); err != nil {
			return err
		}
		slug, err := slugs.unique(ctx, wanted)
		if err != nil {
			return err
		}
		// A sub brand that was deleted since is not copied.
		var subBrand *string
		if src.SubBrandID != nil {
			if _, err := q.ShareSubBrand(ctx, *src.SubBrandID); err == nil {
				subBrand = src.SubBrandID
			} else if !noRows(err) {
				return err
			}
		}
		newID, err = q.DuplicateProduct(ctx, dbq.DuplicateProductParams{Name: name, Slug: slug, SourceID: id, SubBrandID: subBrand, ForSide: forSide})
		if err != nil {
			return fmt.Errorf("duplicate product: %w", err)
		}
		if err := q.CopyProductOptions(ctx, dbq.CopyProductOptionsParams{NewID: newID, SourceID: id, NoSizes: forSide != ""}); err != nil {
			return err
		}
		if err := copyImages(ctx, q, id, newID, name); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionProductDuplicated, audit.EntityProduct, newID, nil,
			map[string]any{"from": id, "name": name, "slug": slug, "for": forSide})
	})
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Product duplicated by %s: %s", actor.Name, id))
	return s.GetProduct(ctx, newID)
}

// copyNames is what a copy is called and the address it asks for: "(copy)", or the side it is for, in place of the
// first one's own ("Ranch Boot for men" becomes "Ranch Boot for women").
func copyNames(name, slug, forSide string) (newName, newSlug string) {
	nameEnd, slugEnd := " (copy)", "-copy"
	if forSide != "" {
		nameEnd, slugEnd = " for "+forSide, "-"+forSide
		other := SideMen
		if forSide == SideMen {
			other = SideWomen
		}
		if end := " for " + other; len(name) > len(end) && strings.EqualFold(name[len(name)-len(end):], end) {
			name = name[:len(name)-len(end)]
		}
		slug = strings.TrimSuffix(strings.TrimSuffix(slug, "-"+other), "-for")
	}
	return trimTo(name, 200-len(nameEnd)) + nameEnd, strings.TrimRight(trimTo(slug, MaxSlugLen-len(slugEnd)), "-") + slugEnd
}

// copyImages gives the new product the pictures of the source that are still usable.
func copyImages(ctx context.Context, q *dbq.Queries, fromID, toID, name string) error {
	imgs, err := q.ListProductImages(ctx, fromID)
	if err != nil {
		return err
	}
	pos := 0
	for _, img := range imgs {
		u := media.Usage{AssetID: img.AssetID, Entity: audit.EntityProduct, EntityID: toID, Field: usageField(pos), Label: imageLabel(name, pos)}
		if err := media.Use(ctx, q, u); err != nil {
			if errors.Is(err, media.ErrNotUsable) {
				continue
			}
			return err
		}
		if err := q.InsertProductImage(ctx, dbq.InsertProductImageParams{ProductID: toID, AssetID: img.AssetID, Position: int32(pos)}); err != nil { //nolint:gosec // at most 10
			return err
		}
		pos++
	}
	return nil
}

// trimTo cuts s to at most n bytes without splitting a character.
func trimTo(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !isRuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }
