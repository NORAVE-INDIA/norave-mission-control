-- +goose Up
-- A later batch date reaches its orders (step 13b-2c): Mission Control queues order.new_date for each paid order
-- holding the batch's pieces, so the store emails that shopper the new date.
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_event_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_event_check CHECK (event IN (
  'product.published', 'product.unpublished', 'product.archived', 'product.changed', 'product.deleted',
  'collection.published', 'collection.unpublished', 'collection.archived', 'collection.changed',
  'price.changed', 'site.published', 'trending.changed', 'store.hourly',
  'order.shipped', 'order.delivered', 'order.tracking', 'order.address', 'order.new_date'));

-- +goose Down
DELETE FROM ops.outbox WHERE event = 'order.new_date';
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_event_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_event_check CHECK (event IN (
  'product.published', 'product.unpublished', 'product.archived', 'product.changed', 'product.deleted',
  'collection.published', 'collection.unpublished', 'collection.archived', 'collection.changed',
  'price.changed', 'site.published', 'trending.changed', 'store.hourly',
  'order.shipped', 'order.delivered', 'order.tracking', 'order.address'));
