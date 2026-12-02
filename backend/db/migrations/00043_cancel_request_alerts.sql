-- +goose Up
-- Cancellation request alerts (S10a1-2): the team's email when a shopper asks to cancel, sent by the worker once
-- per request to the people who get order alerts. One row per request once its alert went out.
CREATE TABLE ops.cancel_request_alerts (
  request_id uuid PRIMARY KEY,
  sent_to    integer NOT NULL DEFAULT 0 CHECK (sent_to >= 0),
  sent_at    timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE ops.cancel_request_alerts;
