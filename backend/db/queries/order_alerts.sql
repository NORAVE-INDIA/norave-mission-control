-- New order alerts (S9a-4d): the team's emails when an order is paid, sent by Mission Control's job, once per order.

-- name: OrderAlertsDue :many
-- Paid orders not alerted yet, from the last two hours only: the first run emails nothing older, and a run that
-- failed is tried again by the next ones. Oldest first.
SELECT o.id::text AS id, o.number, o.is_test, o.email AS shopper_email, o.total_paise, o.paid_at,
       COALESCE((SELECT max(l.dispatch_by) FROM commerce.order_lines l WHERE l.order_id = o.id)::text, '')::text AS leave_by,
       o.subtotal_paise, o.shipping_paise, o.discount_paise, COALESCE(o.code, '')::text AS code,
       COALESCE(o.ship_name, '')::text AS ship_name, COALESCE(o.ship_city, '')::text AS ship_city,
       COALESCE((SELECT p.method FROM commerce.payments p WHERE p.order_id = o.id AND p.status = 'captured'
                 ORDER BY p.created_at DESC, p.id DESC LIMIT 1), '')::text AS pay_method,
       COALESCE(o.gift, false)::bool AS gift
FROM commerce.orders o
WHERE o.paid_at >= now() - interval '2 hours'
  AND NOT EXISTS (SELECT 1 FROM ops.order_alerts a WHERE a.order_id = o.id)
ORDER BY o.paid_at, o.id
LIMIT 50;

-- name: OrderAlertLines :many
-- Each piece with its price, its batch when it is a pre-order, and the product's main photo as the store shows it.
SELECT l.product_name, l.size, l.colour, l.quantity, l.line_total_paise,
       COALESCE(b.number, 0)::int AS batch_number, COALESCE(l.piece_nos, '{}')::int[] AS piece_nos,
       COALESCE((SELECT a.variants FROM catalog.product_images pi JOIN catalog.media_assets a ON a.id = pi.asset_id
         WHERE pi.product_id = v.product_id AND pi.position = 0 AND a.status = 'ready' AND a.deleted_at IS NULL LIMIT 1), '[]'::jsonb)::jsonb AS image_variants
FROM commerce.order_lines l
LEFT JOIN catalog.batches b ON b.id = l.batch_id
LEFT JOIN catalog.variants v ON v.id = l.variant_id
WHERE l.order_id = sqlc.arg(order_id)::uuid
ORDER BY l.created_at, l.id;

-- name: ClaimOrderAlert :execrows
-- Taken by one run only; a second run at the same moment finds it taken and sends nothing.
INSERT INTO ops.order_alerts (order_id) VALUES (sqlc.arg(order_id)::uuid) ON CONFLICT (order_id) DO NOTHING;

-- name: SetOrderAlertSent :exec
UPDATE ops.order_alerts SET sent_to = sqlc.arg(sent_to)::int WHERE order_id = sqlc.arg(order_id)::uuid;

-- name: ReleaseOrderAlert :exec
-- No email went out: let the next run try again.
DELETE FROM ops.order_alerts WHERE order_id = sqlc.arg(order_id)::uuid;

-- name: OrderAlertRecipients :many
-- Everyone active whose switch is on, or who never chose and whose role has it on.
SELECT id::text AS id, email::text AS email, full_name, role FROM admin.staff_users
WHERE status = 'active'
  AND COALESCE(order_alerts, role IN ('owner', 'admin', 'operations'))
ORDER BY created_at, id;

-- name: StaffOrderAlerts :one
SELECT order_alerts, role FROM admin.staff_users WHERE id = sqlc.arg(id)::uuid;

-- name: SetStaffOrderAlerts :execrows
UPDATE admin.staff_users SET order_alerts = sqlc.arg(order_alerts)::boolean WHERE id = sqlc.arg(id)::uuid AND status = 'active';

-- Cancellation request alerts (S10a1-2): the team's email when a shopper asks to cancel, once per request.

-- name: CancelRequestAlertsDue :many
-- Open requests from the last day not alerted yet, oldest first: the first run emails nothing older.
SELECT c.id::text AS id, c.order_id::text AS order_id, o.number, o.is_test, o.email AS shopper_email, c.reason, c.requested_at
FROM commerce.cancel_requests c JOIN commerce.orders o ON o.id = c.order_id
WHERE c.state = 'open' AND c.requested_at >= now() - interval '1 day'
  AND NOT EXISTS (SELECT 1 FROM ops.cancel_request_alerts a WHERE a.request_id = c.id)
  -- One alert per order a day: a shopper who asks, keeps and asks again does not fill the team's inbox.
  AND NOT EXISTS (SELECT 1 FROM ops.cancel_request_alerts a JOIN commerce.cancel_requests c2 ON c2.id = a.request_id
                  WHERE c2.order_id = c.order_id AND a.sent_at >= now() - interval '1 day')
ORDER BY c.requested_at, c.id
LIMIT 50;

-- name: ClaimCancelRequestAlert :execrows
INSERT INTO ops.cancel_request_alerts (request_id) VALUES (sqlc.arg(request_id)::uuid) ON CONFLICT (request_id) DO NOTHING;

-- name: SetCancelRequestAlertSent :exec
UPDATE ops.cancel_request_alerts SET sent_to = sqlc.arg(sent_to)::int WHERE request_id = sqlc.arg(request_id)::uuid;

-- name: ReleaseCancelRequestAlert :exec
DELETE FROM ops.cancel_request_alerts WHERE request_id = sqlc.arg(request_id)::uuid;
