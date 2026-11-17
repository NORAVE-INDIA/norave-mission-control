-- +goose Up
-- S6g: a product on the clothing rail may hang as a real 3D model (one self-contained GLB file in the public
-- media bucket). The model wins over the cut-outs when both are set; the credit names its maker and licence.
ALTER TABLE catalog.clothing_rail
  ADD COLUMN model_key    text CHECK (model_key ~ '^models/[0-9a-f-]{36}/[0-9a-f]{16}\.glb$'),
  ADD COLUMN model_name   text CHECK (length(model_name) <= 255),
  ADD COLUMN model_bytes  bigint CHECK (model_bytes BETWEEN 1 AND 8388608),
  ADD COLUMN model_credit text NOT NULL DEFAULT '' CHECK (length(model_credit) <= 120),
  ADD CONSTRAINT clothing_rail_model_whole CHECK ((model_key IS NULL) = (model_name IS NULL) AND (model_key IS NULL) = (model_bytes IS NULL));

CREATE OR REPLACE VIEW catalog_public.clothing_rail_v1 AS
SELECT c.product_id, c.position, c.hang,
       f.variants AS front_variants, f.width AS front_width, f.height AS front_height,
       b.variants AS back_variants, s.variants AS side_variants,
       c.model_key, c.model_credit
  FROM catalog.clothing_rail c
  JOIN catalog_public.products_v1 p ON p.id = c.product_id
  LEFT JOIN catalog.media_assets f ON f.id = c.front_asset_id AND f.status = 'ready' AND f.deleted_at IS NULL
  LEFT JOIN catalog.media_assets b ON b.id = c.back_asset_id AND b.status = 'ready' AND b.deleted_at IS NULL AND f.id IS NOT NULL
  LEFT JOIN catalog.media_assets s ON s.id = c.side_asset_id AND s.status = 'ready' AND s.deleted_at IS NULL AND f.id IS NOT NULL
 WHERE (SELECT r.enabled FROM catalog.trending_rail r)
   AND EXISTS (SELECT 1 FROM catalog_public.variants_v2 v WHERE v.product_id = c.product_id);

-- +goose Down
DROP VIEW catalog_public.clothing_rail_v1;
CREATE VIEW catalog_public.clothing_rail_v1 AS
SELECT c.product_id, c.position, c.hang,
       f.variants AS front_variants, f.width AS front_width, f.height AS front_height,
       b.variants AS back_variants, s.variants AS side_variants
  FROM catalog.clothing_rail c
  JOIN catalog_public.products_v1 p ON p.id = c.product_id
  LEFT JOIN catalog.media_assets f ON f.id = c.front_asset_id AND f.status = 'ready' AND f.deleted_at IS NULL
  LEFT JOIN catalog.media_assets b ON b.id = c.back_asset_id AND b.status = 'ready' AND b.deleted_at IS NULL AND f.id IS NOT NULL
  LEFT JOIN catalog.media_assets s ON s.id = c.side_asset_id AND s.status = 'ready' AND s.deleted_at IS NULL AND f.id IS NOT NULL
 WHERE (SELECT r.enabled FROM catalog.trending_rail r)
   AND EXISTS (SELECT 1 FROM catalog_public.variants_v2 v WHERE v.product_id = c.product_id);
GRANT SELECT ON catalog_public.clothing_rail_v1 TO store_api, mc_api, backup_reader;
ALTER TABLE catalog.clothing_rail DROP CONSTRAINT clothing_rail_model_whole,
  DROP COLUMN model_key, DROP COLUMN model_name, DROP COLUMN model_bytes, DROP COLUMN model_credit;
