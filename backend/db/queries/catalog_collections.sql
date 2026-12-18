-- Collections ---------------------------------------------------------------------

-- name: ListCollections :many
SELECT c.id, c.name, c.slug, c.status, c.position, c.updated_at, c.deleted_at,
       (SELECT count(*) FROM catalog.collection_products cp JOIN catalog.products p ON p.id = cp.product_id
         WHERE cp.collection_id = c.id AND p.deleted_at IS NULL)::int AS product_count,
       -- The pieces of it a shopper can open: published products (E3b).
       (SELECT count(*) FROM catalog.collection_products cp JOIN catalog.products p ON p.id = cp.product_id
         WHERE cp.collection_id = c.id AND p.deleted_at IS NULL AND p.status = 'active')::int AS live_count,
       COALESCE(a.variants, '[]'::jsonb) AS cover_variants,
       count(*) OVER ()::bigint AS total_rows
FROM catalog.collections c
LEFT JOIN catalog.media_assets a ON a.id = c.cover_asset_id
WHERE ((sqlc.arg(trashed)::boolean AND c.deleted_at IS NOT NULL) OR (NOT sqlc.arg(trashed)::boolean AND c.deleted_at IS NULL))
  AND (sqlc.narg(q)::text IS NULL OR c.name ILIKE '%' || sqlc.narg(q)::text || '%' OR c.slug ILIKE '%' || sqlc.narg(q)::text || '%')
ORDER BY (CASE WHEN sqlc.arg(trashed)::boolean THEN c.deleted_at END) DESC, c.position, c.id
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: LockCollectionList :exec
-- Serialises creating and reordering collections.
SELECT pg_advisory_xact_lock(hashtext('catalog.collections.order'));

-- name: NextCollectionPosition :one
SELECT (COALESCE(max(position), -1) + 1)::int FROM catalog.collections WHERE deleted_at IS NULL;

-- name: CountLiveCollections :one
SELECT count(*)::int FROM catalog.collections WHERE deleted_at IS NULL;

-- name: InsertCollection :one
INSERT INTO catalog.collections (name, slug, position) VALUES (sqlc.arg(name), sqlc.arg(slug), sqlc.arg(position)) RETURNING id;

-- name: GetCollection :one
SELECT * FROM catalog.collections WHERE id = $1;

-- name: LockCollection :one
SELECT * FROM catalog.collections WHERE id = $1 FOR UPDATE;

-- name: UpdateCollection :exec
UPDATE catalog.collections SET
  name = sqlc.arg(name), slug = sqlc.arg(slug), description = sqlc.arg(description),
  cover_asset_id = sqlc.narg(cover_asset_id), seo_title = sqlc.narg(seo_title), seo_description = sqlc.narg(seo_description),
  version = version + 1
WHERE id = sqlc.arg(id);

-- name: TouchCollection :exec
UPDATE catalog.collections SET updated_at = now() WHERE id = $1;

-- name: SoftDeleteCollection :exec
UPDATE catalog.collections SET deleted_at = now(), deleted_by = sqlc.narg(by) WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: RestoreCollection :exec
UPDATE catalog.collections SET deleted_at = NULL, deleted_by = NULL, slug = sqlc.arg(slug), position = sqlc.arg(position)
WHERE id = sqlc.arg(id) AND deleted_at IS NOT NULL;

-- name: CollectionSlugLive :one
SELECT id FROM catalog.collections WHERE slug = $1 AND deleted_at IS NULL LIMIT 1;

-- name: CollectionSlugHistoryOwner :one
SELECT collection_id FROM catalog.collection_slug_history WHERE old_slug = $1;

-- name: InsertCollectionSlugHistory :exec
INSERT INTO catalog.collection_slug_history (old_slug, collection_id) VALUES (sqlc.arg(old_slug), sqlc.arg(collection_id))
ON CONFLICT (old_slug) DO NOTHING;

-- name: DeleteCollectionSlugHistory :exec
DELETE FROM catalog.collection_slug_history WHERE old_slug = sqlc.arg(old_slug) AND collection_id = sqlc.arg(collection_id);

-- name: ListCollectionSlugHistory :many
SELECT old_slug, created_at FROM catalog.collection_slug_history WHERE collection_id = $1 ORDER BY created_at DESC, old_slug;

-- name: ListCollectionProducts :many
-- Live products of a collection in display order, with the main image and the stock state.
SELECT p.id, p.name, p.slug, p.status, cp.position, COALESCE(img.variants, '[]'::jsonb) AS image_variants,
       (CASE WHEN count(v.id) = 0 THEN 'no_variants'
             WHEN count(v.id) FILTER (WHERE catalog.stock_state(av.available, v.low_stock_threshold) = 'none') = count(v.id) THEN 'none'
             WHEN count(v.id) FILTER (WHERE catalog.stock_state(av.available, v.low_stock_threshold) <> 'ok') > 0 THEN 'low'
             ELSE 'ok' END)::text AS stock_state
FROM catalog.collection_products cp
JOIN catalog.products p ON p.id = cp.product_id AND p.deleted_at IS NULL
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
WHERE cp.collection_id = $1
GROUP BY p.id, p.name, p.slug, cp.position, img.variants
ORDER BY cp.position;

-- name: CollectionProductIDs :many
SELECT product_id FROM catalog.collection_products WHERE collection_id = $1 ORDER BY position;

-- name: DeleteCollectionProducts :exec
DELETE FROM catalog.collection_products WHERE collection_id = $1;

-- name: InsertCollectionProduct :exec
INSERT INTO catalog.collection_products (collection_id, product_id, position)
VALUES (sqlc.arg(collection_id), sqlc.arg(product_id), sqlc.arg(position));

-- name: UsableProductIDs :many
-- Of the given ids, the live products. Locked shared so none is deleted while the collection saves.
SELECT id FROM catalog.products WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND deleted_at IS NULL ORDER BY id FOR SHARE;

-- name: LiveCollectionIDs :many
SELECT id FROM catalog.collections WHERE deleted_at IS NULL ORDER BY position, id;

-- name: FirstActiveCollectionID :one
-- The first collection on the store in display order, used to tell the store the order changed.
SELECT id FROM catalog.collections WHERE deleted_at IS NULL AND status = 'active' ORDER BY position, id LIMIT 1;

-- name: SetCollectionPosition :exec
UPDATE catalog.collections SET position = sqlc.arg(position) WHERE id = sqlc.arg(id);

-- name: GetCoverAsset :one
SELECT id, alt_text, variants FROM catalog.media_assets WHERE id = $1;

-- name: ClearCollectionCover :exec
-- Used on restore when the cover image is gone. Not an edit, so no version bump.
UPDATE catalog.collections SET cover_asset_id = NULL WHERE id = $1;
