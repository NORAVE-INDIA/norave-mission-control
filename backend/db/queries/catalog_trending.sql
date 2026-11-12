-- The trending rail (S6b): starred products in rail order, and the rail's switch and words.

-- name: LockTrending :exec
-- Serialises starring, unstarring and reordering.
SELECT pg_advisory_xact_lock(hashtext('catalog.trending'));

-- name: ListTrending :many
-- The starred products with what the Trending page shows: name, status, main photo and whether the store shows
-- it (live with a size on sale).
SELECT t.product_id, t.position, t.starred_by_name, t.starred_at, p.name, p.slug, p.status,
       (SELECT a.variants FROM catalog.product_images i JOIN catalog.media_assets a ON a.id = i.asset_id
         WHERE i.product_id = p.id AND a.deleted_at IS NULL ORDER BY i.position LIMIT 1) AS image_variants,
       (p.status = 'active' AND p.deleted_at IS NULL
         AND EXISTS (SELECT 1 FROM catalog_public.variants_v2 v WHERE v.product_id = p.id))::boolean AS on_store
  FROM catalog.trending t
  JOIN catalog.products p ON p.id = t.product_id
 ORDER BY t.position;

-- name: TrendingProductIDs :many
SELECT product_id FROM catalog.trending ORDER BY position;

-- name: InsertTrending :exec
INSERT INTO catalog.trending (product_id, position, starred_by, starred_by_name)
VALUES (sqlc.arg(product_id), sqlc.arg(position), sqlc.narg(starred_by), sqlc.arg(starred_by_name));

-- name: DeleteTrending :execrows
DELETE FROM catalog.trending WHERE product_id = $1;

-- name: SetTrendingPosition :exec
UPDATE catalog.trending SET position = sqlc.arg(position) WHERE product_id = sqlc.arg(product_id);

-- name: GetTrendingRail :one
SELECT enabled, eyebrow, heading, updated_by_name, updated_at FROM catalog.trending_rail WHERE id;

-- name: UpdateTrendingRail :exec
UPDATE catalog.trending_rail
   SET enabled = sqlc.arg(enabled), eyebrow = sqlc.arg(eyebrow), heading = sqlc.arg(heading),
       updated_by_name = sqlc.arg(updated_by_name), updated_at = now()
 WHERE id;
