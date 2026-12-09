-- Book with Shiprocket (Phase 5a2, 00103). One row per order, filled step by step; see the migration.

-- name: ClaimBooking :one
-- Claims the order's booking for one person: a new row, or the row left by a booking that stopped half way. Nothing is
-- answered (no rows) while someone else books it, or within two minutes of a booking that stopped.
INSERT INTO ops.order_bookings (order_id, claimed_at, booked_by, booked_by_name)
VALUES (sqlc.arg(order_id)::uuid, now(), sqlc.narg(booked_by)::uuid, sqlc.arg(booked_by_name)::text)
ON CONFLICT (order_id) DO UPDATE SET claimed_at = now(), booked_by = EXCLUDED.booked_by, booked_by_name = EXCLUDED.booked_by_name, updated_at = now()
WHERE ops.order_bookings.claimed_at IS NULL OR ops.order_bookings.claimed_at < now() - interval '2 minutes'
RETURNING order_id::text AS order_id, sr_order_id, sr_shipment_id, courier_id, courier_name, awb, rate_paise, days;

-- name: ReleaseBooking :exec
-- The person is done with it, whether every step worked or not.
UPDATE ops.order_bookings SET claimed_at = NULL, updated_at = now() WHERE order_id = sqlc.arg(order_id)::uuid;

-- name: SaveBookingCreated :exec
-- Shiprocket's order for it was made.
UPDATE ops.order_bookings SET sr_order_id = sqlc.arg(sr_order_id), sr_shipment_id = sqlc.arg(sr_shipment_id), updated_at = now()
WHERE order_id = sqlc.arg(order_id)::uuid;

-- name: SaveBookingAwb :exec
-- The tracking number and the courier that took it, with what it costs and its days.
UPDATE ops.order_bookings SET courier_id = sqlc.arg(courier_id), courier_name = sqlc.arg(courier_name), awb = sqlc.arg(awb),
       rate_paise = sqlc.arg(rate_paise), days = sqlc.arg(days), updated_at = now()
WHERE order_id = sqlc.arg(order_id)::uuid;

-- name: SaveBookingPickup :exec
-- What happened when the pickup was asked for: its day, or what went wrong (the other is cleared).
UPDATE ops.order_bookings SET pickup_on = sqlc.narg(pickup_on), pickup_error = sqlc.narg(pickup_error), pickup_asked_at = now(), updated_at = now()
WHERE order_id = sqlc.arg(order_id)::uuid;

-- name: SaveBookingLabel :exec
UPDATE ops.order_bookings SET label_url = sqlc.arg(label_url), updated_at = now() WHERE order_id = sqlc.arg(order_id)::uuid;

-- name: OrderBooking :one
-- The order's booking, for its page.
SELECT order_id::text AS order_id, claimed_at, sr_order_id, sr_shipment_id, courier_name, awb, rate_paise, days, pickup_on, pickup_error,
       pickup_asked_at, label_url, booked_by_name, created_at
FROM ops.order_bookings WHERE order_id = sqlc.arg(order_id)::uuid;

-- name: DeleteBooking :exec
-- A booking cancelled in Shiprocket: the order can be booked again from the start.
DELETE FROM ops.order_bookings WHERE order_id = sqlc.arg(order_id)::uuid;
