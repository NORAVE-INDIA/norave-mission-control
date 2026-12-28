-- Looks (S6h): one photo tagged with products by pins.

-- name: LockLooks :exec
-- Serialises every change to the looks (adding, ordering, pins, deleting).
SELECT pg_advisory_xact_lock(hashtext('catalog.looks'));

-- name: ListLooks :many
-- Every live look in runway order, with its photo and how many products are tagged (and how many of them are
-- live on the store).
SELECT l.id, l.title, l.line, l.side, l.kind, l.focus_x, l.focus_y, l.position, l.visible, l.created_at, l.updated_at, l.asset_id,
       a.alt_text, a.variants, a.status AS asset_status, a.deleted_at AS asset_deleted_at,
       (SELECT count(*) FROM catalog.look_pieces lp WHERE lp.look_id = l.id)::integer AS piece_count,
       (SELECT count(*) FROM catalog.look_pieces lp JOIN catalog.products p ON p.id = lp.product_id
         WHERE lp.look_id = l.id AND p.status = 'active' AND p.deleted_at IS NULL)::integer AS live_piece_count
  FROM catalog.looks l
  JOIN catalog.media_assets a ON a.id = l.asset_id
 WHERE l.deleted_at IS NULL
 ORDER BY l.position, l.created_at, l.id;

-- name: GetLook :one
SELECT l.id, l.title, l.line, l.side, l.kind, l.focus_x, l.focus_y, l.position, l.visible, l.created_at, l.updated_at, l.asset_id,
       a.alt_text, a.variants, a.status AS asset_status, a.deleted_at AS asset_deleted_at,
       (SELECT count(*) FROM catalog.look_pieces lp WHERE lp.look_id = l.id)::integer AS piece_count,
       (SELECT count(*) FROM catalog.look_pieces lp JOIN catalog.products p ON p.id = lp.product_id
         WHERE lp.look_id = l.id AND p.status = 'active' AND p.deleted_at IS NULL)::integer AS live_piece_count
  FROM catalog.looks l
  JOIN catalog.media_assets a ON a.id = l.asset_id
 WHERE l.id = $1 AND l.deleted_at IS NULL;

-- name: LockLook :one
SELECT id, asset_id, title, line, side, kind, focus_x, focus_y, position, visible, deleted_at FROM catalog.looks WHERE id = $1 FOR UPDATE;

-- name: CountLooks :one
SELECT count(*)::integer FROM catalog.looks WHERE deleted_at IS NULL;

-- name: InsertLook :one
INSERT INTO catalog.looks (asset_id, title, side, kind, position)
VALUES (sqlc.arg(asset_id), sqlc.arg(title), sqlc.arg(side), sqlc.arg(kind), sqlc.arg(position))
RETURNING id;

-- name: UpdateLook :exec
UPDATE catalog.looks SET title = sqlc.arg(title), line = sqlc.arg(line), side = sqlc.arg(side),
       focus_x = sqlc.arg(focus_x), focus_y = sqlc.arg(focus_y), visible = sqlc.arg(visible) WHERE id = sqlc.arg(id);

-- name: SetLookPosition :exec
UPDATE catalog.looks SET position = sqlc.arg(position) WHERE id = sqlc.arg(id);

-- name: SoftDeleteLook :exec
UPDATE catalog.looks SET deleted_at = now(), visible = false WHERE id = $1;

-- name: LookIDs :many
-- The ids of the live looks in runway order.
SELECT id FROM catalog.looks WHERE deleted_at IS NULL ORDER BY position, created_at, id;

-- name: ListLookPieces :many
-- The pins of the given looks with what the pin card shows: the product's name, its lowest price and its first
-- photo.
SELECT lp.look_id, lp.product_id, lp.x::float8 AS x, lp.y::float8 AS y, lp.position,
       p.name, p.slug, p.status, p.deleted_at,
       -- 0 when there is none (a draft with no price yet, a price with no MRP); the service shows 0 as no price.
       COALESCE((SELECT min(v.price_paise) FROM catalog.variants v WHERE v.product_id = p.id AND v.status = 'active'), 0)::bigint AS price_paise,
       COALESCE((SELECT v.mrp_paise FROM catalog.variants v WHERE v.product_id = p.id AND v.status = 'active'
         ORDER BY v.price_paise, v.position LIMIT 1), 0)::bigint AS mrp_paise,
       (SELECT a.variants FROM catalog.product_images i JOIN catalog.media_assets a ON a.id = i.asset_id
         WHERE i.product_id = p.id AND a.deleted_at IS NULL ORDER BY i.position LIMIT 1) AS image_variants
  FROM catalog.look_pieces lp
  JOIN catalog.products p ON p.id = lp.product_id
 WHERE lp.look_id = ANY(sqlc.arg(look_ids)::uuid[])
 ORDER BY lp.look_id, lp.position;

-- name: DeleteLookPieces :exec
DELETE FROM catalog.look_pieces WHERE look_id = $1;

-- name: InsertLookPiece :exec
INSERT INTO catalog.look_pieces (look_id, product_id, x, y, position)
VALUES (sqlc.arg(look_id), sqlc.arg(product_id), sqlc.arg(x)::float8::numeric(5,4), sqlc.arg(y)::float8::numeric(5,4), sqlc.arg(position));

-- name: LookPieceProducts :many
-- The tagged products of a look, for telling the store which product pages changed.
SELECT p.id, p.slug FROM catalog.look_pieces lp JOIN catalog.products p ON p.id = lp.product_id WHERE lp.look_id = $1;

-- name: ListLookShots :many
-- The closer photos of a scene, in order, each with the piece it shows (none when the piece is gone).
SELECT s.asset_id, p.id AS product_id, s.focus_x, s.focus_y, a.alt_text, a.variants, COALESCE(p.name, '')::text AS product_name
  FROM catalog.look_shots s
  JOIN catalog.media_assets a ON a.id = s.asset_id
  LEFT JOIN catalog.products p ON p.id = s.product_id AND p.deleted_at IS NULL
 WHERE s.look_id = $1
 ORDER BY s.position;

-- name: DeleteLookShots :exec
DELETE FROM catalog.look_shots WHERE look_id = $1;

-- name: InsertLookShot :exec
INSERT INTO catalog.look_shots (look_id, position, asset_id, product_id, focus_x, focus_y)
VALUES (sqlc.arg(look_id), sqlc.arg(position), sqlc.arg(asset_id), sqlc.narg(product_id), sqlc.arg(focus_x), sqlc.arg(focus_y));

-- name: LookMisfits :many
-- The products of a look, tagged or shown in a closer photo, that are not made for a side, by name.
SELECT p.name FROM catalog.products p
 WHERE (p.id IN (SELECT lp.product_id FROM catalog.look_pieces lp WHERE lp.look_id = sqlc.arg(look_id))
        OR p.id IN (SELECT s.product_id FROM catalog.look_shots s WHERE s.look_id = sqlc.arg(look_id)))
   AND p.deleted_at IS NULL AND p.made_for NOT IN (sqlc.arg(side)::text, 'everyone')
 ORDER BY p.name;

-- name: ListLooksWithProduct :many
-- The live looks a product is tagged in, in runway order.
SELECT l.id, l.title, l.position, l.visible, a.alt_text, a.variants
  FROM catalog.look_pieces lp
  JOIN catalog.looks l ON l.id = lp.look_id AND l.deleted_at IS NULL
  JOIN catalog.media_assets a ON a.id = l.asset_id
 WHERE lp.product_id = $1
 ORDER BY l.position, l.created_at, l.id;

-- name: ListProductsForLooks :many
-- Existing, not deleted products by id.
SELECT id, name, slug, made_for FROM catalog.products WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND deleted_at IS NULL;

-- name: ListPairPicks :many
-- The Wear it with picks of a product as the editor shows them: name, first photo and whether the store shows it.
-- Deleted products are left out; the order is the service's.
SELECT p.id, p.name, p.slug, p.status,
       (SELECT a.variants FROM catalog.product_images i JOIN catalog.media_assets a ON a.id = i.asset_id
         WHERE i.product_id = p.id AND a.deleted_at IS NULL ORDER BY i.position LIMIT 1) AS image_variants
  FROM catalog.products p
 WHERE p.id = ANY(sqlc.arg(ids)::uuid[]) AND p.deleted_at IS NULL;

-- name: ListPairCandidates :many
-- Live products other than this one, for the AI to choose Wear it with picks and look pieces from: name, what kind of
-- piece it is (its first collection) and its description. Only pieces for the same side of the store as the product
-- worn with, or as the look they go on. Newest first, at most the limit.
SELECT p.id, p.name, p.description,
       COALESCE((SELECT c.name FROM catalog.collection_products cp JOIN catalog.collections c ON c.id = cp.collection_id
          WHERE cp.product_id = p.id AND c.deleted_at IS NULL ORDER BY cp.position LIMIT 1), '')::text AS category
  FROM catalog.products p
 WHERE p.status = 'active' AND p.deleted_at IS NULL AND p.id <> sqlc.arg(skip)::uuid
   AND NOT EXISTS (SELECT 1 FROM catalog.products me WHERE me.id = sqlc.arg(skip)::uuid
                      AND me.made_for <> 'everyone' AND p.made_for NOT IN (me.made_for, 'everyone'))
   AND NOT EXISTS (SELECT 1 FROM catalog.looks l WHERE l.id = sqlc.arg(look)::uuid
                      AND l.side <> 'both' AND p.made_for NOT IN (l.side, 'everyone'))
 ORDER BY p.created_at DESC
 LIMIT sqlc.arg(max_rows);
