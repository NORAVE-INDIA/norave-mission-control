-- +goose Up
-- New order alerts (S9a-4d). Each person's switch lives on their own row: NULL follows the role (on for owners,
-- admins and operations, off for the rest), true or false is their own choice in Account settings. order_alerts
-- holds one row per order once its alert went out, so a paid order is emailed once, however often the job runs.
ALTER TABLE admin.staff_users ADD COLUMN order_alerts boolean;

CREATE TABLE ops.order_alerts (
  order_id uuid PRIMARY KEY,
  sent_to  integer NOT NULL DEFAULT 0 CHECK (sent_to >= 0),
  sent_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE ops.order_alerts;
ALTER TABLE admin.staff_users DROP COLUMN order_alerts;
