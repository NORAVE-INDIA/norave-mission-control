-- AI bots (Phase 2, SEO plan 3c, 4 Dec 2026): the words each AI button follows, editable in Settings like Velocity's
-- Bot Config. A bot is found by its fixed key, never its name (a rename must not break it). seed_hash is the hash of
-- the built-in words a bot started from: while the words still match it (nobody edited them), a release may bring
-- better built-in words; once edited, a bot is never overwritten. The house rules are not here: they stay in the
-- code and in every call, so a bot edit can never switch them off.

-- +goose Up
CREATE TABLE admin.ai_bots (
  bot_key     text PRIMARY KEY CHECK (bot_key ~ '^[a-z_]{2,40}$'),
  name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
  description text NOT NULL DEFAULT '' CHECK (length(description) <= 300),
  prompt      text NOT NULL CHECK (length(prompt) BETWEEN 1 AND 4000),
  enabled     boolean NOT NULL DEFAULT true,
  seed_hash   text NOT NULL,
  updated_by  uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  updated_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE admin.ai_bots;
