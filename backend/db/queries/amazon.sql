-- Amazon vs store check (S5d).

-- name: AmazonStoreSizes :many
-- Every live size of every published product, as the store shows it now: the live price columns, the price
-- row in force (for the sale window) and the stock a shopper can buy.
SELECT p.id AS product_id, p.name AS product_name, p.amazon_asin,
       v.id AS variant_id, v.sku, v.amazon_sku, v.size, v.colour, v.position,
       v.price_paise, v.mrp_paise,
       COALESCE(ep.kind, '')::text AS price_kind, 
       -- Dates as UTC text ("" when none): the function's columns carry no type for sqlc.
       COALESCE(to_char(ep.starts_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '')::text AS price_starts_at,
       COALESCE(to_char(ep.ends_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '')::text AS price_ends_at,
       greatest(v.stock_on_hand - COALESCE((
         SELECT sum(sr.quantity) FROM catalog.stock_reservations sr
         WHERE sr.variant_id = v.id AND sr.status = 'active' AND sr.expires_at > now()), 0), 0)::int AS available
FROM catalog.products p
JOIN catalog.variants v ON v.product_id = p.id AND v.status = 'active'
LEFT JOIN LATERAL catalog.effective_price(v.id, now()) AS ep(price_paise, mrp_paise, kind, starts_at, ends_at) ON true
WHERE p.status = 'active' AND p.deleted_at IS NULL AND p.published_version > 0
ORDER BY p.name, p.id, v.position;

-- name: InsertAmazonCheck :one
INSERT INTO catalog.amazon_checks (source, file_name, status, listings, products, differing, error, created_by, created_by_name)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, created_at;

-- name: InsertAmazonCheckItem :exec
INSERT INTO catalog.amazon_check_items (check_id, product_id, variant_id, sku, size_label, state, store, amazon, differences)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: LatestAmazonCheck :one
SELECT * FROM catalog.amazon_checks WHERE status = 'done' ORDER BY created_at DESC LIMIT 1;

-- name: GetAmazonCheck :one
SELECT * FROM catalog.amazon_checks WHERE id = $1;

-- name: ListAmazonChecks :many
SELECT * FROM catalog.amazon_checks ORDER BY created_at DESC LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(page_offset);

-- name: CountAmazonChecks :one
SELECT count(*)::int FROM catalog.amazon_checks;

-- name: ListAmazonCheckItems :many
-- Every size of one check with its product's current name, for the products list.
SELECT i.product_id, COALESCE(p.name, 'Removed product')::text AS product_name, p.amazon_asin,
       i.variant_id, i.sku, i.size_label, i.state, i.differences
FROM catalog.amazon_check_items i
LEFT JOIN catalog.products p ON p.id = i.product_id
WHERE i.check_id = $1
ORDER BY product_name, i.product_id, i.sku;

-- name: ProductAmazonCheckItems :many
SELECT * FROM catalog.amazon_check_items WHERE check_id = $1 AND product_id = $2 ORDER BY sku;

-- name: ProductAmazonHistory :many
-- The product's checks, newest first, like a git log.
SELECT c.id, c.source, c.file_name, c.created_by_name, c.created_at,
       count(*) FILTER (WHERE i.state = 'differs')::int AS differing_sizes,
       count(*) FILTER (WHERE i.state = 'not_on_amazon')::int AS missing_sizes,
       count(*)::int AS sizes
FROM catalog.amazon_checks c
JOIN catalog.amazon_check_items i ON i.check_id = c.id AND i.product_id = $1
WHERE c.status = 'done'
GROUP BY c.id
ORDER BY c.created_at DESC
LIMIT 50;

-- name: DeleteOldAmazonChecks :execrows
DELETE FROM catalog.amazon_checks WHERE created_at < $1;

-- name: SetVariantAmazonSKU :exec
UPDATE catalog.variants SET amazon_sku = sqlc.narg(amazon_sku), updated_at = now() WHERE id = $1;

-- name: LockVariantForAmazonSKU :one
SELECT v.id, v.sku, v.amazon_sku, v.product_id, p.name AS product_name
FROM catalog.variants v JOIN catalog.products p ON p.id = v.product_id
WHERE v.id = $1 AND p.deleted_at IS NULL
FOR UPDATE OF v;

-- name: LastAmazonAPICheckAt :one
-- When Amazon was last read through the API ('epoch' when never).
SELECT COALESCE(max(created_at), 'epoch'::timestamptz)::timestamptz AS at FROM catalog.amazon_checks WHERE source = 'api';

-- name: ProductAmazonSKUs :many
-- Each size's Amazon SKU setting now ("" when it uses ours).
SELECT id, COALESCE(amazon_sku, '')::text AS amazon_sku FROM catalog.variants WHERE product_id = $1;
