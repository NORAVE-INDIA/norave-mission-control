-- The women's side (WOMENS-STORE-PLAN.md H4 and H6, 28 Dec 2026): each side has its own trending rail and its own
-- looks. A look for her side may be a whole scene with up to four closer photos beside it.
--
-- The rail's settings were one row (id true). Her row carries id false, so every query and view that asks for "id"
-- still finds only his row. The old views that read the table without asking are narrowed first: with two rows two of
-- them would fail and take the rail off the store.

-- +goose Up
CREATE OR REPLACE VIEW content_public.trending_rail_v1 AS
SELECT enabled, eyebrow, heading FROM catalog.trending_rail WHERE id;
CREATE OR REPLACE VIEW content_public.trending_rail_v2 AS
SELECT enabled, eyebrow, heading, style FROM catalog.trending_rail WHERE id;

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
 WHERE (SELECT r.enabled FROM catalog.trending_rail r WHERE r.id)
   AND EXISTS (SELECT 1 FROM catalog_public.variants_v2 v WHERE v.product_id = c.product_id);

-- The starred products: a place in the order is one per side, and a piece for everyone may hang on both rails.
ALTER TABLE catalog.trending ADD COLUMN side text NOT NULL DEFAULT 'men' CONSTRAINT trending_side_known CHECK (side IN ('men', 'women'));
CREATE OR REPLACE VIEW catalog_public.trending_v1 AS
SELECT t.product_id, t.position
  FROM catalog.trending t
  JOIN catalog_public.products_v1 p ON p.id = t.product_id
 WHERE t.side = 'men'
   AND (SELECT r.enabled FROM catalog.trending_rail r WHERE r.id)
   AND EXISTS (SELECT 1 FROM catalog_public.variants_v2 v WHERE v.product_id = t.product_id);
ALTER TABLE catalog.trending DROP CONSTRAINT trending_pkey, ADD PRIMARY KEY (side, product_id);
ALTER TABLE catalog.trending DROP CONSTRAINT trending_position_key,
  ADD CONSTRAINT trending_position_key UNIQUE (side, position) DEFERRABLE INITIALLY DEFERRED;
CREATE INDEX trending_product_idx ON catalog.trending (product_id);

ALTER TABLE catalog.trending_rail ADD COLUMN side text NOT NULL DEFAULT 'men' CONSTRAINT trending_rail_side_known CHECK (side IN ('men', 'women'));
ALTER TABLE catalog.trending_rail DROP CONSTRAINT trending_rail_id_check,
  ADD CONSTRAINT trending_rail_side_id CHECK (id = (side = 'men')),
  ADD CONSTRAINT trending_rail_side_key UNIQUE (side);
INSERT INTO catalog.trending_rail (id, side) VALUES (false, 'women');

-- Both rails for the store. made_for comes along so the store can leave out a piece that is not for the side asked for.
CREATE VIEW catalog_public.trending_v2 AS
SELECT t.side, t.product_id, t.position, p.made_for
  FROM catalog.trending t
  JOIN catalog_public.product_audience_v1 p ON p.id = t.product_id
  JOIN catalog.trending_rail r ON r.side = t.side AND r.enabled
 WHERE EXISTS (SELECT 1 FROM catalog_public.variants_v3 v WHERE v.product_id = t.product_id);
CREATE VIEW content_public.trending_rail_v3 AS
SELECT side, enabled, eyebrow, heading, style FROM catalog.trending_rail;

-- Looks: whose Lookbook they are in, a line under the title, and whether the photo is a cut-out or a whole scene with
-- the point that stays in view (in percent).
ALTER TABLE catalog.looks
  ADD COLUMN side    text NOT NULL DEFAULT 'men' CONSTRAINT looks_side_known CHECK (side IN ('men', 'women', 'both')),
  ADD COLUMN kind    text NOT NULL DEFAULT 'cut_out' CONSTRAINT looks_kind_known CHECK (kind IN ('cut_out', 'scene')),
  ADD COLUMN line    text NOT NULL DEFAULT '' CONSTRAINT looks_line_short CHECK (char_length(line) <= 160),
  ADD COLUMN focus_x integer NOT NULL DEFAULT 50 CHECK (focus_x BETWEEN 0 AND 100),
  ADD COLUMN focus_y integer NOT NULL DEFAULT 50 CHECK (focus_y BETWEEN 0 AND 100);

-- More photos of a scene, each with the piece it shows.
CREATE TABLE catalog.look_shots (
  look_id     uuid NOT NULL REFERENCES catalog.looks (id) ON DELETE CASCADE,
  position    integer NOT NULL CHECK (position BETWEEN 0 AND 3),
  asset_id    uuid NOT NULL REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  product_id  uuid REFERENCES catalog.products (id) ON DELETE SET NULL,
  focus_x     integer NOT NULL DEFAULT 50 CHECK (focus_x BETWEEN 0 AND 100),
  focus_y     integer NOT NULL DEFAULT 50 CHECK (focus_y BETWEEN 0 AND 100),
  PRIMARY KEY (look_id, position)
);
CREATE INDEX look_shots_asset_idx ON catalog.look_shots (asset_id);
CREATE INDEX look_shots_product_idx ON catalog.look_shots (product_id);

-- The store that is live now only knows cut-outs on his runway, so the old view keeps answering exactly that.
CREATE OR REPLACE VIEW catalog_public.looks_v1 AS
SELECT l.id, l.position, l.title, a.id AS asset_id, a.alt_text, a.width, a.height, a.variants,
       jsonb_agg(jsonb_build_object('product_id', lp.product_id, 'x', lp.x, 'y', lp.y) ORDER BY lp.position) AS pieces
  FROM catalog.looks l
  JOIN catalog.media_assets a ON a.id = l.asset_id AND a.status = 'ready' AND a.deleted_at IS NULL
  JOIN catalog.look_pieces lp ON lp.look_id = l.id
  JOIN catalog.products p ON p.id = lp.product_id AND p.status = 'active' AND p.deleted_at IS NULL
 WHERE l.visible AND l.deleted_at IS NULL AND l.side <> 'women' AND l.kind = 'cut_out'
 GROUP BY l.id, a.id;

CREATE VIEW catalog_public.looks_v2 AS
SELECT l.id, l.position, l.side, l.kind, l.title, l.line, l.focus_x, l.focus_y,
       a.id AS asset_id, a.alt_text, a.width, a.height, a.variants,
       jsonb_agg(jsonb_build_object('product_id', lp.product_id, 'x', lp.x, 'y', lp.y) ORDER BY lp.position) AS pieces,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('product_id', s.product_id, 'focus_x', s.focus_x, 'focus_y', s.focus_y,
                         'alt_text', sa.alt_text, 'width', sa.width, 'height', sa.height, 'variants', sa.variants) ORDER BY s.position)
                   FROM catalog.look_shots s
                   JOIN catalog.media_assets sa ON sa.id = s.asset_id AND sa.status = 'ready' AND sa.deleted_at IS NULL
                  WHERE s.look_id = l.id), '[]'::jsonb) AS shots
  FROM catalog.looks l
  JOIN catalog.media_assets a ON a.id = l.asset_id AND a.status = 'ready' AND a.deleted_at IS NULL
  JOIN catalog.look_pieces lp ON lp.look_id = l.id
  JOIN catalog.products p ON p.id = lp.product_id AND p.status = 'active' AND p.deleted_at IS NULL
 WHERE l.visible AND l.deleted_at IS NULL
 GROUP BY l.id, a.id;

GRANT SELECT ON catalog_public.trending_v2, content_public.trending_rail_v3, catalog_public.looks_v2 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.looks_v2;
CREATE OR REPLACE VIEW catalog_public.looks_v1 AS
SELECT l.id, l.position, l.title, a.id AS asset_id, a.alt_text, a.width, a.height, a.variants,
       jsonb_agg(jsonb_build_object('product_id', lp.product_id, 'x', lp.x, 'y', lp.y) ORDER BY lp.position) AS pieces
  FROM catalog.looks l
  JOIN catalog.media_assets a ON a.id = l.asset_id AND a.status = 'ready' AND a.deleted_at IS NULL
  JOIN catalog.look_pieces lp ON lp.look_id = l.id
  JOIN catalog.products p ON p.id = lp.product_id AND p.status = 'active' AND p.deleted_at IS NULL
 WHERE l.visible AND l.deleted_at IS NULL
 GROUP BY l.id, a.id;
DROP TABLE catalog.look_shots;
DELETE FROM catalog.looks WHERE side = 'women' OR kind = 'scene';
ALTER TABLE catalog.looks DROP COLUMN focus_y, DROP COLUMN focus_x, DROP COLUMN line, DROP COLUMN kind, DROP COLUMN side;
DROP VIEW content_public.trending_rail_v3;
DROP VIEW catalog_public.trending_v2;
DELETE FROM catalog.trending_rail WHERE side = 'women';
DELETE FROM catalog.trending WHERE side = 'women';
CREATE OR REPLACE VIEW catalog_public.trending_v1 AS
SELECT t.product_id, t.position
  FROM catalog.trending t
  JOIN catalog_public.products_v1 p ON p.id = t.product_id
 WHERE (SELECT r.enabled FROM catalog.trending_rail r)
   AND EXISTS (SELECT 1 FROM catalog_public.variants_v2 v WHERE v.product_id = t.product_id);
ALTER TABLE catalog.trending_rail DROP CONSTRAINT trending_rail_side_key, DROP CONSTRAINT trending_rail_side_id, DROP COLUMN side,
  ADD CONSTRAINT trending_rail_id_check CHECK (id);
DROP INDEX catalog.trending_product_idx;
ALTER TABLE catalog.trending DROP CONSTRAINT trending_position_key, DROP CONSTRAINT trending_pkey, DROP COLUMN side,
  ADD PRIMARY KEY (product_id), ADD CONSTRAINT trending_position_key UNIQUE (position) DEFERRABLE INITIALLY DEFERRED;
