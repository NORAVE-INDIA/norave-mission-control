-- +goose Up
-- The store has no scheduler of its own, so Mission Control's tick queues one signed store.hourly notice an hour
-- (dedupe key per hour) and the store runs its hourly clean up when it arrives: old bags, ended sign ins, codes,
-- visit events past 90 days and the daily visit totals. Free: no extra scheduler job.
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_event_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_event_check CHECK (event IN (
  'product.published', 'product.unpublished', 'product.archived', 'product.changed', 'product.deleted',
  'collection.published', 'collection.unpublished', 'collection.archived', 'collection.changed',
  'price.changed', 'site.published', 'trending.changed', 'store.hourly'));
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_entity_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_entity_check CHECK (entity IN ('product', 'collection', 'site', 'trending', 'store'));

-- +goose Down
DELETE FROM ops.outbox WHERE event = 'store.hourly';
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_entity_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_entity_check CHECK (entity IN ('product', 'collection', 'site', 'trending'));
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_event_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_event_check CHECK (event IN (
  'product.published', 'product.unpublished', 'product.archived', 'product.changed', 'product.deleted',
  'collection.published', 'collection.unpublished', 'collection.archived', 'collection.changed',
  'price.changed', 'site.published', 'trending.changed'));
