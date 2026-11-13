-- +goose Up
-- The clothing rail (S6g): a second trending rail with its own products. Each piece hangs as a see-through
-- cut-out from a leather shoulder hanger (clothes) or a leather strap (hats, belts, boots, wallets, anything else).
-- A toggle in Mission Control picks which rail the home page shows; both lists are kept. Live at once, like the
-- hanging rail: it is a merchandising choice, not product content.

-- Which rail the home page shows: the hanging rail of S6b or the clothing rail.
ALTER TABLE catalog.trending_rail ADD COLUMN style text NOT NULL DEFAULT 'hanging' CHECK (style IN ('hanging', 'clothing'));

-- The clothing rail's products in rail order, at most 12, with what each hangs from and its cut-outs: a leather
-- shoulder hanger, a leather strap, or 'photo' when the cut-outs already show their own hanger and hook. Without a
-- front cut-out a piece hangs as its normal photo in a leather frame. Back and side need a front.
CREATE TABLE catalog.clothing_rail (
  product_id      uuid PRIMARY KEY REFERENCES catalog.products (id) ON DELETE CASCADE,
  position        integer NOT NULL CHECK (position BETWEEN 0 AND 11),
  hang            text NOT NULL DEFAULT 'strap' CHECK (hang IN ('hanger', 'strap', 'photo')),
  front_asset_id  uuid REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  back_asset_id   uuid REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  side_asset_id   uuid REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  added_by        uuid,
  added_by_name   text NOT NULL CHECK (length(added_by_name) BETWEEN 1 AND 120),
  added_at        timestamptz NOT NULL DEFAULT now(),
  updated_by_name text NOT NULL CHECK (length(updated_by_name) BETWEEN 1 AND 120),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT clothing_rail_position_key UNIQUE (position) DEFERRABLE INITIALLY DEFERRED,
  CONSTRAINT clothing_rail_front_first CHECK (front_asset_id IS NOT NULL OR (back_asset_id IS NULL AND side_asset_id IS NULL))
);
CREATE INDEX clothing_rail_front_idx ON catalog.clothing_rail (front_asset_id);
CREATE INDEX clothing_rail_back_idx ON catalog.clothing_rail (back_asset_id);
CREATE INDEX clothing_rail_side_idx ON catalog.clothing_rail (side_asset_id);

-- What the store reads. Keys only, never URLs. A changed column later means a new version, never an edit.
CREATE VIEW content_public.trending_rail_v2 AS
SELECT enabled, eyebrow, heading, style FROM catalog.trending_rail;

-- Only live products with a size on sale, only while the rail is on, only finished pictures.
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

GRANT SELECT ON content_public.trending_rail_v2, catalog_public.clothing_rail_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.clothing_rail_v1;
DROP VIEW content_public.trending_rail_v2;
DROP TABLE catalog.clothing_rail;
ALTER TABLE catalog.trending_rail DROP COLUMN style;
