-- The team board (Phase 12, step 12e, 6 Dec 2026): cards for who is doing what, in To do, Doing and Done, instead of
-- WhatsApp. A card says what, a note, who it is for (or anyone), a due day (IST) and optionally a Mission Control page.
-- Plan: norave-workspace/08-strategy/tech/PHASE-12-SOURCING-PLAN.md, "12e in detail".

-- +goose Up
CREATE TABLE admin.board_cards (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  title            text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 140),
  note             text NOT NULL DEFAULT '' CHECK (char_length(note) <= 1000),
  lane             text NOT NULL DEFAULT 'todo' CHECK (lane IN ('todo', 'doing', 'done')),
  for_staff_id     uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  -- When it was last given to someone, so the Blinking Dot warns again when it is given again.
  assigned_at      timestamptz,
  assigned_by      uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  due_on           date,
  link             text NOT NULL DEFAULT '' CHECK (char_length(link) <= 300 AND (link = '' OR (link LIKE '/%' AND link NOT LIKE '//%'))),
  version          integer NOT NULL DEFAULT 1,
  created_by       uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  created_by_name  text NOT NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_by_name  text NOT NULL,
  updated_at       timestamptz NOT NULL DEFAULT now(),
  moved_at         timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT board_cards_assigned CHECK ((for_staff_id IS NULL) OR (assigned_at IS NOT NULL))
);
CREATE INDEX board_cards_lane_idx ON admin.board_cards (lane, moved_at DESC);
CREATE INDEX board_cards_for_idx ON admin.board_cards (for_staff_id, assigned_at) WHERE for_staff_id IS NOT NULL;

-- +goose Down
DROP TABLE admin.board_cards;
