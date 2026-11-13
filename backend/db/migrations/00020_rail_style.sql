-- +goose Up
-- The clothing rail (S6g): a second style for the trending rail, where each piece hangs on a leather hanger or
-- strap as a see-through cut-out. Like the rest of the rail it is live at once, a merchandising choice.

-- Which rail the home page shows: the hanging rail of S6b or the clothing rail.
ALTER TABLE catalog.trending_rail ADD COLUMN style text NOT NULL DEFAULT 'hanging' CHECK (style IN ('hanging', 'clothing'));

-- The cut-outs a product hangs with on the clothing rail, kept when the product is unstarred so starring it again
-- brings them back. hang says what it hangs from: a shoulder hanger (clothes) or a leather strap (hats, belts,
-- boots, wallets and anything else). The back and side pictures are optional and need a front picture.
CREATE TABLE catalog.rail_pictures (
  product_id      uuid PRIMARY KEY REFERENCES catalog.products (id) ON DELETE CASCADE,
  hang            text NOT NULL DEFAULT 'strap' CHECK (hang IN ('hanger', 'strap')),
  front_asset_id  uuid REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  back_asset_id   uuid REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  side_asset_id   uuid REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  updated_by_name text NOT NULL CHECK (length(updated_by_name) BETWEEN 1 AND 120),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT rail_pictures_front_first CHECK (front_asset_id IS NOT NULL OR (back_asset_id IS NULL AND side_asset_id IS NULL))
);
CREATE INDEX rail_pictures_front_idx ON catalog.rail_pictures (front_asset_id);
CREATE INDEX rail_pictures_back_idx ON catalog.rail_pictures (back_asset_id);
CREATE INDEX rail_pictures_side_idx ON catalog.rail_pictures (side_asset_id);

-- What the store reads. Keys only, never URLs. A changed column later means a _v3 view, never an edit.
CREATE VIEW content_public.trending_rail_v2 AS
SELECT enabled, eyebrow, heading, style FROM catalog.trending_rail;

-- Only pieces on the live rail, only finished pictures; a piece without a usable front picture has no row and
-- hangs as its normal photo.
CREATE VIEW catalog_public.rail_pictures_v1 AS
SELECT r.product_id, r.hang,
       f.variants AS front_variants, f.width AS front_width, f.height AS front_height,
       b.variants AS back_variants, s.variants AS side_variants
  FROM catalog.rail_pictures r
  JOIN catalog_public.trending_v1 t ON t.product_id = r.product_id
  JOIN catalog.media_assets f ON f.id = r.front_asset_id AND f.status = 'ready' AND f.deleted_at IS NULL
  LEFT JOIN catalog.media_assets b ON b.id = r.back_asset_id AND b.status = 'ready' AND b.deleted_at IS NULL
  LEFT JOIN catalog.media_assets s ON s.id = r.side_asset_id AND s.status = 'ready' AND s.deleted_at IS NULL;

GRANT SELECT ON content_public.trending_rail_v2, catalog_public.rail_pictures_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.rail_pictures_v1;
DROP VIEW content_public.trending_rail_v2;
DROP TABLE catalog.rail_pictures;
ALTER TABLE catalog.trending_rail DROP COLUMN style;
