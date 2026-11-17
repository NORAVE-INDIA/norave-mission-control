-- +goose Up
-- The trending rail (S6b): products starred in Mission Control hang on a rail on the store's home page.
-- Starring is live at once, like stock: it is a merchandising choice, not product content.

-- The starred products in rail order. At most 12.
CREATE TABLE catalog.trending (
  product_id      uuid PRIMARY KEY REFERENCES catalog.products (id) ON DELETE CASCADE,
  position        integer NOT NULL CHECK (position BETWEEN 0 AND 11),
  starred_by      uuid,
  starred_by_name text NOT NULL CHECK (length(starred_by_name) BETWEEN 1 AND 120),
  starred_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT trending_position_key UNIQUE (position) DEFERRABLE INITIALLY DEFERRED
);

-- Whether the home page shows the rail, and its words. One row.
CREATE TABLE catalog.trending_rail (
  id              boolean PRIMARY KEY DEFAULT true CHECK (id),
  enabled         boolean NOT NULL DEFAULT false,
  eyebrow         text NOT NULL DEFAULT 'Trending' CHECK (length(eyebrow) <= 40),
  heading         text NOT NULL DEFAULT 'On the rail this week' CHECK (length(heading) <= 80),
  updated_by_name text,
  updated_at      timestamptz NOT NULL DEFAULT now()
);
INSERT INTO catalog.trending_rail DEFAULT VALUES;

-- What the store reads. Only live products with at least one size on sale, in rail order, and only while the
-- rail is switched on. No rows means no rail. A changed column later means a _v2 view, never an edit.
CREATE VIEW catalog_public.trending_v1 AS
SELECT t.product_id, t.position
  FROM catalog.trending t
  JOIN catalog_public.products_v1 p ON p.id = t.product_id
 WHERE (SELECT r.enabled FROM catalog.trending_rail r)
   AND EXISTS (SELECT 1 FROM catalog_public.variants_v2 v WHERE v.product_id = t.product_id);

CREATE VIEW content_public.trending_rail_v1 AS
SELECT enabled, eyebrow, heading FROM catalog.trending_rail;

GRANT SELECT ON catalog_public.trending_v1, content_public.trending_rail_v1 TO store_api, mc_api, backup_reader;

-- The store is told when the rail changes.
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_event_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_event_check CHECK (event IN (
  'product.published', 'product.unpublished', 'product.archived', 'product.changed', 'product.deleted',
  'collection.published', 'collection.unpublished', 'collection.archived', 'collection.changed',
  'price.changed', 'site.published', 'trending.changed'));
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_entity_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_entity_check CHECK (entity IN ('product', 'collection', 'site', 'trending'));

-- +goose Down
DELETE FROM ops.outbox WHERE event = 'trending.changed';
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_entity_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_entity_check CHECK (entity IN ('product', 'collection', 'site'));
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_event_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_event_check CHECK (event IN (
  'product.published', 'product.unpublished', 'product.archived', 'product.changed', 'product.deleted',
  'collection.published', 'collection.unpublished', 'collection.archived', 'collection.changed',
  'price.changed', 'site.published'));
DROP VIEW content_public.trending_rail_v1;
DROP VIEW catalog_public.trending_v1;
DROP TABLE catalog.trending_rail;
DROP TABLE catalog.trending;
