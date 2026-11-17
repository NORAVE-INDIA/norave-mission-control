-- +goose Up
-- The search title and search description the owner writes for a live product, so
-- the store can use them on the product page. Additive: products_v1 is untouched.
-- Either value can be empty, and the store then falls back to the product name.

CREATE VIEW catalog_public.product_seo_v1 AS
SELECT p.id, p.seo_title, p.seo_description
  FROM catalog.products p
 WHERE p.status = 'active' AND p.deleted_at IS NULL;

GRANT SELECT ON catalog_public.product_seo_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.product_seo_v1;
