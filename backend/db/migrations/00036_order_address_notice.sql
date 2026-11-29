-- +goose Up
-- Change the address before packing (step 13b-2b): Mission Control queues order.address so the store emails the
-- shopper the new address.
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_event_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_event_check CHECK (event IN (
  'product.published', 'product.unpublished', 'product.archived', 'product.changed', 'product.deleted',
  'collection.published', 'collection.unpublished', 'collection.archived', 'collection.changed',
  'price.changed', 'site.published', 'trending.changed', 'store.hourly',
  'order.shipped', 'order.delivered', 'order.tracking', 'order.address'));

-- +goose Down
DELETE FROM ops.outbox WHERE event = 'order.address';
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_event_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_event_check CHECK (event IN (
  'product.published', 'product.unpublished', 'product.archived', 'product.changed', 'product.deleted',
  'collection.published', 'collection.unpublished', 'collection.archived', 'collection.changed',
  'price.changed', 'site.published', 'trending.changed', 'store.hourly',
  'order.shipped', 'order.delivered', 'order.tracking'));
