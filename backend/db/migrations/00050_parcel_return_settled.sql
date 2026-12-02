-- +goose Up
-- Came back to us (13b-3c), two more ways a mark is settled: the courier's own delivered scan (it did reach the
-- shopper after all) and a mark taken back by the people who pack (made by mistake). 00049 is already applied.
ALTER TABLE ops.parcel_returns DROP CONSTRAINT parcel_returns_settled_how_check;
ALTER TABLE ops.parcel_returns ADD CONSTRAINT parcel_returns_settled_how_check
  CHECK (settled_how IN ('sent_again', 'refunded', 'delivered', 'withdrawn'));

-- +goose Down
ALTER TABLE ops.parcel_returns DROP CONSTRAINT parcel_returns_settled_how_check;
ALTER TABLE ops.parcel_returns ADD CONSTRAINT parcel_returns_settled_how_check CHECK (settled_how IN ('sent_again', 'refunded'));
