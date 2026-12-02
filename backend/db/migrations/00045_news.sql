-- +goose Up
-- Blinking Dot (S10a1-4): what each team member has seen. News itself is read from the facts already stored (orders,
-- requests to cancel, tickets), so only "seen" and "looked at the list" are kept here, one row per person. Removed
-- with the person; rows older than 60 days are cleared by the daily clean up.
CREATE TABLE admin.news_seen (
  staff_id uuid NOT NULL REFERENCES admin.staff_users (id) ON DELETE CASCADE,
  kind     text NOT NULL CHECK (kind ~ '^[a-z_]{1,40}$'),
  item_key text NOT NULL CHECK (length(item_key) BETWEEN 1 AND 64),
  seen_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (staff_id, kind, item_key)
);
CREATE INDEX news_seen_at_idx ON admin.news_seen (seen_at);

-- When the person last looked at a tab's list: a dot blinks until then, and stays steady until the item is opened.
CREATE TABLE admin.news_looked (
  staff_id  uuid NOT NULL REFERENCES admin.staff_users (id) ON DELETE CASCADE,
  tab       text NOT NULL CHECK (tab ~ '^/[a-z/-]{1,60}$'),
  looked_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (staff_id, tab)
);

-- +goose Down
DROP TABLE admin.news_looked;
DROP TABLE admin.news_seen;
