-- The trending rail (S6b): starred products in rail order, and the rail's switch and words. Each side of the store
-- (men, women) has its own (H4).

-- name: LockTrending :exec
-- Serialises starring, unstarring and reordering.
SELECT pg_advisory_xact_lock(hashtext('catalog.trending'));

-- name: ListTrending :many
-- The starred products with what the Trending page shows: name, status, main photo and whether the store shows
-- it (live with a size on sale).
SELECT t.product_id, t.position, t.starred_by_name, t.starred_at, p.name, p.slug, p.status, p.made_for,
       (SELECT a.variants FROM catalog.product_images i JOIN catalog.media_assets a ON a.id = i.asset_id
         WHERE i.product_id = p.id AND a.deleted_at IS NULL ORDER BY i.position LIMIT 1) AS image_variants,
       (p.status = 'active' AND p.deleted_at IS NULL
         AND EXISTS (SELECT 1 FROM catalog_public.variants_v2 v WHERE v.product_id = p.id))::boolean AS on_store
  FROM catalog.trending t
  JOIN catalog.products p ON p.id = t.product_id
 WHERE t.side = sqlc.arg(side)
 ORDER BY t.position;

-- name: TrendingProductIDs :many
SELECT product_id FROM catalog.trending WHERE side = sqlc.arg(side) ORDER BY position;

-- name: InsertTrending :exec
INSERT INTO catalog.trending (side, product_id, position, starred_by, starred_by_name)
VALUES (sqlc.arg(side), sqlc.arg(product_id), sqlc.arg(position), sqlc.narg(starred_by), sqlc.arg(starred_by_name));

-- name: DeleteTrending :execrows
DELETE FROM catalog.trending WHERE side = sqlc.arg(side) AND product_id = sqlc.arg(product_id);

-- name: SetTrendingPosition :exec
UPDATE catalog.trending SET position = sqlc.arg(position) WHERE side = sqlc.arg(side) AND product_id = sqlc.arg(product_id);

-- name: GetTrendingRail :one
SELECT enabled, eyebrow, heading, style, updated_by_name, updated_at FROM catalog.trending_rail WHERE side = sqlc.arg(side);

-- name: UpdateTrendingRail :exec
UPDATE catalog.trending_rail
   SET enabled = sqlc.arg(enabled), eyebrow = sqlc.arg(eyebrow), heading = sqlc.arg(heading), style = sqlc.arg(style),
       updated_by_name = sqlc.arg(updated_by_name), updated_at = now()
 WHERE side = sqlc.arg(side);

-- name: SetRailStyle :exec
-- Only his rail has a second style, so only his row changes.
UPDATE catalog.trending_rail SET style = sqlc.arg(style), updated_by_name = sqlc.arg(updated_by_name), updated_at = now() WHERE id;

-- The clothing rail (S6g): its own products in rail order, with what each hangs from and its cut-outs.

-- name: LockClothingRail :exec
-- Serialises adding, removing and reordering.
SELECT pg_advisory_xact_lock(hashtext('catalog.clothing_rail'));

-- name: ListClothingRail :many
SELECT c.product_id, c.position, c.hang, c.added_by_name, c.added_at, p.name, p.slug, p.status,
       c.front_asset_id, c.back_asset_id, c.side_asset_id, c.model_key, c.model_name, c.model_credit, c.show,
       (SELECT a.variants FROM catalog.media_assets a WHERE a.id = c.front_asset_id AND a.deleted_at IS NULL) AS front_variants,
       (SELECT a.variants FROM catalog.media_assets a WHERE a.id = c.back_asset_id AND a.deleted_at IS NULL) AS back_variants,
       (SELECT a.variants FROM catalog.media_assets a WHERE a.id = c.side_asset_id AND a.deleted_at IS NULL) AS side_variants,
       (SELECT a.variants FROM catalog.product_images i JOIN catalog.media_assets a ON a.id = i.asset_id
         WHERE i.product_id = p.id AND a.deleted_at IS NULL ORDER BY i.position LIMIT 1) AS image_variants,
       (p.status = 'active' AND p.deleted_at IS NULL
         AND EXISTS (SELECT 1 FROM catalog_public.variants_v2 v WHERE v.product_id = p.id))::boolean AS on_store
  FROM catalog.clothing_rail c
  JOIN catalog.products p ON p.id = c.product_id
 ORDER BY c.position;

-- name: ClothingRailIDs :many
SELECT product_id FROM catalog.clothing_rail ORDER BY position;

-- name: InsertClothingRail :exec
INSERT INTO catalog.clothing_rail (product_id, position, added_by, added_by_name, updated_by_name)
VALUES (sqlc.arg(product_id), sqlc.arg(position), sqlc.narg(added_by), sqlc.arg(added_by_name), sqlc.arg(added_by_name));

-- name: DeleteClothingRail :one
-- Takes a product off and hands back its cut-outs, so their media usage can be taken away too.
DELETE FROM catalog.clothing_rail WHERE product_id = $1 RETURNING front_asset_id, back_asset_id, side_asset_id, model_key;

-- name: SetClothingRailPosition :exec
UPDATE catalog.clothing_rail SET position = sqlc.arg(position) WHERE product_id = sqlc.arg(product_id);

-- name: GetClothingRailPictures :one
SELECT product_id, hang, front_asset_id, back_asset_id, side_asset_id FROM catalog.clothing_rail WHERE product_id = $1 FOR UPDATE;

-- name: UpdateClothingRailPictures :exec
UPDATE catalog.clothing_rail
   SET hang = sqlc.arg(hang), front_asset_id = sqlc.narg(front_asset_id), back_asset_id = sqlc.narg(back_asset_id),
       side_asset_id = sqlc.narg(side_asset_id), updated_by_name = sqlc.arg(updated_by_name), updated_at = now()
 WHERE product_id = sqlc.arg(product_id);

-- name: GetClothingRailModel :one
SELECT model_key, model_name, show FROM catalog.clothing_rail WHERE product_id = $1 FOR UPDATE;

-- name: UpdateClothingRailModel :exec
UPDATE catalog.clothing_rail
   SET model_key = sqlc.narg(model_key), model_name = sqlc.narg(model_name), model_bytes = sqlc.narg(model_bytes),
       model_credit = sqlc.arg(model_credit), show = sqlc.arg(show), updated_by_name = sqlc.arg(updated_by_name), updated_at = now()
 WHERE product_id = sqlc.arg(product_id);

-- name: SetClothingRailShow :exec
UPDATE catalog.clothing_rail SET show = sqlc.arg(show), updated_by_name = sqlc.arg(updated_by_name), updated_at = now()
 WHERE product_id = sqlc.arg(product_id);
