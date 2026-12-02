-- +goose Up
-- Help with this order alerts (S10a1-3): the team's email when a shopper opens a ticket, sent by the worker once per
-- ticket to the people who get order alerts. One row per ticket once its alert went out.
CREATE TABLE ops.ticket_alerts (
  ticket_id uuid PRIMARY KEY,
  sent_to   integer NOT NULL DEFAULT 0 CHECK (sent_to >= 0),
  sent_at   timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE ops.ticket_alerts;
