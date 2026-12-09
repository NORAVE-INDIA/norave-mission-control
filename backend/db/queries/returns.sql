-- Returns and exchanges (Phase 5b2, PHASE-5B-RETURNS-PLAN.md). The store writes the shopper's request, its pieces and
-- photos; Mission Control reads them here and asks the store to approve or refuse (checkout's signed internal call).

-- name: OrderReturnRequests :many
-- Every request on one order, the newest first, with who answered by name and how many photos came with it.
SELECT rr.id::text AS request_id, rr.number, rr.state, rr.refuse_reason, rr.asked_at, rr.closed_at, rr.decided_at,
       rr.pickup_courier, rr.pickup_awb, rr.pickup_on,
       COALESCE(u.full_name, '')::text AS decided_by_name, rr.decided_by,
       (rr.exchange_order_id IS NOT NULL)::bool AS exchange,
       (SELECT count(*) FROM commerce.return_photos p WHERE p.request_id = rr.id)::int AS photos
FROM commerce.return_requests rr
LEFT JOIN admin.staff_users u ON rr.decided_by = 'mc:' || u.id::text
WHERE rr.order_id = sqlc.arg(order_id)::uuid
ORDER BY rr.asked_at DESC;

-- name: OrderReturnPieces :many
-- The pieces of every request on one order: the line (5b4 checks it in), the piece as bought, how many, why, and the
-- size asked for.
SELECT rr.number, rl.id::text AS line_id, ol.product_name, ol.size, COALESCE(ol.colour, '')::text AS colour, rl.quantity, rl.reason, rl.new_size
FROM commerce.return_lines rl
JOIN commerce.return_requests rr ON rr.id = rl.request_id
JOIN commerce.order_lines ol ON ol.id = rl.order_line_id
WHERE rr.order_id = sqlc.arg(order_id)::uuid
ORDER BY rl.id;

-- name: ReturnPhoto :one
-- One photo of a request on an order, by its place (1 to 4).
SELECT p.image
FROM commerce.return_photos p JOIN commerce.return_requests rr ON rr.id = p.request_id
WHERE rr.order_id = sqlc.arg(order_id)::uuid AND rr.number = sqlc.arg(number)::text AND p.position = sqlc.arg(position)::smallint;

-- name: OrderReturnNumber :one
-- The order's number and whether it holds this request, for the answer's audit row and log line.
SELECT o.number, (rr.id IS NOT NULL)::bool AS found
FROM commerce.orders o
LEFT JOIN commerce.return_requests rr ON rr.order_id = o.id AND rr.number = sqlc.arg(number)::text
WHERE o.id = sqlc.arg(order_id)::uuid;
