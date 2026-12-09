-- The address check before dispatch (Phase 5a1, 00102). The address it checked is fingerprinted with ops.address_key,
-- so a check of an address since changed counts as no check.

-- name: AddressChecksDue :many
-- Paid or packed real orders whose address was never checked, changed since, or whose couriers could not be asked
-- within the last hour; oldest paid first.
SELECT o.id::text AS id, o.number::text AS number, COALESCE(o.ship_phone, '')::text AS phone,
       COALESCE(o.ship_line1, '')::text AS line1, COALESCE(o.ship_line2, '')::text AS line2,
       COALESCE(o.ship_landmark, '')::text AS landmark, COALESCE(o.ship_pincode, '')::text AS pincode,
       ops.address_key(o.ship_phone, o.ship_line1, o.ship_line2, o.ship_landmark, o.ship_city, o.ship_state_code, o.ship_pincode)::text AS address_key
FROM commerce.orders o
LEFT JOIN ops.order_address_checks c ON c.order_id = o.id
WHERE o.status IN ('paid', 'packed') AND NOT o.is_test
  AND (c.order_id IS NULL
       OR c.address_key <> ops.address_key(o.ship_phone, o.ship_line1, o.ship_line2, o.ship_landmark, o.ship_city, o.ship_state_code, o.ship_pincode)
       OR (NOT c.couriers_checked AND c.checked_at < now() - interval '1 hour'))
ORDER BY o.paid_at NULLS LAST, o.id
LIMIT sqlc.arg(max_rows)::int;

-- name: AddressToCheck :one
-- One order's address, to check it again at once after it was changed.
SELECT o.id::text AS id, o.number::text AS number, COALESCE(o.ship_phone, '')::text AS phone,
       COALESCE(o.ship_line1, '')::text AS line1, COALESCE(o.ship_line2, '')::text AS line2,
       COALESCE(o.ship_landmark, '')::text AS landmark, COALESCE(o.ship_pincode, '')::text AS pincode,
       ops.address_key(o.ship_phone, o.ship_line1, o.ship_line2, o.ship_landmark, o.ship_city, o.ship_state_code, o.ship_pincode)::text AS address_key
FROM commerce.orders o
WHERE o.id = sqlc.arg(order_id)::uuid AND o.status IN ('paid', 'packed') AND NOT o.is_test;

-- name: SaveAddressCheck :exec
-- The check's result. "It is right" is kept only while the address is the one it was given for.
INSERT INTO ops.order_address_checks (order_id, address_key, problems, couriers_checked)
VALUES (sqlc.arg(order_id)::uuid, sqlc.arg(address_key)::text, sqlc.arg(problems)::text[], sqlc.arg(couriers_checked)::bool)
ON CONFLICT (order_id) DO UPDATE SET
  problems = EXCLUDED.problems, couriers_checked = EXCLUDED.couriers_checked, checked_at = now(),
  fine_by = CASE WHEN ops.order_address_checks.address_key = EXCLUDED.address_key THEN ops.order_address_checks.fine_by END,
  fine_by_name = CASE WHEN ops.order_address_checks.address_key = EXCLUDED.address_key THEN ops.order_address_checks.fine_by_name END,
  fine_at = CASE WHEN ops.order_address_checks.address_key = EXCLUDED.address_key THEN ops.order_address_checks.fine_at END,
  address_key = EXCLUDED.address_key;

-- name: OrderAddressCheck :one
-- An order's check, only when it is of the address the order has now.
SELECT c.problems::text[] AS problems, c.checked_at, c.fine_by_name, c.fine_at
FROM ops.order_address_checks c
JOIN commerce.orders o ON o.id = c.order_id
WHERE c.order_id = sqlc.arg(order_id)::uuid
  AND c.address_key = ops.address_key(o.ship_phone, o.ship_line1, o.ship_line2, o.ship_landmark, o.ship_city, o.ship_state_code, o.ship_pincode);

-- name: MarkAddressFine :one
-- "It is right": a person says the flagged address is the right one. Only on a current check that found something,
-- once; the number comes back for the audit row.
UPDATE ops.order_address_checks c
SET fine_by = sqlc.narg(fine_by)::uuid, fine_by_name = sqlc.arg(fine_by_name)::text, fine_at = now()
FROM commerce.orders o
WHERE c.order_id = sqlc.arg(order_id)::uuid AND o.id = c.order_id AND o.status IN ('paid', 'packed')
  AND cardinality(c.problems) > 0 AND c.fine_at IS NULL
  AND c.address_key = ops.address_key(o.ship_phone, o.ship_line1, o.ship_line2, o.ship_landmark, o.ship_city, o.ship_state_code, o.ship_pincode)
RETURNING o.number::text AS number, c.problems::text[] AS problems;
