-- Journeys (Phase 15, step 15f, 9 Dec 2026): emails that go on their own. Batch opening (a product's batch opens: the
-- Every new batch list), Back for your size (the same batch: that product's Notify me list), Checkout left behind (an
-- order left unpaid: one reminder) and Win back (a buyer quiet for a while: one email). Each is switched on or off and
-- has its own words here; the worker's tick job campaign_journeys finds who is due and hands each email to the store
-- (POST /internal/v1/messages/email, like a campaign email), which checks every rule of 15a when it sends.
-- Plan: norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md 10.11.

-- +goose Up
CREATE TABLE content.journeys (
  kind            text PRIMARY KEY CHECK (kind IN ('batch_opening', 'back_in_size', 'checkout_left', 'win_back')),
  is_on           boolean NOT NULL DEFAULT false,
  -- When it was last switched on: a batch opened or an order left before it never starts the journey.
  on_since        timestamptz,
  -- How long after the moment the email goes (Checkout left behind: hours after the order; Win back: after the last
  -- paid order). Up to a year.
  wait_hours      integer NOT NULL DEFAULT 0 CHECK (wait_hours BETWEEN 0 AND 8760),
  -- The words; NULL means the server's default words, so a new default reaches journeys nobody has changed.
  subject         text CHECK (char_length(btrim(subject)) BETWEEN 1 AND 150),
  body            text CHECK (char_length(body) BETWEEN 1 AND 5000),
  button_label    text CHECK (char_length(button_label) <= 40),
  -- The store page the button opens (Checkout left behind and Win back; the batch journeys open the product's page).
  button_path     text CHECK (button_path = '' OR (button_path ~ '^/([^/\\]|$)' AND char_length(button_path) <= 300)),
  updated_by_name text,
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT journeys_on_since CHECK (NOT is_on OR on_since IS NOT NULL)
);
CREATE TRIGGER journeys_touch_updated_at BEFORE UPDATE ON content.journeys
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

-- Batch opening is on from the start (roadmap), for batches opened from now on; the others wait to be switched on.
INSERT INTO content.journeys (kind, is_on, on_since, wait_hours) VALUES
  ('batch_opening', true, now(), 0),
  ('back_in_size', false, NULL, 0),
  ('checkout_left', false, NULL, 3),
  ('win_back', false, NULL, 2160);

-- Each email a journey handed to the store: one per batch (the batch journeys) or per order (the one person journeys).
-- Its id is the store's email id, fixed from the journey and the batch or order, so a retry hands the same email.
CREATE TABLE content.journey_emails (
  id            uuid PRIMARY KEY,
  kind          text NOT NULL REFERENCES content.journeys (kind),
  ref_id        uuid NOT NULL,
  -- The person, for Checkout left behind and Win back (at most one reminder a person a week).
  customer_id   uuid,
  people        integer NOT NULL CHECK (people >= 0),
  handed_at     timestamptz NOT NULL DEFAULT now(),
  -- A reminder called off because its order was paid before it went.
  called_off_at timestamptz,
  CONSTRAINT journey_emails_once UNIQUE (kind, ref_id)
);
CREATE INDEX journey_emails_customer_idx ON content.journey_emails (customer_id, handed_at DESC) WHERE customer_id IS NOT NULL;
-- Reminders that may still need calling off.
CREATE INDEX journey_emails_open_idx ON content.journey_emails (handed_at) WHERE kind = 'checkout_left' AND called_off_at IS NULL;

-- +goose Down
DROP TABLE content.journey_emails;
DROP TABLE content.journeys;
