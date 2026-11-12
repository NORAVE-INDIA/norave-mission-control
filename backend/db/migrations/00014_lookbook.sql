-- +goose Up
-- The runway lookbook (S6a): a switch per product and its looks, see-through PNGs of the
-- model wearing the product, each with the other pieces worn in that look.

-- Whether a picture has see-through pixels, decided from its pixels when an upload is
-- confirmed. NULL means it was uploaded before this column existed and has not been checked.
ALTER TABLE catalog.media_assets ADD COLUMN has_alpha boolean;

ALTER TABLE catalog.products ADD COLUMN lookbook_enabled boolean NOT NULL DEFAULT false;

-- The live looks of a product, in runway order. A working copy holds the unpublished ones.
-- piece_product_ids are the products worn in the look, shown beside it with their prices.
CREATE TABLE catalog.product_looks (
  product_id        uuid NOT NULL REFERENCES catalog.products (id) ON DELETE RESTRICT,
  asset_id          uuid NOT NULL REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  position          integer NOT NULL CHECK (position BETWEEN 0 AND 11),
  piece_product_ids uuid[] NOT NULL DEFAULT '{}' CHECK (cardinality(piece_product_ids) <= 6),
  PRIMARY KEY (product_id, asset_id),
  CONSTRAINT product_looks_position_key UNIQUE (product_id, position) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX product_looks_asset_idx ON catalog.product_looks (asset_id);

-- What the store reads: only live products with the switch on, only finished pictures.
-- Keys only, never URLs. A changed column later means a _v2 view, never an edit.
CREATE VIEW catalog_public.product_looks_v1 AS
SELECT l.product_id, l.position, a.id AS asset_id, a.alt_text, a.width, a.height, a.variants, l.piece_product_ids
  FROM catalog.product_looks l
  JOIN catalog.products p ON p.id = l.product_id AND p.status = 'active' AND p.deleted_at IS NULL AND p.lookbook_enabled
  JOIN catalog.media_assets a ON a.id = l.asset_id AND a.status = 'ready' AND a.deleted_at IS NULL;

GRANT SELECT ON catalog_public.product_looks_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.product_looks_v1;
DROP TABLE catalog.product_looks;
ALTER TABLE catalog.products DROP COLUMN lookbook_enabled;
ALTER TABLE catalog.media_assets DROP COLUMN has_alpha;
