-- +goose Up
-- A profile picture for each person: the storage key of a small square WebP in
-- the public media bucket (never a URL, the address is built when a response is
-- made). Null means no picture, and the initials are shown instead.

ALTER TABLE admin.staff_users ADD COLUMN avatar_key text
  CHECK (avatar_key IS NULL OR avatar_key ~ '^avatars/[0-9a-f-]{36}/[0-9a-f]{32}\.webp$');

-- +goose Down
ALTER TABLE admin.staff_users DROP COLUMN avatar_key;
