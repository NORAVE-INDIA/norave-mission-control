-- Private calendar links (Phase 15, step 15e, 8 Dec 2026). Each member may make one link to every campaign's days and
-- emails, added once in Google Calendar (Other calendars, From URL), which reads it every few hours. The address holds
-- a random secret; only its SHA-256 is kept, so the link is shown once when made. Making a new one replaces the old,
-- which stops at once. Every read checks that the member is active and their role still sees campaigns, and a new
-- password or a change to their login code ends the link, as it ends their connected apps.
-- Plan: norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md 10.10.

-- +goose Up
CREATE TABLE admin.calendar_feeds (
  staff_id   uuid PRIMARY KEY REFERENCES admin.staff_users (id) ON DELETE CASCADE,
  token_hash bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
  created_at timestamptz NOT NULL DEFAULT now(),
  -- When a calendar last read the link, kept at most once an hour.
  read_at    timestamptz
);

-- +goose StatementBegin
CREATE FUNCTION admin.end_calendar_feed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  DELETE FROM admin.calendar_feeds WHERE staff_id = NEW.id;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER staff_users_end_calendar_feed AFTER UPDATE ON admin.staff_users FOR EACH ROW
  WHEN (OLD.password_changed_at IS DISTINCT FROM NEW.password_changed_at
        OR OLD.two_factor_on IS DISTINCT FROM NEW.two_factor_on OR OLD.totp_secret_enc IS DISTINCT FROM NEW.totp_secret_enc)
  EXECUTE FUNCTION admin.end_calendar_feed();

-- +goose Down
DROP TRIGGER staff_users_end_calendar_feed ON admin.staff_users;
DROP FUNCTION admin.end_calendar_feed();
DROP TABLE admin.calendar_feeds;
