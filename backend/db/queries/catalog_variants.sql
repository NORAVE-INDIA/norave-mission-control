-- Product list ---------------------------------------------------------------

-- name: ListProducts :many
-- One row per product with its variant totals. Filters are optional (NULL means all). total_rows is the
-- number of products that match, before paging. Sorting is one CASE per sort, each of a single type.
SELECT p.id, p.name, p.slug, p.status, COALESCE(sb.name, '')::text AS sub_brand_name,
       p.updated_at, p.created_at, p.deleted_at, p.sell_state, p.made_for,
       COALESCE(img.variants, '[]'::jsonb) AS image_variants,
       s.variant_count, s.price_min, s.price_max, s.on_sale, s.available_total, s.stock_state,
       COALESCE(cats.names, '{}')::text[] AS category_names,
       count(*) OVER ()::bigint AS total_rows
FROM catalog.products p
LEFT JOIN catalog.sub_brands sb ON sb.id = p.sub_brand_id
-- The categories not in the trash whose list the team sees now holds the product: the unpublished list when the
-- category has one, as on the product page (E3a). names leaves out archived ones and is NULL when there are none.
LEFT JOIN LATERAL (
  SELECT array_agg(c.name ORDER BY c.position, c.id) FILTER (WHERE c.status <> 'archived') AS names, array_agg(c.id) AS ids
  FROM catalog.collections c
  LEFT JOIN catalog.entity_drafts d ON d.entity = 'collection' AND d.entity_id = c.id
  WHERE c.deleted_at IS NULL
    AND COALESCE(CASE WHEN jsonb_exists(d.payload, 'product_ids') THEN d.payload->'product_ids' @> to_jsonb(p.id::text) END,
                 EXISTS (SELECT 1 FROM catalog.collection_products cp WHERE cp.collection_id = c.id AND cp.product_id = p.id))
) cats ON true
LEFT JOIN LATERAL (
  SELECT a.variants FROM catalog.product_images pi JOIN catalog.media_assets a ON a.id = pi.asset_id
  WHERE pi.product_id = p.id AND pi.position = 0
) img ON true
CROSS JOIN LATERAL (
  SELECT count(*)::int AS variant_count,
         COALESCE(min(x.price), 0)::bigint AS price_min,
         COALESCE(max(x.price), 0)::bigint AS price_max,
         COALESCE(bool_or(x.kind = 'sale'), false)::boolean AS on_sale,
         COALESCE(sum(x.available), 0)::int AS available_total,
         (CASE WHEN count(*) = 0 THEN 'no_variants'
               WHEN count(*) FILTER (WHERE x.state = 'none') = count(*) THEN 'none'
               WHEN count(*) FILTER (WHERE x.state <> 'ok') > 0 THEN 'low'
               ELSE 'ok' END)::text AS stock_state
  FROM (
    SELECT y.price, y.kind, y.available, catalog.stock_state(y.available, y.threshold) AS state
    FROM (
      SELECT ep.price_paise::bigint AS price, COALESCE(ep.kind::text, '')::text AS kind, v.low_stock_threshold AS threshold,
             greatest(v.stock_on_hand - COALESCE((
               SELECT sum(sr.quantity) FROM catalog.stock_reservations sr
               WHERE sr.variant_id = v.id AND sr.status = 'active' AND sr.expires_at > now()), 0), 0)::int AS available
      FROM catalog.variants v
      -- The price on at Mission Control's own time, the clock a new price starts from, so a price just set always shows.
      LEFT JOIN LATERAL catalog.effective_price(v.id, sqlc.arg(at)::timestamptz) AS ep(price_paise, mrp_paise, kind, starts_at, ends_at) ON true
      WHERE v.product_id = p.id AND v.status = 'active'
    ) y
  ) x
) s
WHERE ((sqlc.arg(trashed)::boolean AND p.deleted_at IS NOT NULL) OR (NOT sqlc.arg(trashed)::boolean AND p.deleted_at IS NULL))
  AND (sqlc.narg(status)::text IS NULL OR p.status = sqlc.narg(status)::text)
  AND (sqlc.narg(q)::text IS NULL
       OR p.name ILIKE '%' || sqlc.narg(q)::text || '%'
       OR p.slug ILIKE '%' || sqlc.narg(q)::text || '%'
       OR EXISTS (SELECT 1 FROM catalog.variants v2 WHERE v2.product_id = p.id AND v2.sku ILIKE '%' || sqlc.narg(q)::text || '%'))
  AND (sqlc.narg(sub_brand)::uuid IS NULL OR p.sub_brand_id = sqlc.narg(sub_brand)::uuid)
  -- In the category's list the team sees now, the same rule as the Category column.
  AND (sqlc.narg(collection)::uuid IS NULL OR sqlc.narg(collection)::uuid = ANY(cats.ids))
  AND (NOT sqlc.arg(no_category)::boolean OR cats.names IS NULL)
  AND (sqlc.narg(stock)::text IS NULL OR s.stock_state = sqlc.narg(stock)::text)
  -- One side of the store shows its own pieces and everyone's; everyone alone lists the ones on both.
  AND (sqlc.narg(made_for)::text IS NULL OR p.made_for IN (sqlc.narg(made_for)::text, 'everyone'))
ORDER BY
  (CASE WHEN sqlc.arg(sort)::text = 'updated' THEN p.updated_at END) DESC,
  (CASE WHEN sqlc.arg(sort)::text = 'created' THEN p.created_at END) DESC,
  (CASE WHEN sqlc.arg(sort)::text = 'name' THEN lower(p.name) END) ASC,
  (CASE WHEN sqlc.arg(sort)::text = 'name_desc' THEN lower(p.name) END) DESC,
  (CASE WHEN sqlc.arg(sort)::text = 'stock' THEN s.available_total END) ASC,
  lower(p.name), p.id
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- Variants ---------------------------------------------------------------------

-- name: ListProductVariants :many
-- Every variant of a product, archived last, with the units held by carts, its active barcode and how many labels
-- it has had printed (S17c).
SELECT v.id, v.sku, v.size, v.colour, v.status, v.position, v.low_stock_threshold, v.stock_on_hand,
       COALESCE((SELECT sum(sr.quantity) FROM catalog.stock_reservations sr
                 WHERE sr.variant_id = v.id AND sr.status = 'active' AND sr.expires_at > now()), 0)::int AS reserved,
       b.code AS barcode, b.kind AS barcode_kind,
       COALESCE((SELECT sum(lp.copies) FROM catalog.label_prints lp WHERE lp.variant_id = v.id), 0)::int AS labels_printed
FROM catalog.variants v
LEFT JOIN catalog.barcodes b ON b.variant_id = v.id AND b.status = 'active'
WHERE v.product_id = $1
ORDER BY (v.status = 'archived'), v.position, v.created_at, v.id;

-- name: ListProductPriceRows :many
-- Price rows of a product's variants that are not cancelled and not over: the open regular price,
-- scheduled changes and live or scheduled sales. The service picks the price in force from these.
SELECT vp.variant_id, vp.kind, vp.price_paise, vp.mrp_paise, vp.starts_at, vp.ends_at
FROM catalog.variant_prices vp JOIN catalog.variants v ON v.id = vp.variant_id
WHERE v.product_id = $1 AND vp.cancelled_at IS NULL AND (vp.ends_at IS NULL OR vp.ends_at > now())
ORDER BY vp.variant_id, vp.starts_at;

-- name: LockVariant :one
-- The variant with its product, locking the variant row.
SELECT v.id, v.product_id, v.sku, v.size, v.colour, v.status, v.low_stock_threshold, v.stock_on_hand,
       v.price_paise, v.mrp_paise, p.status AS product_status, p.deleted_at AS product_deleted_at, p.name AS product_name
FROM catalog.variants v JOIN catalog.products p ON p.id = v.product_id
WHERE v.id = $1 FOR UPDATE OF v;

-- name: LockVariants :many
-- Several variants, locked in id order so two staff never wait on each other in a circle.
SELECT v.id, v.product_id, v.sku, v.status, v.price_paise, v.mrp_paise
FROM catalog.variants v
WHERE v.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY v.id FOR UPDATE OF v;

-- name: ListVariantsForOrder :many
SELECT id FROM catalog.variants WHERE product_id = $1 AND status = 'active' ORDER BY position, created_at, id;

-- name: ListProductVariantKeys :many
-- Every variant of the product, archived too, for generating combinations.
SELECT id, sku, size, colour, status, position FROM catalog.variants WHERE product_id = $1 ORDER BY position, created_at, id;

-- name: ExistingSkus :many
SELECT sku FROM catalog.variants WHERE sku = ANY(sqlc.arg(skus)::text[]);

-- name: InsertVariant :one
INSERT INTO catalog.variants (product_id, sku, size, colour, position, low_stock_threshold)
VALUES (sqlc.arg(product_id), sqlc.arg(sku), sqlc.arg(size), sqlc.arg(colour), sqlc.arg(position), sqlc.arg(low_stock_threshold))
RETURNING id;

-- name: UpdateVariantFields :exec
UPDATE catalog.variants SET low_stock_threshold = sqlc.arg(low_stock_threshold), status = sqlc.arg(status)
WHERE id = sqlc.arg(id);

-- name: SetVariantPosition :exec
UPDATE catalog.variants SET position = sqlc.arg(position) WHERE id = sqlc.arg(id);

-- name: VariantActiveCombo :one
-- Is there another active variant with this size and colour?
SELECT count(*)::int FROM catalog.variants
WHERE product_id = sqlc.arg(product_id) AND status = 'active' AND id <> sqlc.arg(except_id)
  AND lower(size) = lower(sqlc.arg(size)::text) AND lower(colour) = lower(sqlc.arg(colour)::text);

-- name: VariantHeldStock :one
SELECT COALESCE(sum(quantity), 0)::int FROM catalog.stock_reservations
WHERE variant_id = $1 AND status = 'active' AND expires_at > now();

-- Prices -------------------------------------------------------------------------

-- name: ListLivePriceRows :many
-- Rows that are not cancelled and not yet over, oldest start first. Used to check a new price against.
SELECT id, kind, price_paise, mrp_paise, starts_at, ends_at FROM catalog.variant_prices
WHERE variant_id = $1 AND cancelled_at IS NULL
ORDER BY starts_at, created_at, id;

-- name: PriceRowsByRequestKey :many
SELECT id, variant_id, kind, price_paise, mrp_paise, starts_at, ends_at, note, created_at
FROM catalog.variant_prices
WHERE request_key = sqlc.arg(request_key) AND variant_id = ANY(sqlc.arg(variant_ids)::uuid[])
ORDER BY variant_id;

-- name: InsertVariantPrice :one
INSERT INTO catalog.variant_prices (variant_id, kind, price_paise, mrp_paise, starts_at, ends_at, note, created_by, request_key)
VALUES (sqlc.arg(variant_id), sqlc.arg(kind), sqlc.arg(price_paise), sqlc.arg(mrp_paise), sqlc.arg(starts_at),
        sqlc.narg(ends_at), sqlc.narg(note), sqlc.narg(created_by), sqlc.narg(request_key))
RETURNING id, variant_id, kind, price_paise, mrp_paise, starts_at, ends_at, note, created_at;

-- name: SetPriceEnd :exec
UPDATE catalog.variant_prices SET ends_at = sqlc.narg(ends_at) WHERE id = sqlc.arg(id);

-- name: CancelPriceRow :exec
UPDATE catalog.variant_prices SET cancelled_at = now(), cancelled_by = sqlc.narg(by) WHERE id = sqlc.arg(id) AND cancelled_at IS NULL;

-- name: LockPriceRow :one
-- A price row with its variant and product, locking the variant first (same order as every price write).
SELECT vp.id, vp.variant_id, vp.kind, vp.price_paise, vp.mrp_paise, vp.starts_at, vp.ends_at, vp.cancelled_at,
       v.sku, v.product_id, p.name AS product_name, p.status AS product_status, p.deleted_at AS product_deleted_at
FROM catalog.variant_prices vp
JOIN catalog.variants v ON v.id = vp.variant_id
JOIN catalog.products p ON p.id = v.product_id
WHERE vp.id = $1;

-- name: SetFirstLivePrice :exec
-- The one S5a write to the live columns: the very first regular price of a variant, only while they are empty.
UPDATE catalog.variants SET price_paise = sqlc.arg(price_paise), mrp_paise = sqlc.arg(mrp_paise)
WHERE id = sqlc.arg(id) AND price_paise IS NULL;

-- name: ListVariantPrices :many
SELECT vp.id, vp.kind, vp.price_paise, vp.mrp_paise, vp.starts_at, vp.ends_at, vp.note, vp.created_at, vp.cancelled_at,
       COALESCE(u.full_name, CASE WHEN vp.created_by IS NOT NULL THEN 'Former team member' END, '')::text AS created_by_name,
       (CASE WHEN vp.cancelled_at IS NOT NULL THEN 'cancelled'
             WHEN vp.starts_at > now() THEN 'scheduled'
             WHEN vp.ends_at IS NOT NULL AND vp.ends_at <= now() THEN 'ended'
             ELSE 'current' END)::text AS status
FROM catalog.variant_prices vp
LEFT JOIN admin.staff_users u ON u.id = vp.created_by
WHERE vp.variant_id = sqlc.arg(variant_id)
ORDER BY vp.starts_at DESC, vp.created_at DESC, vp.id
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: CountVariantPrices :one
SELECT count(*) FROM catalog.variant_prices WHERE variant_id = $1;

-- Stock ----------------------------------------------------------------------------

-- name: MovementByRequestKey :one
SELECT delta FROM catalog.stock_movements WHERE variant_id = sqlc.arg(variant_id) AND request_key = sqlc.arg(request_key);

-- name: AdjustStock :one
SELECT r.stock_on_hand::int AS stock_on_hand, r.delta::int AS delta FROM catalog.adjust_stock(
  sqlc.arg(variant_id)::uuid, sqlc.arg(mode)::text, sqlc.arg(quantity)::int, sqlc.arg(reason)::text,
  sqlc.arg(actor)::text, sqlc.narg(note)::text, sqlc.narg(request_key)::uuid) AS r(stock_on_hand, delta);

-- name: ListStockMovements :many
SELECT id, delta, reason, actor, note, order_id, created_at FROM catalog.stock_movements
WHERE variant_id = sqlc.arg(variant_id)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: CountStockMovements :one
SELECT count(*) FROM catalog.stock_movements WHERE variant_id = $1;

-- name: VariantStockNumbers :one
SELECT v.stock_on_hand, v.low_stock_threshold,
       COALESCE((SELECT sum(sr.quantity) FROM catalog.stock_reservations sr
                 WHERE sr.variant_id = v.id AND sr.status = 'active' AND sr.expires_at > now()), 0)::int AS reserved
FROM catalog.variants v WHERE v.id = $1;

-- name: SetVariantStatus :exec
UPDATE catalog.variants SET status = sqlc.arg(status) WHERE id = sqlc.arg(id);

-- name: VariantProductID :one
-- The product a variant belongs to, read without a lock, so the product can be locked before the variant.
SELECT product_id FROM catalog.variants WHERE id = $1;

-- name: SizesWithStockOf :many
-- The live sizes of these products that hold stock: a stock count offers the ones not scanned, to count as none.
SELECT v.id, v.sku, v.size, v.colour, v.stock_on_hand, p.name AS product_name
FROM catalog.variants v JOIN catalog.products p ON p.id = v.product_id
WHERE v.product_id = ANY(sqlc.arg(product_ids)::uuid[]) AND v.status = 'active' AND v.stock_on_hand > 0 AND p.deleted_at IS NULL
ORDER BY p.name, v.position, v.id;
