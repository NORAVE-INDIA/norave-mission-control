-- Wear it with (store UX step U4, 19 Dec 2026): up to four pieces the team picks to wear with a product, in the
-- chosen order. A list on the product row and not a table of pairs, because a product's working copy and its publish
-- copy the product row, and the list moves with it like the fit note. A pick deleted or taken off the store later is
-- simply left out by the view. Plan: norave-workspace/08-strategy/tech/STORE-UX-PLAN.md, U4.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION catalog.no_repeats(ids uuid[]) RETURNS boolean
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
  SELECT count(*) = count(DISTINCT x) FROM unnest(ids) AS x
$$;
-- +goose StatementEnd

ALTER TABLE catalog.products
  ADD COLUMN pairs uuid[] NOT NULL DEFAULT '{}',
  ADD CONSTRAINT products_pairs_shape CHECK (
    cardinality(pairs) <= 4 AND array_position(pairs, NULL) IS NULL AND NOT (id = ANY (pairs)) AND catalog.no_repeats(pairs)
  );

-- A live product's picks that are live too, in the chosen order (position from 1).
CREATE VIEW catalog_public.product_pairs_v1 AS
SELECT p.id AS product_id, x.pair_id, x.ord::integer AS position
  FROM catalog.products p
 CROSS JOIN LATERAL unnest(p.pairs) WITH ORDINALITY AS x (pair_id, ord)
  JOIN catalog.products q ON q.id = x.pair_id AND q.status = 'active' AND q.deleted_at IS NULL
 WHERE p.status = 'active' AND p.deleted_at IS NULL;

GRANT SELECT ON catalog_public.product_pairs_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.product_pairs_v1;
ALTER TABLE catalog.products DROP CONSTRAINT products_pairs_shape, DROP COLUMN pairs;
DROP FUNCTION catalog.no_repeats(uuid[]);
