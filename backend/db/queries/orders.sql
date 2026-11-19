-- Orders (S9a-3). The store writes commerce.orders and everything under it; Mission Control reads them here. The
-- address copy and phone are read only for people with orders.view_contact, the service leaves them out otherwise.

-- name: OrdersList :many
-- One page of orders, newest first. status is optional (NULL means all); q matches the order number, and the email
-- or the name on the order only when contact is true (people who may see them), so a search never reveals them.
SELECT o.id::text AS id, o.number, o.email::text AS email, COALESCE(o.ship_name, '')::text AS ship_name,
       o.status, o.total_paise, o.is_test, o.created_at, o.paid_at,
       COALESCE((SELECT sum(l.quantity) FROM commerce.order_lines l WHERE l.order_id = o.id), 0)::int AS pieces,
       COALESCE(lp.method, '')::text AS pay_method, COALESCE(lp.status, '')::text AS pay_status,
       count(*) OVER ()::bigint AS total_rows
FROM commerce.orders o
LEFT JOIN LATERAL (
    SELECT p.method, p.status FROM commerce.payments p WHERE p.order_id = o.id ORDER BY p.created_at DESC, p.id DESC LIMIT 1
) lp ON true
WHERE (sqlc.narg(status)::text IS NULL OR o.status = sqlc.narg(status)::text)
  AND (sqlc.narg(q)::text IS NULL OR o.number ILIKE '%' || sqlc.narg(q)::text || '%'
       OR (sqlc.arg(contact)::bool AND (o.email::text ILIKE '%' || sqlc.narg(q)::text || '%'
                                        OR o.ship_name ILIKE '%' || sqlc.narg(q)::text || '%')))
ORDER BY o.created_at DESC, o.id DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: OrdersByBatch :many
-- One page of the paid and later orders holding pieces of one batch, newest first.
SELECT o.id::text AS id, o.number, o.email::text AS email, COALESCE(o.ship_name, '')::text AS ship_name,
       o.status, o.total_paise, o.is_test, o.created_at, o.paid_at,
       COALESCE(sum(l.quantity), 0)::int AS pieces,
       -- The piece numbers are gathered apart, so a line holding two numbers never counts its pieces twice.
       COALESCE((SELECT array_agg(n ORDER BY n) FROM commerce.order_lines l2 CROSS JOIN LATERAL unnest(l2.piece_nos) AS n
                 WHERE l2.order_id = o.id AND l2.batch_id = sqlc.arg(batch_id)::uuid), '{}')::int[] AS piece_nos,
       count(*) OVER ()::bigint AS total_rows
FROM commerce.orders o
JOIN commerce.order_lines l ON l.order_id = o.id AND l.batch_id = sqlc.arg(batch_id)::uuid
WHERE o.status <> 'pending_payment'
GROUP BY o.id
ORDER BY o.created_at DESC, o.id DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: OrderGet :one
SELECT o.id::text AS id, o.number, o.email::text AS email, COALESCE(o.customer_id::text, '')::text AS customer_id, o.status,
       o.subtotal_paise, o.shipping_paise, o.discount_paise, o.total_paise,
       COALESCE(o.ship_name, '')::text AS ship_name, COALESCE(o.ship_phone, '')::text AS ship_phone,
       COALESCE(o.ship_line1, '')::text AS ship_line1, COALESCE(o.ship_line2, '')::text AS ship_line2,
       COALESCE(o.ship_landmark, '')::text AS ship_landmark, COALESCE(o.ship_city, '')::text AS ship_city,
       COALESCE(o.ship_state_code, '')::text AS ship_state_code, COALESCE(o.ship_pincode, '')::text AS ship_pincode,
       COALESCE(o.ship_note, '')::text AS ship_note, COALESCE(o.gstin, '')::text AS gstin,
       COALESCE(o.pay_engine, '')::text AS pay_engine, COALESCE(o.pay_mode, '')::text AS pay_mode, o.is_test,
       o.created_at, o.paid_at, o.cancelled_at, COALESCE(o.cancel_reason, '')::text AS cancel_reason
FROM commerce.orders o
WHERE o.id = sqlc.arg(id)::uuid;

-- name: OrderLines :many
SELECT l.id::text AS id, l.product_name, l.sku, l.size, l.colour, l.unit_price_paise, l.quantity, l.line_total_paise,
       COALESCE(l.batch_id::text, '')::text AS batch_id, COALESCE(b.number, 0)::int AS batch_number, l.dispatch_by,
       COALESCE(l.piece_nos, '{}')::int[] AS piece_nos
FROM commerce.order_lines l
LEFT JOIN catalog.batches b ON b.id = l.batch_id
WHERE l.order_id = sqlc.arg(order_id)::uuid
ORDER BY l.created_at, l.id;

-- name: OrderPayments :many
SELECT p.id::text AS id, p.engine, p.mode, p.provider_order_id, COALESCE(p.provider_payment_id, '')::text AS provider_payment_id,
       p.amount_paise, p.status, COALESCE(p.method, '')::text AS method, COALESCE(p.failure_reason, '')::text AS failure_reason,
       p.captured_at, p.created_at
FROM commerce.payments p
WHERE p.order_id = sqlc.arg(order_id)::uuid
ORDER BY p.created_at, p.id;

-- name: OrderRefunds :many
SELECT r.id::text AS id, r.amount_paise, r.reason, COALESCE(r.provider_refund_id, '')::text AS provider_refund_id,
       r.status, r.actor, COALESCE(s.full_name, '')::text AS actor_name, r.created_at, r.updated_at
FROM commerce.refunds r
LEFT JOIN admin.staff_users s ON s.id = CASE WHEN r.actor ~ '^mc:[0-9a-f-]{36}$' THEN substr(r.actor, 4)::uuid END
WHERE r.order_id = sqlc.arg(order_id)::uuid
ORDER BY r.created_at, r.id;

-- name: OrderEvents :many
-- The order's timeline. A Mission Control actor is shown by name; the id is cast only when well formed, so the
-- staff key is matched by its index and a strange actor never breaks the query.
SELECT e.id, COALESCE(e.from_status, '')::text AS from_status, e.to_status, e.actor,
       COALESCE(s.full_name, '')::text AS actor_name, COALESCE(e.note, '')::text AS note, e.created_at
FROM commerce.order_events e
LEFT JOIN admin.staff_users s ON s.id = CASE WHEN e.actor ~ '^mc:[0-9a-f-]{36}$' THEN substr(e.actor, 4)::uuid END
WHERE e.order_id = sqlc.arg(order_id)::uuid
ORDER BY e.created_at, e.id;

-- name: OrderEmails :many
-- The order emails the store tried, and how each went (sent, failed, or email not set up).
SELECT e.kind, e.status, e.at FROM commerce.order_emails e WHERE e.order_id = sqlc.arg(order_id)::uuid ORDER BY e.at, e.id;

-- name: BatchState :one
-- A batch's state, so its orders are refunded only while it can still be called off.
SELECT b.state FROM catalog.batches b WHERE b.id = sqlc.arg(batch_id)::uuid;

-- name: BatchOrdersToRefund :many
-- The paid orders still holding pieces of a batch, oldest first, for calling the batch off.
SELECT o.id::text AS id, o.number, o.created_at
FROM commerce.orders o
WHERE o.status = 'paid'
  AND EXISTS (SELECT 1 FROM catalog.batch_pieces x WHERE x.batch_id = sqlc.arg(batch_id)::uuid AND x.order_id = o.id AND x.state = 'held')
ORDER BY o.created_at, o.id
LIMIT 100;

-- name: BatchHeldOrders :one
-- How many orders still hold pieces of a batch.
SELECT count(DISTINCT x.order_id)::int FROM catalog.batch_pieces x WHERE x.batch_id = sqlc.arg(batch_id)::uuid AND x.state = 'held';
