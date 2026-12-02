-- New order alerts (S9a-4d): the team's emails when an order is paid, sent by Mission Control's job, once per order.

-- name: OrderAlertsDue :many
-- Paid orders not alerted yet, from the last two hours only, so the first run never emails old orders and a run
-- that failed is tried again by the next ones. Oldest first.
SELECT o.id::text AS id, o.number, o.is_test, o.total_paise, o.paid_at,
       COALESCE((SELECT max(l.dispatch_by) FROM commerce.order_lines l WHERE l.order_id = o.id)::text, '')::text AS leave_by
FROM commerce.orders o
WHERE o.paid_at >= now() - interval '2 hours'
  AND NOT EXISTS (SELECT 1 FROM ops.order_alerts a WHERE a.order_id = o.id)
ORDER BY o.paid_at, o.id
LIMIT 50;

-- name: OrderAlertLines :many
SELECT l.product_name, l.size, l.colour, l.quantity FROM commerce.order_lines l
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
