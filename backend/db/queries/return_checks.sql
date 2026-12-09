-- A returned piece is checked in (Phase 5b4, PHASE-5B-RETURNS-PLAN.md): found by its barcode or picked on its order,
-- then fine (back in stock) or not (kept out, with why, a note and a photo). Kept in ops.return_checks.

-- name: ReturnLineForCheck :one
-- One piece line of a request on an order, with its order number, the size it was and how many are checked already.
SELECT rr.id::text AS request_id, rr.state, o.number AS order_number, rl.quantity, ol.variant_id::text AS variant_id,
       ol.product_name, ol.size, COALESCE(ol.colour, '')::text AS colour,
       (SELECT COALESCE(sum(c.quantity), 0) FROM ops.return_checks c WHERE c.return_line_id = rl.id)::int AS checked
FROM commerce.return_lines rl
JOIN commerce.return_requests rr ON rr.id = rl.request_id
JOIN commerce.orders o ON o.id = rr.order_id
JOIN commerce.order_lines ol ON ol.id = rl.order_line_id
WHERE rr.order_id = sqlc.arg(order_id)::uuid AND rr.number = sqlc.arg(number)::text AND rl.id = sqlc.arg(line_id)::uuid;

-- name: LockReturnLine :exec
-- Two checks of one line wait for each other, so together they never check more pieces than came back.
SELECT pg_advisory_xact_lock(hashtextextended('return-line:' || sqlc.arg(line_id)::uuid::text, 0));

-- name: ReturnLineChecked :one
SELECT COALESCE(sum(quantity), 0)::int FROM ops.return_checks WHERE return_line_id = sqlc.arg(line_id)::uuid;

-- name: InsertReturnCheck :one
-- Zero rows means this tap was already kept (a second tap or a retry).
INSERT INTO ops.return_checks (order_id, request_id, return_line_id, variant_id, quantity, fine, why, note, photo_key,
                               request_key, checked_by, checked_by_name)
VALUES (sqlc.arg(order_id)::uuid, sqlc.arg(request_id)::uuid, sqlc.arg(line_id)::uuid, sqlc.arg(variant_id)::uuid,
        sqlc.arg(quantity)::int, sqlc.arg(fine)::bool, sqlc.narg(why)::text, sqlc.arg(note)::text, sqlc.narg(photo_key)::text,
        sqlc.arg(request_key)::uuid, sqlc.narg(checked_by)::uuid, sqlc.arg(checked_by_name)::text)
ON CONFLICT (request_key) DO NOTHING
RETURNING id::text;

-- name: ReturnToStock :one
SELECT catalog.return_to_stock(sqlc.arg(variant_id)::uuid, sqlc.arg(quantity)::int, sqlc.arg(order_id)::uuid,
                               sqlc.arg(actor)::text, sqlc.arg(note)::text, sqlc.arg(request_key)::uuid)::int AS stock_on_hand;

-- name: OrderReturnChecks :many
-- Every check on one order, oldest first, for its page.
SELECT id::text AS id, return_line_id::text AS line_id, quantity, fine, COALESCE(why, '')::text AS why, note,
       (photo_key IS NOT NULL)::bool AS photo, checked_by_name, created_at
FROM ops.return_checks WHERE order_id = sqlc.arg(order_id)::uuid
ORDER BY created_at, id;

-- name: ReturnCheckPhoto :one
SELECT photo_key FROM ops.return_checks
WHERE order_id = sqlc.arg(order_id)::uuid AND id = sqlc.arg(id)::uuid AND photo_key IS NOT NULL;

-- name: ReturnPiecesToCheck :many
-- A scanned size (5b4): the pieces of it still to check on requests coming back, the oldest request first.
SELECT o.id::text AS order_id, o.number AS order_number, rr.number, rl.id::text AS line_id, ol.product_name, ol.size,
       COALESCE(ol.colour, '')::text AS colour, rl.quantity,
       (SELECT COALESCE(sum(c.quantity), 0) FROM ops.return_checks c WHERE c.return_line_id = rl.id)::int AS checked
FROM commerce.return_requests rr
JOIN commerce.return_lines rl ON rl.request_id = rr.id
JOIN commerce.order_lines ol ON ol.id = rl.order_line_id
JOIN commerce.orders o ON o.id = rr.order_id
WHERE rr.state IN ('approved', 'pickup_booked', 'on_its_way', 'arrived') AND ol.variant_id = sqlc.arg(variant_id)::uuid
  AND rl.quantity > (SELECT COALESCE(sum(c.quantity), 0) FROM ops.return_checks c WHERE c.return_line_id = rl.id)
ORDER BY rr.asked_at, rl.id
LIMIT 20;

-- name: ReturnCheckKept :one
-- Whether this tap's check is already kept on this line (a second tap or a retry).
SELECT EXISTS (SELECT 1 FROM ops.return_checks WHERE request_key = sqlc.arg(request_key)::uuid AND return_line_id = sqlc.arg(line_id)::uuid);
