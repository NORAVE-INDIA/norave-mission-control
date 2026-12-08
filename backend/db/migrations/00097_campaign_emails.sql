-- The emails of a campaign (Phase 15, step 15d, 8 Dec 2026). Each is written here (subject, Markdown body, one button)
-- and kept until it is due: a draft is changed freely, a scheduled one waits for its time (calling it back makes it a
-- draft again), and when it is due Mission Control hands it to the store with its people in one signed call
-- (POST /internal/v1/messages/email); from then on the store sends it under every rule of 15a and keeps the send log
-- (commerce.message_sends, read here by the email's id). Stopping one that is going tells the store to call it off.
-- The checks match the store's commerce.campaign_emails, so a handover is never refused for its shape.
-- Plan: norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md 10.9.

-- +goose Up
CREATE TABLE content.campaign_emails (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  campaign_id     uuid NOT NULL REFERENCES content.campaigns (id) ON DELETE CASCADE,
  subject         text NOT NULL CHECK (char_length(btrim(subject)) BETWEEN 1 AND 150),
  body            text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 5000),
  button_label    text NOT NULL DEFAULT '' CHECK (char_length(button_label) <= 40),
  -- A store path with one leading slash, as the store accepts it; empty means no button.
  button_path     text NOT NULL DEFAULT '' CHECK (button_path = '' OR (button_path ~ '^/([^/\\]|$)' AND char_length(button_path) <= 300)),
  -- draft; scheduled (waiting for send_at); sent (handed to the store, which sends it a few at a time); stopped (called
  -- off after it was handed over: what had not gone never goes).
  state           text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'scheduled', 'sent', 'stopped')),
  send_at         timestamptz,
  -- When the store took it, and how many people it was given.
  handed_at       timestamptz,
  people          integer NOT NULL DEFAULT 0 CHECK (people >= 0),
  stopped_at      timestamptz,
  -- When the store heard about the stop; empty while the worker still has to tell it.
  stop_told_at    timestamptz,
  created_by_name text NOT NULL,
  updated_by_name text NOT NULL,
  sent_by_name    text,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT campaign_emails_state CHECK (
    (state = 'draft' AND send_at IS NULL AND handed_at IS NULL AND stopped_at IS NULL)
    OR (state = 'scheduled' AND send_at IS NOT NULL AND handed_at IS NULL AND stopped_at IS NULL)
    OR (state = 'sent' AND send_at IS NOT NULL AND handed_at IS NOT NULL AND stopped_at IS NULL)
    OR (state = 'stopped' AND send_at IS NOT NULL AND handed_at IS NOT NULL AND stopped_at IS NOT NULL))
);
CREATE INDEX campaign_emails_campaign_idx ON content.campaign_emails (campaign_id, created_at, id);
-- The worker's work: emails that are due, and stops the store has not heard about.
CREATE INDEX campaign_emails_due_idx ON content.campaign_emails (send_at) WHERE state = 'scheduled';
CREATE INDEX campaign_emails_stop_idx ON content.campaign_emails (stopped_at) WHERE state = 'stopped' AND stop_told_at IS NULL;

CREATE TRIGGER campaign_emails_touch_updated_at BEFORE UPDATE ON content.campaign_emails
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

-- +goose Down
DROP TABLE content.campaign_emails;
