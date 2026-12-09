-- +goose Up
-- Book with Shiprocket (Phase 5a2): one booking per order, filled step by step (Shiprocket's order, the tracking number
-- with its courier, the pickup, the label) so a booking stopped half way is taken up from the last step that worked and
-- Shiprocket never gets the order twice. claimed_at is set while a person books; a claim older than two minutes was
-- left by a stopped Mission Control and may be taken over.
CREATE TABLE ops.order_bookings (
  order_id        uuid PRIMARY KEY,
  claimed_at      timestamptz,
  sr_order_id     bigint CHECK (sr_order_id > 0),
  sr_shipment_id  bigint CHECK (sr_shipment_id > 0),
  courier_id      integer CHECK (courier_id > 0),
  courier_name    text CHECK (length(courier_name) BETWEEN 1 AND 80),
  awb             text CHECK (length(awb) BETWEEN 1 AND 40),
  rate_paise      bigint CHECK (rate_paise BETWEEN 0 AND 10000000),
  days            integer CHECK (days BETWEEN 0 AND 60),
  -- The pickup: the day Shiprocket gave, or what went wrong when it was asked (cleared when a later ask works).
  pickup_on       date,
  pickup_error    text CHECK (length(pickup_error) BETWEEN 1 AND 300),
  pickup_asked_at timestamptz,
  label_url       text CHECK (length(label_url) BETWEEN 1 AND 1000),
  booked_by       uuid,
  booked_by_name  text NOT NULL CHECK (length(booked_by_name) BETWEEN 1 AND 120),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT order_bookings_shipment_whole CHECK ((sr_order_id IS NULL) = (sr_shipment_id IS NULL)),
  CONSTRAINT order_bookings_awb_whole CHECK ((awb IS NULL) = (courier_name IS NULL))
);
-- The Blinking Dot's "A pickup was not booked" reads the failed ones.
CREATE INDEX order_bookings_pickup_failed ON ops.order_bookings (pickup_asked_at) WHERE pickup_error IS NOT NULL;
REVOKE TRUNCATE ON ops.order_bookings FROM mc_api;

-- +goose Down
DROP TABLE ops.order_bookings;
