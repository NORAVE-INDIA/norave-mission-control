-- Private calendar links (Phase 15, step 15e, 8 Dec 2026). Each member may make one link to every campaign's days and
-- emails, added once in Google Calendar (Other calendars, From URL), which reads it every few hours. The address holds
-- a random secret; only its SHA-256 is kept, so the link is shown once when made. Making a new one replaces the old,
-- which stops at once. Every read checks that the member is active and their role still sees campaigns.
-- Plan: norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md 10.10.

-- +goose Up
CREATE TABLE admin.calendar_feeds (
  staff_id   uuid PRIMARY KEY REFERENCES admin.staff_users (id) ON DELETE CASCADE,
  token_hash bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
  created_at timestamptz NOT NULL DEFAULT now(),
  -- When a calendar last read the link, kept at most once an hour.
  read_at    timestamptz
);

-- +goose Down
DROP TABLE admin.calendar_feeds;
