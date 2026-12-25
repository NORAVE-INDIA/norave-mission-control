-- Made for (REACH-PLAN.md R4, 24 Dec 2026): who a product is for, asked of every product by Google Shopping and read by
-- search engines. Every product starts as men (the owner's decision 5); the team changes it in the product editor. Kept
-- on the product row like the fit note, so a working copy, a publish and a duplicate carry it.

-- +goose Up
ALTER TABLE catalog.products
  ADD COLUMN made_for text NOT NULL DEFAULT 'men' CONSTRAINT products_made_for_known CHECK (made_for IN ('men', 'women', 'everyone'));

CREATE VIEW catalog_public.product_audience_v1 AS
SELECT p.id, p.made_for
  FROM catalog.products p
 WHERE p.status = 'active' AND p.deleted_at IS NULL;

GRANT SELECT ON catalog_public.product_audience_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.product_audience_v1;
ALTER TABLE catalog.products DROP COLUMN made_for;
