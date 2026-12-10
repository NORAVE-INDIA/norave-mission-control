-- +goose Up
-- Book a return pickup with Shiprocket (Phase 5b3): one booking per return request, filled step by step (Shiprocket's
-- return order, the tracking number with its courier, the pickup) so a booking stopped half way goes on from the last
-- step that worked and Shiprocket never gets the return twice. As ops.order_bookings (00103): claimed_at is set while
-- a person books, and a claim older than two minutes was left by a stopped Mission Control and may be taken over. A
-- pickup booked by hand has no row here: the store keeps it, and the audit log says who typed it.
CREATE TABLE ops.return_bookings (
  request_id      uuid PRIMARY KEY,
  order_id        uuid NOT NULL,
  claimed_at      timestamptz,
  sr_order_id     bigint CHECK (sr_order_id > 0),
  sr_shipment_id  bigint CHECK (sr_shipment_id > 0),
  courier_name    text CHECK (length(courier_name) BETWEEN 1 AND 80),
  awb             text CHECK (length(awb) BETWEEN 1 AND 40),
  -- The pickup: the day Shiprocket gave, or what went wrong when it was asked (cleared when a later ask works).
  pickup_on       date,
  pickup_error    text CHECK (length(pickup_error) BETWEEN 1 AND 300),
  pickup_asked_at timestamptz,
  booked_by       uuid,
  booked_by_name  text NOT NULL CHECK (length(booked_by_name) BETWEEN 1 AND 120),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT return_bookings_shipment_whole CHECK ((sr_order_id IS NULL) = (sr_shipment_id IS NULL)),
  CONSTRAINT return_bookings_awb_whole CHECK ((awb IS NULL) = (courier_name IS NULL))
);
-- The order page reads an order's bookings; the Blinking Dot's "A pickup was not booked" reads the failed ones.
CREATE INDEX return_bookings_order ON ops.return_bookings (order_id);
CREATE INDEX return_bookings_pickup_failed ON ops.return_bookings (pickup_asked_at) WHERE pickup_error IS NOT NULL;
REVOKE TRUNCATE ON ops.return_bookings FROM mc_api;

-- +goose Down
DROP TABLE ops.return_bookings;
