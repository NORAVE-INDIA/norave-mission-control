-- +goose Up
-- S7b store pages: what the store needs for its category pages (live collections, with their covers and their live
-- products) and for the legal facts on a product page. Additive: no existing view changes. Keys only, never URLs,
-- as in product_images_v1: the store puts its public media address in front.

-- Live collections, with the cover when it is finished and not in the trash. position is the owner's order.
CREATE VIEW catalog_public.collections_v1 AS
SELECT c.id, c.slug, c.name, c.description, c.position, c.seo_title, c.seo_description,
       a.id AS cover_asset_id, a.alt_text AS cover_alt, a.width AS cover_width, a.height AS cover_height,
       a.variants AS cover_variants
  FROM catalog.collections c
  LEFT JOIN catalog.media_assets a ON a.id = c.cover_asset_id AND a.status = 'ready' AND a.deleted_at IS NULL
 WHERE c.status = 'active' AND c.deleted_at IS NULL;

-- The live products of each live collection, with the owner's order inside the collection. The published member
-- list: a draft member list waits in the collection's working copy until it is published.
CREATE VIEW catalog_public.collection_products_v1 AS
SELECT cp.collection_id, cp.product_id, cp.position
  FROM catalog.collection_products cp
  JOIN catalog.collections c ON c.id = cp.collection_id AND c.status = 'active' AND c.deleted_at IS NULL
  JOIN catalog.products p ON p.id = cp.product_id AND p.status = 'active' AND p.deleted_at IS NULL;

-- The facts the Legal Metrology rules ask a listing to show, for live products. made_on is the first of the month.
CREATE VIEW catalog_public.product_legal_v1 AS
SELECT p.id, p.country_of_origin, p.maker_kind, p.maker_name, p.maker_address, p.net_quantity_count,
       p.net_quantity_unit, p.made_on, p.made_kind, p.care_name, p.care_phone, p.care_email
  FROM catalog.products p
 WHERE p.status = 'active' AND p.deleted_at IS NULL;

GRANT SELECT ON catalog_public.collections_v1, catalog_public.collection_products_v1, catalog_public.product_legal_v1
  TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.product_legal_v1;
DROP VIEW catalog_public.collection_products_v1;
DROP VIEW catalog_public.collections_v1;
