-- +goose Up
-- A change that gave up and is no longer wanted (an old test, or one the store has since had another way) can be
-- set aside from the Publishing queue instead of being retried. It is kept, never removed, so the record stays.
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_status_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_status_check CHECK (status IN ('pending', 'sent', 'dead', 'dismissed'));
ALTER TABLE ops.outbox ADD COLUMN dismissed_at timestamptz;

-- +goose Down
UPDATE ops.outbox SET status = 'dead' WHERE status = 'dismissed';
ALTER TABLE ops.outbox DROP COLUMN dismissed_at;
ALTER TABLE ops.outbox DROP CONSTRAINT outbox_status_check;
ALTER TABLE ops.outbox ADD CONSTRAINT outbox_status_check CHECK (status IN ('pending', 'sent', 'dead'));
