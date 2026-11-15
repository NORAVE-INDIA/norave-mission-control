-- +goose Up
-- How a product is sold (S7e): notify (people join a list), preorder or ready (as today).
-- Every product starts as notify. It is edited in the product's working copy and published
-- with it, like the price. The store reads it as the last column of products_v1: the
-- existing columns stay exactly as they are, so a running store is not affected.

ALTER TABLE catalog.products
  ADD COLUMN sell_state text NOT NULL DEFAULT 'notify' CHECK (sell_state IN ('notify', 'preorder', 'ready'));

CREATE OR REPLACE VIEW catalog_public.products_v1 AS
SELECT p.id, p.slug, p.name, p.description, p.updated_at, p.sell_state
  FROM catalog.products p
 WHERE p.status = 'active' AND p.deleted_at IS NULL;

-- +goose Down
-- A view cannot lose a column, and other views are built on this one, so the column stays
-- in the view as a plain value while the table column goes.
CREATE OR REPLACE VIEW catalog_public.products_v1 AS
SELECT p.id, p.slug, p.name, p.description, p.updated_at, 'notify'::text AS sell_state
  FROM catalog.products p
 WHERE p.status = 'active' AND p.deleted_at IS NULL;

ALTER TABLE catalog.products DROP COLUMN sell_state;
