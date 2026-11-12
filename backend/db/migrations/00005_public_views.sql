-- +goose Up
-- The versioned contract the store reads. Changing a column later means a new
-- _v2 view next to _v1 (expand then contract), never editing a _v1 view.

CREATE VIEW catalog_public.products_v1 AS
SELECT p.id, p.slug, p.name, p.description, p.updated_at
  FROM catalog.products p
 WHERE p.status = 'active' AND p.deleted_at IS NULL;

CREATE VIEW catalog_public.variants_v1 AS
SELECT v.id, v.product_id, v.sku, v.size, v.colour, v.price_paise, v.mrp_paise, v.position,
       greatest(v.stock_on_hand - coalesce(r.reserved_now, 0), 0)::integer AS available
  FROM catalog.variants v
  JOIN catalog.products p ON p.id = v.product_id AND p.status = 'active' AND p.deleted_at IS NULL
  LEFT JOIN LATERAL (
    SELECT sum(sr.quantity) AS reserved_now
      FROM catalog.stock_reservations sr
     WHERE sr.variant_id = v.id AND sr.status = 'active' AND sr.expires_at > now()
  ) r ON true
 WHERE v.status = 'active';

CREATE VIEW content_public.site_v1 AS
SELECT s.version, s.payload, s.published_at
  FROM content.site_versions s
 WHERE s.status = 'published';

GRANT SELECT ON catalog_public.products_v1, catalog_public.variants_v1, content_public.site_v1
  TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW content_public.site_v1;
DROP VIEW catalog_public.variants_v1;
DROP VIEW catalog_public.products_v1;
