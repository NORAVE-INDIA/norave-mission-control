-- Pinned pages (5 Dec 2026): each person's pinned menu items, in the order they pinned them, so the menu reads the same
-- on every device. Only how their own menu looks: no business data. Plan: norave-workspace/08-strategy/tech/PINNED-PAGES-PLAN.md.

-- +goose Up
-- Every session lookup reads this table: never wait long for its lock.
SET lock_timeout = '5s';
ALTER TABLE admin.staff_users ADD COLUMN nav_pins text[] NOT NULL DEFAULT '{}'
  CONSTRAINT staff_users_nav_pins_max CHECK (cardinality(nav_pins) <= 8);

-- +goose Down
ALTER TABLE admin.staff_users DROP COLUMN nav_pins;
