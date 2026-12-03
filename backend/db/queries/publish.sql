-- Publishing (S5b): working copies, versions, status moves and the price switch.

-- name: GetEntityDraft :one
SELECT payload, base_version, updated_at FROM catalog.entity_drafts WHERE entity = $1 AND entity_id = $2;

-- name: UpsertEntityDraft :exec
INSERT INTO catalog.entity_drafts (entity, entity_id, payload, base_version, updated_by)
VALUES (sqlc.arg(entity), sqlc.arg(entity_id), sqlc.arg(payload), sqlc.arg(base_version), sqlc.narg(updated_by))
ON CONFLICT (entity, entity_id) DO UPDATE SET payload = EXCLUDED.payload, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: DeleteEntityDraft :exec
DELETE FROM catalog.entity_drafts WHERE entity = $1 AND entity_id = $2;

-- name: EntitiesWithDraft :many
SELECT entity_id FROM catalog.entity_drafts WHERE entity = sqlc.arg(entity) AND entity_id = ANY(sqlc.arg(ids)::uuid[]);

-- name: BumpProductVersion :exec
UPDATE catalog.products SET version = version + 1 WHERE id = $1;

-- name: BumpCollectionVersion :exec
UPDATE catalog.collections SET version = version + 1 WHERE id = $1;

-- name: PublishProductRow :one
-- Goes live: the next published number (an active product with no versions counts as version 0).
UPDATE catalog.products SET status = 'active', published_version = published_version + 1, published_at = now(), archived_at = NULL,
  first_published_at = COALESCE(first_published_at, now()), version = version + 1
WHERE id = $1 RETURNING published_version;

-- name: SetProductStatus :exec
UPDATE catalog.products SET status = sqlc.arg(status), version = version + 1,
  archived_at = CASE WHEN sqlc.arg(status) = 'archived' THEN now() ELSE NULL END
WHERE id = sqlc.arg(id);

-- name: PublishCollectionRow :one
UPDATE catalog.collections SET status = 'active', published_version = published_version + 1, published_at = now(), archived_at = NULL,
  first_published_at = COALESCE(first_published_at, now()), version = version + 1
WHERE id = $1 RETURNING published_version;

-- name: SetCollectionStatus :exec
UPDATE catalog.collections SET status = sqlc.arg(status), version = version + 1,
  archived_at = CASE WHEN sqlc.arg(status) = 'archived' THEN now() ELSE NULL END
WHERE id = sqlc.arg(id);

-- name: InsertPublishVersion :exec
INSERT INTO catalog.publish_versions (entity, entity_id, version, action, restored_from, note, snapshot, published_by, published_by_name, request_key)
VALUES (sqlc.arg(entity), sqlc.arg(entity_id), sqlc.arg(version), sqlc.arg(action), sqlc.narg(restored_from), sqlc.narg(note),
        sqlc.arg(snapshot), sqlc.narg(published_by), sqlc.arg(published_by_name), sqlc.narg(request_key));

-- name: PublishVersionByKey :one
SELECT version FROM catalog.publish_versions WHERE entity = $1 AND entity_id = $2 AND request_key = $3;

-- name: GetPublishVersion :one
SELECT version, action, restored_from, note, snapshot, published_by_name, created_at
FROM catalog.publish_versions WHERE entity = $1 AND entity_id = $2 AND version = $3;

-- name: ListPublishVersions :many
SELECT version, action, restored_from, note, published_by_name, created_at, count(*) OVER ()::bigint AS total_rows
FROM catalog.publish_versions WHERE entity = sqlc.arg(entity) AND entity_id = sqlc.arg(entity_id)
ORDER BY version DESC LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(page_offset);

-- name: FillLivePrices :execrows
-- Copies the price in force at the given moment into the live columns of the active variants that have one.
UPDATE catalog.variants v SET
  price_paise = (SELECT ep.price_paise FROM catalog.effective_price(v.id, sqlc.arg(at)::timestamptz) ep),
  mrp_paise = (SELECT ep.mrp_paise FROM catalog.effective_price(v.id, sqlc.arg(at)::timestamptz) ep)
WHERE v.product_id = sqlc.arg(product_id) AND v.status = 'active'
  AND EXISTS (SELECT 1 FROM catalog.effective_price(v.id, sqlc.arg(at)::timestamptz));

-- name: CountVariantsWithoutPrice :one
-- Active variants with no price in force at the moment.
SELECT count(*)::int FROM catalog.variants v
WHERE v.product_id = sqlc.arg(product_id) AND v.status = 'active'
  AND NOT EXISTS (SELECT 1 FROM catalog.effective_price(v.id, sqlc.arg(at)::timestamptz));

-- name: ListImageAssets :many
-- Assets by id, in the order of the ids, for the pictures of a working copy.
SELECT a.id, a.alt_text, a.variants, a.status, a.deleted_at, a.has_alpha, a.width, a.height, a.content_type, a.clear_corners, a.subject_box
FROM unnest(sqlc.arg(ids)::uuid[]) WITH ORDINALITY AS t(id, ord)
JOIN catalog.media_assets a ON a.id = t.id ORDER BY t.ord;

-- name: ProductCollectionIDs :many
SELECT c.id FROM catalog.collection_products cp JOIN catalog.collections c ON c.id = cp.collection_id
WHERE cp.product_id = $1 AND c.deleted_at IS NULL ORDER BY c.position, c.id;

-- name: CountUnpublishedInCollection :one
SELECT count(*)::int FROM catalog.collection_products cp JOIN catalog.products p ON p.id = cp.product_id
WHERE cp.collection_id = $1 AND (p.status <> 'active' OR p.deleted_at IS NOT NULL);

-- name: ListSwitchProducts :many
-- Active products with a variant whose price in force at the moment differs from the live columns.
SELECT DISTINCT v.product_id FROM catalog.variants v
JOIN catalog.products p ON p.id = v.product_id AND p.status = 'active' AND p.deleted_at IS NULL
CROSS JOIN LATERAL catalog.effective_price(v.id, sqlc.arg(at)::timestamptz) ep
WHERE v.status = 'active' AND (v.price_paise IS DISTINCT FROM ep.price_paise OR v.mrp_paise IS DISTINCT FROM ep.mrp_paise);

-- name: LockProductVariantsForSwitch :many
SELECT id, sku, price_paise, mrp_paise FROM catalog.variants WHERE product_id = $1 AND status = 'active' ORDER BY id FOR UPDATE;

-- name: EffectivePriceAt :one
SELECT ep.price_paise::bigint AS price_paise, ep.mrp_paise::bigint AS mrp_paise, ep.kind::text AS kind
FROM catalog.variants v CROSS JOIN LATERAL catalog.effective_price(v.id, sqlc.arg(at)::timestamptz) ep
WHERE v.id = sqlc.arg(variant_id);

-- name: SaleJustEnded :one
-- True when a sale price row with this price has ended, so the price falling away is the end of a sale.
SELECT EXISTS (
  SELECT 1 FROM catalog.variant_prices vp
  WHERE vp.variant_id = sqlc.arg(variant_id) AND vp.kind = 'sale' AND vp.cancelled_at IS NULL
    AND vp.price_paise = sqlc.arg(old_price_paise) AND vp.ends_at IS NOT NULL AND vp.ends_at <= sqlc.arg(at)::timestamptz
)::bool;

-- name: SetLivePrice :exec
UPDATE catalog.variants SET price_paise = sqlc.arg(price_paise), mrp_paise = sqlc.arg(mrp_paise) WHERE id = sqlc.arg(id);

-- name: LastPriceBoundary :one
-- The latest start or end of a price row of the product that has passed, as unix seconds.
SELECT COALESCE(max(extract(epoch FROM t)), 0)::bigint FROM (
  SELECT vp.starts_at AS t FROM catalog.variant_prices vp JOIN catalog.variants v ON v.id = vp.variant_id
   WHERE v.product_id = sqlc.arg(product_id) AND vp.cancelled_at IS NULL AND vp.starts_at <= sqlc.arg(at)::timestamptz
  UNION ALL
  SELECT vp.ends_at FROM catalog.variant_prices vp JOIN catalog.variants v ON v.id = vp.variant_id
   WHERE v.product_id = sqlc.arg(product_id) AND vp.cancelled_at IS NULL AND vp.ends_at <= sqlc.arg(at)::timestamptz
) b;

-- name: ProductNameSlug :one
SELECT name, slug FROM catalog.products WHERE id = $1;

-- name: CountProductActiveVariants :one
SELECT count(*)::int FROM catalog.variants WHERE product_id = $1 AND status = 'active';

-- name: ListProductsByIDs :many
-- The products with the given ids in the order given, with the main image and the stock state (for a collection's working copy).
SELECT p.id, p.name, p.slug, p.status, (t.ord - 1)::int AS position, COALESCE(img.variants, '[]'::jsonb) AS image_variants,
       (CASE WHEN count(v.id) = 0 THEN 'no_variants'
             WHEN count(v.id) FILTER (WHERE catalog.stock_state(av.available, v.low_stock_threshold) = 'none') = count(v.id) THEN 'none'
             WHEN count(v.id) FILTER (WHERE catalog.stock_state(av.available, v.low_stock_threshold) <> 'ok') > 0 THEN 'low'
             ELSE 'ok' END)::text AS stock_state
FROM unnest(sqlc.arg(ids)::uuid[]) WITH ORDINALITY AS t(pid, ord)
JOIN catalog.products p ON p.id = t.pid AND p.deleted_at IS NULL
LEFT JOIN LATERAL (
  SELECT a.variants FROM catalog.product_images pi JOIN catalog.media_assets a ON a.id = pi.asset_id
  WHERE pi.product_id = p.id AND pi.position = 0
) img ON true
LEFT JOIN catalog.variants v ON v.product_id = p.id AND v.status = 'active'
LEFT JOIN LATERAL (
  SELECT greatest(v.stock_on_hand - COALESCE((
    SELECT sum(sr.quantity) FROM catalog.stock_reservations sr
    WHERE sr.variant_id = v.id AND sr.status = 'active' AND sr.expires_at > now()), 0), 0)::int AS available
) av ON true
GROUP BY p.id, p.name, p.slug, t.ord, img.variants
ORDER BY t.ord;

-- name: CountUnpublishedProducts :one
-- Of the given products, how many would not show on the store (not live, or in the trash).
SELECT count(*)::int FROM catalog.products WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND (status <> 'active' OR deleted_at IS NOT NULL);

-- name: ProductNamesByIDs :many
SELECT id, name FROM catalog.products WHERE id = ANY(sqlc.arg(ids)::uuid[]);
