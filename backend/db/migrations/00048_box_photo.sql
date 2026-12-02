-- +goose Up
-- Proof for a claim (13b-3b): an optional photo of the packed box. It shows the shopper's name and address on the
-- label, so it is kept in the private bucket (never the media library) and shown only to people who may see the
-- address. The key changes with each new photo, so an old one is never served from a cache.
ALTER TABLE ops.order_parcels
  ADD COLUMN photo_key     text CHECK (photo_key ~ '^orders/[0-9a-f-]{36}/box-[0-9]+\.jpg$'),
  ADD COLUMN photo_by_name text CHECK (length(photo_by_name) BETWEEN 1 AND 120),
  ADD COLUMN photo_at      timestamptz,
  ADD CONSTRAINT order_parcels_photo_whole CHECK ((photo_key IS NULL) = (photo_at IS NULL));

-- +goose Down
ALTER TABLE ops.order_parcels DROP CONSTRAINT order_parcels_photo_whole,
  DROP COLUMN photo_at, DROP COLUMN photo_by_name, DROP COLUMN photo_key;
