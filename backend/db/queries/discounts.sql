-- Redeem codes (Phase 7, step 7a): made, changed and switched off by owners and admins; never deleted.

-- name: ListDiscountCodes :many
-- Every code, those on first, newest first, with how many products and sizes a chosen code covers, and the shopper a
-- code is kept for (named while they are still in People).
SELECT c.*, (SELECT count(*) FROM catalog.discount_code_targets t WHERE t.code_id = c.id)::int AS targets,
       COALESCE(p.full_name, '')::text AS for_name, COALESCE(p.email::text, '')::text AS for_email
FROM catalog.discount_codes c
LEFT JOIN commerce.customers p ON p.id = c.for_customer_id AND p.anonymised_at IS NULL
ORDER BY c.active DESC, c.created_at DESC;

-- name: GetDiscountCode :one
SELECT * FROM catalog.discount_codes WHERE id = sqlc.arg(id)::uuid;

-- name: LockDiscountCode :one
SELECT * FROM catalog.discount_codes WHERE id = sqlc.arg(id)::uuid FOR UPDATE;

-- name: DiscountCodeTaken :one
-- Another code, or a code of a batch, already has this text.
SELECT (EXISTS (SELECT 1 FROM catalog.discount_codes WHERE code = sqlc.arg(code)::text AND id <> sqlc.arg(id)::uuid)
     OR EXISTS (SELECT 1 FROM catalog.discount_batch_codes WHERE code = sqlc.arg(code)::text))::bool AS taken;

-- name: InsertDiscountCode :one
INSERT INTO catalog.discount_codes (code, kind, value, applies_to, min_order_paise, max_uses, max_per_person, starts_at, ends_at,
  first_order_only, creator, note, batch_size, for_customer_id, offered, created_by_name, updated_by_name)
VALUES (sqlc.arg(code), sqlc.arg(kind), sqlc.arg(value), sqlc.arg(applies_to), sqlc.arg(min_order_paise), sqlc.narg(max_uses),
  sqlc.arg(max_per_person), sqlc.narg(starts_at), sqlc.narg(ends_at), sqlc.arg(first_order_only), sqlc.narg(creator), sqlc.arg(note),
  sqlc.narg(batch_size), sqlc.narg(for_customer_id)::uuid, sqlc.arg(offered), sqlc.arg(by_name), sqlc.arg(by_name))
RETURNING *;

-- name: UpdateDiscountCode :one
-- Saves over the version the editor read; no row means someone else saved first.
UPDATE catalog.discount_codes
SET code = sqlc.arg(code), kind = sqlc.arg(kind), value = sqlc.arg(value), applies_to = sqlc.arg(applies_to),
    min_order_paise = sqlc.arg(min_order_paise), max_uses = sqlc.narg(max_uses), max_per_person = sqlc.arg(max_per_person),
    starts_at = sqlc.narg(starts_at), ends_at = sqlc.narg(ends_at), first_order_only = sqlc.arg(first_order_only),
    creator = sqlc.narg(creator), note = sqlc.arg(note), for_customer_id = sqlc.narg(for_customer_id)::uuid, offered = sqlc.arg(offered), updated_by_name = sqlc.arg(by_name), version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)
RETURNING *;

-- name: SetDiscountCodeActive :one
UPDATE catalog.discount_codes SET active = sqlc.arg(active), updated_by_name = sqlc.arg(by_name), version = version + 1
WHERE id = sqlc.arg(id)::uuid
RETURNING *;

-- name: DiscountCodeTargets :many
-- What a chosen code covers, named: the product, and the size or colour when it is one of them, with its own saving
-- for a code with one on each product ('' and 0 otherwise).
SELECT t.product_id::text AS product_id, COALESCE(t.variant_id::text, '')::text AS variant_id, p.name::text AS product_name,
       COALESCE(NULLIF(concat_ws(', ', NULLIF(v.size, ''), NULLIF(v.colour, '')), ''), v.sku, '')::text AS variant_label,
       COALESCE(t.kind, '')::text AS kind, COALESCE(t.value, 0)::int AS value
FROM catalog.discount_code_targets t
JOIN catalog.products p ON p.id = t.product_id
LEFT JOIN catalog.variants v ON v.id = t.variant_id
WHERE t.code_id = sqlc.arg(code_id)::uuid
ORDER BY lower(p.name), v.size NULLS FIRST, v.colour;

-- name: ClearDiscountCodeTargets :exec
DELETE FROM catalog.discount_code_targets WHERE code_id = sqlc.arg(code_id)::uuid;

-- name: AddDiscountCodeTarget :exec
INSERT INTO catalog.discount_code_targets (code_id, product_id, variant_id, kind, value)
VALUES (sqlc.arg(code_id)::uuid, sqlc.arg(product_id)::uuid, sqlc.narg(variant_id)::uuid, sqlc.narg(kind)::text, sqlc.narg(value)::int)
ON CONFLICT DO NOTHING;

-- name: VariantOfProduct :one
-- A chosen size must belong to the chosen product.
SELECT EXISTS (SELECT 1 FROM catalog.variants WHERE id = sqlc.arg(variant_id)::uuid AND product_id = sqlc.arg(product_id)::uuid) AS ok;

-- name: ProductExists :one
SELECT EXISTS (SELECT 1 FROM catalog.products WHERE id = sqlc.arg(id)::uuid AND deleted_at IS NULL) AS ok;

-- name: DiscountPickable :many
-- Sizes to choose for a code: the product, its size or colour and today's price, found by name or SKU. Live and draft
-- products (a code can be made before a piece goes live); archived sizes and deleted products are left out.
SELECT p.id::text AS product_id, p.name::text AS product_name, v.id::text AS variant_id,
       COALESCE(NULLIF(concat_ws(', ', NULLIF(v.size, ''), NULLIF(v.colour, '')), ''), v.sku)::text AS label,
       COALESCE(ep.price_paise, v.price_paise, 0)::bigint AS price_paise,
       -- The main photo, so the picker shows each piece (owner, 9 Dec 2026); finished and not deleted, as the store shows.
       COALESCE((SELECT a.variants FROM catalog.product_images pi JOIN catalog.media_assets a ON a.id = pi.asset_id
         WHERE pi.product_id = p.id AND pi.position = 0 AND a.status = 'ready' AND a.deleted_at IS NULL LIMIT 1), '[]'::jsonb)::jsonb AS thumb_variants
FROM catalog.products p
JOIN catalog.variants v ON v.product_id = p.id AND v.status = 'active'
LEFT JOIN LATERAL catalog.effective_price(v.id, now()) AS ep(price_paise, mrp_paise, kind, starts_at, ends_at) ON true
WHERE p.id IN (
    -- The first 20 matching products, each with every one of its sizes (never half a product's sizes).
    SELECT DISTINCT ON (lower(m.name), m.id) m.id
    FROM catalog.products m
    JOIN catalog.variants mv ON mv.product_id = m.id AND mv.status = 'active'
    WHERE m.deleted_at IS NULL AND m.status <> 'archived'
      AND (sqlc.arg(pattern)::text = '' OR m.name ILIKE '%' || sqlc.arg(pattern)::text || '%' OR mv.sku ILIKE '%' || sqlc.arg(pattern)::text || '%')
    ORDER BY lower(m.name), m.id
    LIMIT 20)
ORDER BY lower(p.name), p.id, v.position;

-- name: DiscountCodeUses :many
-- Each code's uses (Phase 7e): its paid orders that were not cancelled, returned or refunded, and what they came to, so
-- a creator's sales are after refunds. A batch's codes count towards their offer, with how many of its codes were used
-- (7e2). Test orders count only where they count everywhere (not production).
SELECT COALESCE(b.offer_id, o.code_id)::text AS code_id, count(*)::int AS uses,
       count(DISTINCT o.code_id)::int AS codes_used, COALESCE(sum(o.total_paise), 0)::bigint AS sales_paise
FROM commerce.orders o
LEFT JOIN catalog.discount_batch_codes b ON b.id = o.code_id
WHERE o.code_id IS NOT NULL AND o.status IN ('paid', 'packed', 'shipped', 'delivered')
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
GROUP BY COALESCE(b.offer_id, o.code_id);

-- name: AddBatchCode :execrows
-- One code of a batch (7e2); none when the random text was already taken, so the maker draws again.
INSERT INTO catalog.discount_batch_codes (offer_id, code)
SELECT sqlc.arg(offer_id)::uuid, sqlc.arg(code)::text
WHERE NOT EXISTS (SELECT 1 FROM catalog.discount_codes WHERE code = sqlc.arg(code)::text)
ON CONFLICT (code) DO NOTHING;

-- name: BatchCodes :many
-- An offer's codes, for the download, with how often each was used (paid orders, not cancelled or refunded).
SELECT b.code,
       (SELECT count(*) FROM commerce.orders o
        WHERE o.code_id = b.id AND o.status IN ('paid', 'packed', 'shipped', 'delivered')
          AND (sqlc.arg(with_test)::bool OR NOT o.is_test))::int AS uses
FROM catalog.discount_batch_codes b
WHERE b.offer_id = sqlc.arg(offer_id)::uuid
ORDER BY b.code;

-- name: LockCodeText :exec
-- One writer at a time for a code's text, for the rest of the transaction: a single code and a batch code live in two
-- tables, so this is what keeps one text from being both (7e2).
SELECT pg_advisory_xact_lock(hashtextextended('code-text:' || sqlc.arg(code)::text, 0));

-- name: DiscountShopper :one
-- The shopper a code is kept for, while they are still in People (not forgotten or anonymised).
SELECT c.id::text AS id, COALESCE(c.full_name, '')::text AS full_name, c.email::text AS email
FROM commerce.customers c
WHERE c.id = sqlc.arg(id)::uuid AND c.anonymised_at IS NULL;

-- name: DiscountShoppers :many
-- Shoppers with an account to keep a code for, found by name, email, phone or an address they had an order sent to
-- (street, city or pincode; their saved address book stays the store's own); the newest first. q is escaped for LIKE
-- by the caller; digits is q's digits for phones.
SELECT c.id::text AS id, COALESCE(c.full_name, '')::text AS full_name, c.email::text AS email, COALESCE(c.phone, '')::text AS phone,
       COALESCE((SELECT o.ship_city || ', ' || o.ship_pincode FROM commerce.orders o
                 WHERE o.customer_id = c.id AND o.ship_city IS NOT NULL ORDER BY o.created_at DESC LIMIT 1), '')::text AS place
FROM commerce.customers c
WHERE c.anonymised_at IS NULL AND c.signed_up_at IS NOT NULL
  AND (sqlc.arg(q)::text = ''
       OR c.email::text ILIKE '%' || sqlc.arg(q)::text || '%'
       OR c.full_name ILIKE '%' || sqlc.arg(q)::text || '%'
       OR (sqlc.arg(digits)::text <> '' AND c.phone LIKE '%' || sqlc.arg(digits)::text || '%')
       OR EXISTS (SELECT 1 FROM commerce.orders o WHERE o.customer_id = c.id
                  AND (o.ship_line1 ILIKE '%' || sqlc.arg(q)::text || '%' OR o.ship_line2 ILIKE '%' || sqlc.arg(q)::text || '%'
                       OR o.ship_city ILIKE '%' || sqlc.arg(q)::text || '%' OR o.ship_pincode = sqlc.arg(q)::text
                       OR o.ship_name ILIKE '%' || sqlc.arg(q)::text || '%')))
ORDER BY c.signed_up_at DESC, c.id DESC
LIMIT 20;

-- name: DiscountOnCampaign :one
-- A campaign carries this code in its emails and links (15h), so it cannot be kept for one shopper.
SELECT EXISTS (SELECT 1 FROM content.campaigns WHERE discount_id = sqlc.arg(id)::uuid AND deleted_at IS NULL)::bool AS sent;
