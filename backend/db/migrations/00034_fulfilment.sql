-- +goose Up
-- Pack, dispatch and delivered (S10a1-1, step 13b-1). Mission Control moves the order itself and, in the same
-- transaction, queues a signed notice so the store sends the shopper's email (order.shipped, order.delivered,
-- order.tracking). What the courier charged for a parcel is Mission Control's own number, kept here for profit per
-- order; the store never needs it.
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_event_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_event_check CHECK (event IN (
  'product.published', 'product.unpublished', 'product.archived', 'product.changed', 'product.deleted',
  'collection.published', 'collection.unpublished', 'collection.archived', 'collection.changed',
  'price.changed', 'site.published', 'trending.changed', 'store.hourly',
  'order.shipped', 'order.delivered', 'order.tracking'));
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_entity_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_entity_check CHECK (entity IN ('product', 'collection', 'site', 'trending', 'store', 'order'));

CREATE TABLE ops.order_parcels (
  order_id        uuid PRIMARY KEY,
  charge_paise    bigint CHECK (charge_paise BETWEEN 0 AND 10000000),
  created_by      uuid,
  created_by_name text NOT NULL CHECK (length(created_by_name) BETWEEN 1 AND 120),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now()
);
REVOKE DELETE ON ops.order_parcels FROM mc_api;

-- +goose Down
DROP TABLE ops.order_parcels;
DELETE FROM ops.outbox WHERE entity = 'order';
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_entity_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_entity_check CHECK (entity IN ('product', 'collection', 'site', 'trending', 'store'));
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_event_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_event_check CHECK (event IN (
  'product.published', 'product.unpublished', 'product.archived', 'product.changed', 'product.deleted',
  'collection.published', 'collection.unpublished', 'collection.archived', 'collection.changed',
  'price.changed', 'site.published', 'trending.changed', 'store.hourly'));
