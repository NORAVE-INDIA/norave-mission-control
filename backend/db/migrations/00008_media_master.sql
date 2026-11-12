-- +goose Up
-- Keep a master of every image: a metadata free copy (at most 4096 pixels on the long side)
-- in the private bucket. New crops are cut from it. Images uploaded before this migration
-- have no master (the key is NULL) and are cut from their largest original variant.
ALTER TABLE catalog.media_assets ADD COLUMN master_key text;

-- +goose Down
ALTER TABLE catalog.media_assets DROP COLUMN master_key;
