-- The piece in the season's window (W3, 26 Dec 2026): the one see-through picture of each live product that has any,
-- so the store can stand it on the window's ledge. The clothing rail's front cut-out comes first, being made for this,
-- then the product's own photos in their order. subject_box is where the piece sits in its picture (00028), so it can
-- stand on the ledge and not on its empty margin; null on pictures from before that was read. Plan: norave-workspace/08-strategy/tech/FESTIVE-WINDOW-PLAN.md, W3.

-- +goose Up
CREATE VIEW catalog_public.product_cutouts_v1 AS
SELECT DISTINCT ON (p.id) p.id AS product_id, a.variants, a.width, a.height, a.subject_box
  FROM catalog.products p
  JOIN (SELECT product_id, front_asset_id AS asset_id, -1 AS position FROM catalog.clothing_rail
        UNION ALL
        SELECT product_id, asset_id, position FROM catalog.product_images) i ON i.product_id = p.id
  JOIN catalog.media_assets a ON a.id = i.asset_id AND a.status = 'ready' AND a.deleted_at IS NULL
   AND coalesce(a.clear_corners, a.has_alpha, false)
 WHERE p.status = 'active' AND p.deleted_at IS NULL
 ORDER BY p.id, i.position;

GRANT SELECT ON catalog_public.product_cutouts_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.product_cutouts_v1;
