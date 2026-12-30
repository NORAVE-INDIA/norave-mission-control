-- Sub brands -------------------------------------------------------------

-- name: ListSubBrands :many
SELECT sb.id, sb.name,
       (SELECT count(*) FROM catalog.products p WHERE p.sub_brand_id = sb.id AND p.deleted_at IS NULL)::int AS product_count
FROM catalog.sub_brands sb
WHERE sb.deleted_at IS NULL
ORDER BY lower(sb.name), sb.id;

-- name: InsertSubBrand :one
INSERT INTO catalog.sub_brands (name) VALUES (sqlc.arg(name)) RETURNING id, name;

-- name: LockSubBrand :one
SELECT id, name FROM catalog.sub_brands WHERE id = $1 AND deleted_at IS NULL FOR UPDATE;

-- name: ShareSubBrand :one
-- A product that picks a sub brand holds it so a delete running at the same time waits.
SELECT id, name FROM catalog.sub_brands WHERE id = $1 AND deleted_at IS NULL FOR SHARE;

-- name: RenameSubBrand :exec
UPDATE catalog.sub_brands SET name = sqlc.arg(name) WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: CountProductsUsingSubBrand :one
SELECT count(*)::int FROM catalog.products WHERE sub_brand_id = $1 AND deleted_at IS NULL;

-- name: SoftDeleteSubBrand :exec
UPDATE catalog.sub_brands SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL;

-- Slugs ------------------------------------------------------------------

-- name: LockSlugs :exec
-- Serialises every change of a web address of one kind (products or collections).
SELECT pg_advisory_xact_lock(hashtext(sqlc.arg(lock_key)::text));

-- name: ProductSlugLive :one
SELECT id FROM catalog.products WHERE slug = $1 AND deleted_at IS NULL LIMIT 1;

-- name: ProductSlugHistoryOwner :one
SELECT product_id FROM catalog.product_slug_history WHERE old_slug = $1;

-- name: InsertProductSlugHistory :exec
INSERT INTO catalog.product_slug_history (old_slug, product_id) VALUES (sqlc.arg(old_slug), sqlc.arg(product_id))
ON CONFLICT (old_slug) DO NOTHING;

-- name: DeleteProductSlugHistory :exec
DELETE FROM catalog.product_slug_history WHERE old_slug = sqlc.arg(old_slug) AND product_id = sqlc.arg(product_id);

-- name: ListProductSlugHistory :many
SELECT old_slug, created_at FROM catalog.product_slug_history WHERE product_id = $1 ORDER BY created_at DESC, old_slug;

-- Products ---------------------------------------------------------------

-- name: InsertProduct :one
INSERT INTO catalog.products (name, slug, sku_prefix, sub_brand_id)
VALUES (sqlc.arg(name), sqlc.arg(slug), sqlc.narg(sku_prefix), sqlc.narg(sub_brand_id))
RETURNING id;

-- name: GetProduct :one
SELECT * FROM catalog.products WHERE id = $1;

-- name: LockProduct :one
SELECT * FROM catalog.products WHERE id = $1 FOR UPDATE;

-- name: UpdateProduct :exec
-- Every editable column, so the service reads the row, applies the change in Go and writes it back.
UPDATE catalog.products SET
  name = sqlc.arg(name), slug = sqlc.arg(slug), description = sqlc.arg(description),
  sku_prefix = sqlc.narg(sku_prefix), sub_brand_id = sqlc.narg(sub_brand_id),
  uses_size = sqlc.arg(uses_size), uses_colour = sqlc.arg(uses_colour),
  seo_title = sqlc.narg(seo_title), seo_description = sqlc.narg(seo_description),
  hsn_code = sqlc.narg(hsn_code), gst_rate_bp = sqlc.narg(gst_rate_bp), gst_over_rate_bp = sqlc.narg(gst_over_rate_bp),
  gst_band_limit_paise = sqlc.narg(gst_band_limit_paise), amazon_asin = sqlc.narg(amazon_asin),
  country_of_origin = sqlc.arg(country_of_origin), maker_kind = sqlc.narg(maker_kind), maker_name = sqlc.narg(maker_name),
  maker_address = sqlc.narg(maker_address), net_quantity_count = sqlc.narg(net_quantity_count),
  net_quantity_unit = sqlc.narg(net_quantity_unit), made_on = sqlc.narg(made_on)::date, made_kind = sqlc.narg(made_kind),
  care_name = sqlc.narg(care_name), care_phone = sqlc.narg(care_phone), care_email = sqlc.narg(care_email),
  lookbook_enabled = sqlc.arg(lookbook_enabled), sell_state = sqlc.arg(sell_state),
  details = sqlc.arg(details)::jsonb, questions = sqlc.arg(questions)::jsonb,
  size_chart_id = sqlc.narg(size_chart_id)::uuid, fit_note = sqlc.arg(fit_note), pairs = sqlc.arg(pairs)::uuid[],
  made_for = sqlc.arg(made_for),
  version = version + 1
WHERE id = sqlc.arg(id);

-- name: TouchProduct :exec
UPDATE catalog.products SET updated_at = now() WHERE id = $1;

-- name: SoftDeleteProduct :exec
UPDATE catalog.products SET deleted_at = now(), deleted_by = sqlc.narg(by) WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: RestoreProduct :exec
UPDATE catalog.products SET deleted_at = NULL, deleted_by = NULL, slug = sqlc.arg(slug), sub_brand_id = sqlc.narg(sub_brand_id) WHERE id = sqlc.arg(id) AND deleted_at IS NOT NULL;

-- name: DuplicateProduct :one
-- Same text, tax, legal and SEO fields, details and questions, size chart, fit note, Wear it with picks and Made for (the sub brand is passed in, the service drops one that was deleted). No prefix, ASIN, variants, prices or stock.
-- A version for the other side of the store (for_side) keeps no search words, size chart, fit note or picks: those were about the first one.
INSERT INTO catalog.products (
  name, slug, description, sub_brand_id, uses_size, uses_colour, seo_title, seo_description, hsn_code, gst_rate_bp,
  gst_over_rate_bp, gst_band_limit_paise, country_of_origin, maker_kind, maker_name, maker_address,
  net_quantity_count, net_quantity_unit, made_on, made_kind, care_name, care_phone, care_email, details, questions, size_chart_id, fit_note, pairs, made_for)
SELECT sqlc.arg(name), sqlc.arg(slug), s.description, sqlc.narg(sub_brand_id)::uuid, s.uses_size, s.uses_colour,
  CASE WHEN sqlc.arg(for_side)::text = '' THEN s.seo_title END, CASE WHEN sqlc.arg(for_side)::text = '' THEN s.seo_description END,
  s.hsn_code, s.gst_rate_bp, s.gst_over_rate_bp, s.gst_band_limit_paise, s.country_of_origin, s.maker_kind, s.maker_name, s.maker_address,
  s.net_quantity_count, s.net_quantity_unit, s.made_on, s.made_kind, s.care_name, s.care_phone, s.care_email, s.details, s.questions,
  CASE WHEN sqlc.arg(for_side)::text = '' THEN s.size_chart_id END, CASE WHEN sqlc.arg(for_side)::text = '' THEN s.fit_note ELSE '' END,
  CASE WHEN sqlc.arg(for_side)::text = '' THEN s.pairs ELSE '{}'::uuid[] END, COALESCE(NULLIF(sqlc.arg(for_side)::text, ''), s.made_for)
FROM catalog.products s WHERE s.id = sqlc.arg(source_id)
RETURNING id;

-- name: CopyProductOptions :exec
-- Colours only (no_sizes) for a version for the other side of the store, which has its own sizes.
INSERT INTO catalog.product_options (product_id, kind, value, position)
SELECT sqlc.arg(new_id), o.kind, o.value, o.position FROM catalog.product_options o WHERE o.product_id = sqlc.arg(source_id) AND (o.kind <> 'size' OR NOT sqlc.arg(no_sizes)::boolean);

-- name: CountProductVariants :one
-- Every variant counts, archived ones too: the prefix stays once a SKU was made from it.
SELECT count(*)::int FROM catalog.variants WHERE product_id = $1;

-- name: CountActiveVariantsWithSize :one
SELECT count(*)::int FROM catalog.variants WHERE product_id = $1 AND status = 'active' AND size <> '';

-- name: CountActiveVariantsWithColour :one
SELECT count(*)::int FROM catalog.variants WHERE product_id = $1 AND status = 'active' AND colour <> '';

-- name: ProductHeldStock :one
-- Units held by carts right now on any variant of the product.
SELECT COALESCE(sum(sr.quantity), 0)::int
FROM catalog.stock_reservations sr JOIN catalog.variants v ON v.id = sr.variant_id
WHERE v.product_id = $1 AND sr.status = 'active' AND sr.expires_at > now();

-- Product images ----------------------------------------------------------

-- name: ListProductImages :many
SELECT pi.asset_id, pi.position, a.alt_text, a.variants
FROM catalog.product_images pi JOIN catalog.media_assets a ON a.id = pi.asset_id
WHERE pi.product_id = $1 ORDER BY pi.position;

-- name: DeleteProductImages :exec
DELETE FROM catalog.product_images WHERE product_id = $1;

-- name: InsertProductImage :exec
INSERT INTO catalog.product_images (product_id, asset_id, position) VALUES (sqlc.arg(product_id), sqlc.arg(asset_id), sqlc.arg(position));

-- name: ListProductImageIDs :many
SELECT asset_id, position FROM catalog.product_images WHERE product_id = $1 ORDER BY position;

-- name: RelabelMediaUsage :exec
-- A rename rewrites the label only. A trashed image that is still used keeps working.
UPDATE catalog.media_usages SET label = sqlc.arg(label)
WHERE asset_id = sqlc.arg(asset_id) AND entity = sqlc.arg(entity) AND entity_id = sqlc.arg(entity_id) AND field = sqlc.arg(field);

-- name: DropUnusableProductImages :many
-- Used on restore: removes the rows of images that are in the trash or gone, and returns their ids.
DELETE FROM catalog.product_images pi
USING catalog.media_assets a
WHERE pi.product_id = $1 AND a.id = pi.asset_id AND (a.deleted_at IS NOT NULL OR a.status <> 'ready')
RETURNING pi.asset_id;

-- Product options ---------------------------------------------------------

-- name: ListProductOptions :many
SELECT kind, value FROM catalog.product_options WHERE product_id = $1 ORDER BY kind, position, id;

-- name: DeleteProductOptions :exec
DELETE FROM catalog.product_options WHERE product_id = $1;

-- name: InsertProductOption :exec
INSERT INTO catalog.product_options (product_id, kind, value, position)
VALUES (sqlc.arg(product_id), sqlc.arg(kind), sqlc.arg(value), sqlc.arg(position));

-- Reading a product ---------------------------------------------------------

-- name: ListProductCollections :many
SELECT c.id, c.name, c.status::text AS status FROM catalog.collection_products cp JOIN catalog.collections c ON c.id = cp.collection_id
WHERE cp.product_id = $1 AND c.deleted_at IS NULL ORDER BY c.position, c.id;

-- name: ProductCategories :many
-- Every category not in the trash, with whether this product is in it on the store (live_in) and in the list the
-- team sees now (shown_in: the unpublished list when the category has one), for the product page (E2b).
SELECT c.id, c.name, c.status::text AS status,
       EXISTS (SELECT 1 FROM catalog.collection_products cp WHERE cp.collection_id = c.id AND cp.product_id = sqlc.arg(product_id)::uuid)::boolean AS live_in,
       COALESCE(CASE WHEN jsonb_exists(d.payload, 'product_ids') THEN d.payload->'product_ids' @> to_jsonb(sqlc.arg(product_id)::text) END,
                EXISTS (SELECT 1 FROM catalog.collection_products cp WHERE cp.collection_id = c.id AND cp.product_id = sqlc.arg(product_id)::uuid))::boolean AS shown_in
  FROM catalog.collections c
  LEFT JOIN catalog.entity_drafts d ON d.entity = 'collection' AND d.entity_id = c.id
 WHERE c.deleted_at IS NULL
 ORDER BY c.position, c.id;

-- name: GetProductSubBrandName :one
SELECT name FROM catalog.sub_brands WHERE id = $1;

-- name: ProductMadeMonth :one
SELECT COALESCE(to_char(made_on, 'YYYY-MM'), '')::text FROM catalog.products WHERE id = $1;

-- name: SetProductUses :exec
-- Generating variants records which options the product uses. It is not an edit of the product, so no version bump.
UPDATE catalog.products SET uses_size = sqlc.arg(uses_size), uses_colour = sqlc.arg(uses_colour) WHERE id = sqlc.arg(id);

-- name: SetProductImagePosition :exec
UPDATE catalog.product_images SET position = sqlc.arg(position) WHERE product_id = sqlc.arg(product_id) AND asset_id = sqlc.arg(asset_id);

-- Lookbook looks (S6a) --------------------------------------------------------

-- name: ListProductLooks :many
SELECT l.asset_id, l.position, l.piece_product_ids, a.alt_text, a.variants
FROM catalog.product_looks l JOIN catalog.media_assets a ON a.id = l.asset_id
WHERE l.product_id = $1 ORDER BY l.position;

-- name: DeleteProductLooks :exec
DELETE FROM catalog.product_looks WHERE product_id = $1;

-- name: InsertProductLook :exec
INSERT INTO catalog.product_looks (product_id, asset_id, position, piece_product_ids)
VALUES (sqlc.arg(product_id), sqlc.arg(asset_id), sqlc.arg(position), sqlc.arg(piece_product_ids)::uuid[]);

-- name: SetProductLookbookEnabled :exec
-- The lookbook switch of a draft. Saved at once like pictures, so no version bump.
UPDATE catalog.products SET lookbook_enabled = sqlc.arg(lookbook_enabled) WHERE id = sqlc.arg(id);

-- name: LookPieceNames :many
-- Names of products that are not deleted, for the pieces of a look.
SELECT id, name FROM catalog.products WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND deleted_at IS NULL;
