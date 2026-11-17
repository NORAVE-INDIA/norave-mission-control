-- +goose Up
-- What the store needs to show a live product beyond products_v1 and variants_v1:
-- its photos and when a size is running low. Keys only, never URLs: the store
-- puts its public media address in front. A changed column later means a _v2
-- view next to these, never an edit.

-- Photos of live products, position 0 first. Only finished, not deleted photos.
CREATE VIEW catalog_public.product_images_v1 AS
SELECT pi.product_id, pi.position, a.id AS asset_id, a.alt_text, a.width, a.height, a.variants
  FROM catalog.product_images pi
  JOIN catalog.products p ON p.id = pi.product_id AND p.status = 'active' AND p.deleted_at IS NULL
  JOIN catalog.media_assets a ON a.id = pi.asset_id AND a.status = 'ready' AND a.deleted_at IS NULL;

-- variants_v1 plus the low stock line, so the store can say "only a few left".
CREATE VIEW catalog_public.variants_v2 AS
SELECT v1.*, v.low_stock_threshold
  FROM catalog_public.variants_v1 v1
  JOIN catalog.variants v ON v.id = v1.id;

GRANT SELECT ON catalog_public.product_images_v1, catalog_public.variants_v2
  TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.variants_v2;
DROP VIEW catalog_public.product_images_v1;
