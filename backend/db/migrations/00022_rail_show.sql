-- +goose Up
-- S6g: a piece on the clothing rail shows either its pictures or its 3D model, never both. When it has both, the
-- team picks which; "model" needs a model. The store sees the model only while it is the one shown.
ALTER TABLE catalog.clothing_rail
  ADD COLUMN show text NOT NULL DEFAULT 'pictures' CHECK (show IN ('pictures', 'model'));
UPDATE catalog.clothing_rail SET show = 'model' WHERE model_key IS NOT NULL;
ALTER TABLE catalog.clothing_rail
  ADD CONSTRAINT clothing_rail_show_has_model CHECK (show = 'pictures' OR model_key IS NOT NULL);

CREATE OR REPLACE VIEW catalog_public.clothing_rail_v1 AS
SELECT c.product_id, c.position, c.hang,
       f.variants AS front_variants, f.width AS front_width, f.height AS front_height,
       b.variants AS back_variants, s.variants AS side_variants,
       CASE WHEN c.show = 'model' THEN c.model_key END AS model_key,
       CASE WHEN c.show = 'model' THEN c.model_credit ELSE '' END AS model_credit
  FROM catalog.clothing_rail c
  JOIN catalog_public.products_v1 p ON p.id = c.product_id
  LEFT JOIN catalog.media_assets f ON f.id = c.front_asset_id AND f.status = 'ready' AND f.deleted_at IS NULL
  LEFT JOIN catalog.media_assets b ON b.id = c.back_asset_id AND b.status = 'ready' AND b.deleted_at IS NULL AND f.id IS NOT NULL
  LEFT JOIN catalog.media_assets s ON s.id = c.side_asset_id AND s.status = 'ready' AND s.deleted_at IS NULL AND f.id IS NOT NULL
 WHERE (SELECT r.enabled FROM catalog.trending_rail r)
   AND EXISTS (SELECT 1 FROM catalog_public.variants_v2 v WHERE v.product_id = c.product_id);

-- +goose Down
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
ALTER TABLE catalog.clothing_rail DROP CONSTRAINT clothing_rail_show_has_model, DROP COLUMN show;
