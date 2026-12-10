-- Returns and exchanges (Phase 5b2, PHASE-5B-RETURNS-PLAN.md). The store writes the shopper's request, its pieces and
-- photos; Mission Control reads them here and asks the store to approve or refuse (checkout's signed internal call).

-- name: OrderReturnRequests :many
-- Every request on one order, the newest first, with who answered by name and how many photos came with it; once
-- settled (5b5), who settled it, why pieces were sent back, the exchange order and the request's own refund.
SELECT rr.id::text AS request_id, rr.number, rr.state, rr.refuse_reason, rr.asked_at, rr.closed_at, rr.decided_at,
       rr.pickup_courier, rr.pickup_awb, rr.pickup_on,
       COALESCE(u.full_name, '')::text AS decided_by_name, rr.decided_by,
       EXISTS (SELECT 1 FROM commerce.return_lines x WHERE x.request_id = rr.id AND x.reason = 'size')::bool AS exchange,
       (SELECT count(*) FROM commerce.return_photos p WHERE p.request_id = rr.id)::int AS photos,
       COALESCE(su.full_name, '')::text AS settled_by_name, rr.send_back_reason,
       COALESCE(xo.id::text, '')::text AS exchange_order_id, COALESCE(xo.number, '')::text AS exchange_number,
       COALESCE(rf.status, '')::text AS refund_status, COALESCE(rf.amount_paise, 0)::bigint AS refund_paise
FROM commerce.return_requests rr
LEFT JOIN admin.staff_users u ON rr.decided_by = 'mc:' || u.id::text
LEFT JOIN admin.staff_users su ON rr.settled_by = 'mc:' || su.id::text
LEFT JOIN commerce.orders xo ON xo.id = rr.exchange_order_id
LEFT JOIN LATERAL (SELECT f.status, f.amount_paise FROM commerce.refunds f WHERE f.return_id = rr.id
                   ORDER BY f.created_at DESC LIMIT 1) rf ON true
WHERE rr.order_id = sqlc.arg(order_id)::uuid
ORDER BY rr.asked_at DESC;

-- name: OrderReturnPieces :many
-- The pieces of every request on one order: the line (5b4 checks it in), the piece as bought, how many, why, and the
-- size asked for.
SELECT rr.number, rl.id::text AS line_id, ol.product_name, ol.size, COALESCE(ol.colour, '')::text AS colour, rl.quantity, rl.reason, rl.new_size,
       rl.outcome, rl.refund_paise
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

-- name: ReturnToSettle :many
-- A request's pieces as settling it needs them (5b5): the order, the request's step, each piece's size as bought, why
-- it came back, the size asked for, and how many of it were checked in and how many of those were fine.
SELECT o.number AS order_number, o.is_test, rr.state, rl.id::text AS line_id, COALESCE(ol.variant_id::text, '')::text AS variant_id,
       ol.product_name, ol.size, rl.quantity, rl.reason, COALESCE(rl.new_size, '')::text AS new_size, rl.outcome,
       (SELECT COALESCE(sum(c.quantity), 0) FROM ops.return_checks c WHERE c.return_line_id = rl.id)::int AS checked,
       (SELECT COALESCE(sum(c.quantity), 0) FROM ops.return_checks c WHERE c.return_line_id = rl.id AND c.fine)::int AS fine,
       COALESCE((SELECT f.status FROM commerce.refunds f WHERE f.return_id = rr.id ORDER BY f.created_at DESC LIMIT 1), '')::text AS refund_status
FROM commerce.return_requests rr
JOIN commerce.orders o ON o.id = rr.order_id
JOIN commerce.return_lines rl ON rl.request_id = rr.id
JOIN commerce.order_lines ol ON ol.id = rl.order_line_id
WHERE rr.order_id = sqlc.arg(order_id)::uuid AND rr.number = sqlc.arg(number)::text
ORDER BY rl.id;
