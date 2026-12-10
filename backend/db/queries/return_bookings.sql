-- Book a return pickup with Shiprocket (Phase 5b3, 00106). One row per request, filled step by step; see the migration.

-- name: ReturnForPickup :one
-- A request on an order as its return pickup needs it: its step, the shopper's address it is collected from, and
-- the box the order went out in (NULL when none was recorded).
SELECT rr.id::text AS request_id, rr.number, rr.state, o.number AS order_number, o.is_test,
       COALESCE(o.ship_name, '')::text AS ship_name, COALESCE(o.ship_phone, '')::text AS ship_phone,
       COALESCE(o.ship_line1, '')::text AS ship_line1, COALESCE(o.ship_line2, '')::text AS ship_line2,
       COALESCE(o.ship_landmark, '')::text AS ship_landmark, COALESCE(o.ship_city, '')::text AS ship_city,
       COALESCE(o.ship_state_code, '')::text AS ship_state_code, COALESCE(o.ship_pincode, '')::text AS ship_pincode,
       b.weight_g, b.length_cm, b.width_cm, b.height_cm
FROM commerce.return_requests rr
JOIN commerce.orders o ON o.id = rr.order_id
LEFT JOIN ops.order_parcels b ON b.order_id = o.id
WHERE rr.order_id = sqlc.arg(order_id)::uuid AND rr.number = sqlc.arg(number)::text;

-- name: ReturnPickupPieces :many
-- The pieces coming back on one request, as Shiprocket declares them.
SELECT ol.sku, ol.product_name, ol.size, COALESCE(ol.colour, '')::text AS colour, rl.quantity, rl.reason, ol.unit_price_paise,
       COALESCE(p.hsn_code, '')::text AS hsn
FROM commerce.return_lines rl
JOIN commerce.order_lines ol ON ol.id = rl.order_line_id
LEFT JOIN catalog.variants v ON v.id = ol.variant_id
LEFT JOIN catalog.products p ON p.id = v.product_id
WHERE rl.request_id = sqlc.arg(request_id)::uuid
ORDER BY rl.id;

-- name: ClaimReturnBooking :one
-- Claims the request's booking for one person: a new row, or the row left by a booking that stopped half way. Nothing
-- is answered (no rows) while someone else books it, or within two minutes of a booking that stopped.
INSERT INTO ops.return_bookings (request_id, order_id, claimed_at, booked_by, booked_by_name)
VALUES (sqlc.arg(request_id)::uuid, sqlc.arg(order_id)::uuid, now(), sqlc.narg(booked_by)::uuid, sqlc.arg(booked_by_name)::text)
ON CONFLICT (request_id) DO UPDATE SET claimed_at = now(), booked_by = EXCLUDED.booked_by, booked_by_name = EXCLUDED.booked_by_name, updated_at = now()
WHERE ops.return_bookings.claimed_at IS NULL OR ops.return_bookings.claimed_at < now() - interval '2 minutes'
RETURNING sr_order_id, sr_shipment_id, courier_name, awb, pickup_on;

-- name: ReleaseReturnBooking :exec
UPDATE ops.return_bookings SET claimed_at = NULL, updated_at = now() WHERE request_id = sqlc.arg(request_id)::uuid;

-- name: SaveReturnBookingCreated :exec
UPDATE ops.return_bookings SET sr_order_id = sqlc.arg(sr_order_id), sr_shipment_id = sqlc.arg(sr_shipment_id), updated_at = now()
WHERE request_id = sqlc.arg(request_id)::uuid;

-- name: SaveReturnBookingAwb :exec
UPDATE ops.return_bookings SET courier_name = sqlc.arg(courier_name), awb = sqlc.arg(awb), updated_at = now()
WHERE request_id = sqlc.arg(request_id)::uuid;

-- name: SaveReturnBookingPickup :exec
-- What happened when the pickup was asked for: its day, or what went wrong (the other is cleared).
UPDATE ops.return_bookings SET pickup_on = sqlc.narg(pickup_on), pickup_error = sqlc.narg(pickup_error), pickup_asked_at = now(), updated_at = now()
WHERE request_id = sqlc.arg(request_id)::uuid;

-- name: OrderReturnBookings :many
-- The Shiprocket bookings of an order's requests, for its page.
SELECT request_id::text AS request_id, claimed_at, sr_shipment_id, courier_name, awb, pickup_on, pickup_error, booked_by_name
FROM ops.return_bookings WHERE order_id = sqlc.arg(order_id)::uuid;

-- name: ReturnBooking :one
SELECT sr_shipment_id, courier_name, awb, pickup_on, pickup_error
FROM ops.return_bookings WHERE request_id = sqlc.arg(request_id)::uuid;
