-- +goose Up
-- Forgot password: a link emailed to a team member to choose a new password. Only a hash of the link's token is
-- kept, it works once, and it closes 30 minutes after it is made. A new request closes the older links.
CREATE TABLE admin.password_resets (
  id          uuid PRIMARY KEY DEFAULT uuidv7(),
  staff_id    uuid NOT NULL REFERENCES admin.staff_users (id) ON DELETE CASCADE,
  token_hash  bytea NOT NULL UNIQUE,
  expires_at  timestamptz NOT NULL,
  used_at     timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX password_resets_staff_created_idx ON admin.password_resets (staff_id, created_at DESC);

-- +goose Down
DROP TABLE admin.password_resets;
