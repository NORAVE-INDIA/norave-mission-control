-- +goose Up
-- Looks (S6h): one photo tagged with up to 8 products by pins. A look is shown as a runway on any store page
-- with a Lookbook section, and on the page of every product tagged in it. It replaces the per product lookbook
-- of 00014, whose table and view stay untouched and are no longer read after this step.

CREATE TABLE catalog.looks (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  asset_id    uuid NOT NULL REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  title       text NOT NULL DEFAULT '' CHECK (char_length(title) <= 80),
  position    integer NOT NULL CHECK (position BETWEEN 0 AND 23),
  visible     boolean NOT NULL DEFAULT false,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  deleted_at  timestamptz
);
CREATE INDEX looks_order_idx ON catalog.looks (position, created_at) WHERE deleted_at IS NULL;
CREATE INDEX looks_asset_idx ON catalog.looks (asset_id);

CREATE TRIGGER looks_touch_updated_at BEFORE UPDATE ON catalog.looks
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

CREATE TABLE catalog.look_pieces (
  look_id     uuid NOT NULL REFERENCES catalog.looks (id) ON DELETE CASCADE,
  product_id  uuid NOT NULL REFERENCES catalog.products (id) ON DELETE RESTRICT,
  x           numeric(5,4) NOT NULL CHECK (x >= 0 AND x <= 1),   -- pin across the photo, 0 left, 1 right
  y           numeric(5,4) NOT NULL CHECK (y >= 0 AND y <= 1),   -- pin down the photo, 0 top, 1 bottom
  position    integer NOT NULL CHECK (position BETWEEN 0 AND 7),
  PRIMARY KEY (look_id, product_id)
);
CREATE INDEX look_pieces_product_idx ON catalog.look_pieces (product_id);

-- What the store reads. Only visible, not deleted looks with a ready photo; pieces only of live products;
-- a look with no live piece left is not shown. Keys only, never URLs.
CREATE VIEW catalog_public.looks_v1 AS
SELECT l.id, l.position, l.title, a.id AS asset_id, a.alt_text, a.width, a.height, a.variants,
       jsonb_agg(jsonb_build_object('product_id', lp.product_id, 'x', lp.x, 'y', lp.y) ORDER BY lp.position) AS pieces
  FROM catalog.looks l
  JOIN catalog.media_assets a ON a.id = l.asset_id AND a.status = 'ready' AND a.deleted_at IS NULL
  JOIN catalog.look_pieces lp ON lp.look_id = l.id
  JOIN catalog.products p ON p.id = lp.product_id AND p.status = 'active' AND p.deleted_at IS NULL
 WHERE l.visible AND l.deleted_at IS NULL
 GROUP BY l.id, a.id;

GRANT SELECT ON catalog_public.looks_v1 TO store_api, mc_api, backup_reader;

-- Data step: every look of the old per product lookbook becomes a look. It is shown when that product's
-- lookbook switch was on. Only live (active, not deleted) owner products are migrated, as the old view showed only those. The owner product is a piece at (0.5, 0.4) and each old piece product sits at
-- x 0.85, with y spread from 0.2 down in steps of 0.12. Order follows the product then its look order, and
-- only the first 24 looks fit (the limit). A product that repeats inside a look is tagged once.
-- +goose StatementBegin
DO $$
DECLARE
  r record;
  new_id uuid;
  n integer := 0;
BEGIN
  FOR r IN
    SELECT pl.product_id, pl.asset_id, pl.piece_product_ids, p.lookbook_enabled, p.name
      FROM catalog.product_looks pl
      JOIN catalog.products p ON p.id = pl.product_id
     WHERE p.status = 'active' AND p.deleted_at IS NULL
     ORDER BY p.created_at, p.id, pl.position
     LIMIT 24
  LOOP
    INSERT INTO catalog.looks (asset_id, title, position, visible)
    VALUES (r.asset_id, left(r.name, 80), n, r.lookbook_enabled)
    RETURNING id INTO new_id;
    n := n + 1;

    INSERT INTO catalog.look_pieces (look_id, product_id, x, y, position)
    VALUES (new_id, r.product_id, 0.5, 0.4, 0);

    INSERT INTO catalog.look_pieces (look_id, product_id, x, y, position)
    SELECT new_id, t.pid, 0.85, least(0.2 + 0.12 * (t.rn - 1), 1), t.rn::integer
      FROM (
        SELECT pid, row_number() OVER (ORDER BY ord) AS rn
          FROM (SELECT DISTINCT ON (pid) pid, ord
                  FROM unnest(r.piece_product_ids) WITH ORDINALITY AS u(pid, ord)
                 WHERE pid <> r.product_id
                 ORDER BY pid, ord) first_seen
      ) t
     WHERE t.rn <= 7;
  END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP VIEW catalog_public.looks_v1;
DROP TABLE catalog.look_pieces;
DROP TABLE catalog.looks;
