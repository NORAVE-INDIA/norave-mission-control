-- Complaints, Help with this order (S10a1-3). The store writes the tickets; Mission Control reads them here and asks
-- the store to reply, note and close (internal/orders/tickets.go). Tickets are counted in IST calendar days.

-- name: TicketsList :many
-- One page of tickets. state: "open" (open or answered, the oldest first, as the clock runs) or "closed" (the newest
-- closed first) or NULL for all.
SELECT t.id::text AS id, t.number, t.topic, t.state, t.opened_at, t.answered_at, t.closed_at,
       o.id::text AS order_id, o.number AS order_number, COALESCE(o.ship_name, '')::text AS ship_name, o.is_test,
       COALESCE((SELECT m.author FROM commerce.ticket_messages m WHERE m.ticket_id = t.id AND m.author <> 'note' ORDER BY m.id DESC LIMIT 1), '')::text AS last_author,
       count(*) OVER ()::bigint AS total_rows
FROM commerce.order_tickets t
JOIN commerce.orders o ON o.id = t.order_id
WHERE (sqlc.narg(state)::text IS NULL
       OR (sqlc.narg(state)::text = 'open' AND t.state <> 'closed')
       OR (sqlc.narg(state)::text = 'closed' AND t.state = 'closed'))
ORDER BY CASE WHEN sqlc.narg(state)::text = 'closed' THEN t.closed_at END DESC,
         t.opened_at ASC, t.id
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: TicketCounts :one
-- The tabs and the dashboard tile: open tickets, those past three and four weeks, and closed ones.
SELECT count(*) FILTER (WHERE state <> 'closed')::int AS open,
       count(*) FILTER (WHERE state <> 'closed' AND opened_at <= now() - interval '21 days')::int AS amber,
       count(*) FILTER (WHERE state <> 'closed' AND opened_at <= now() - interval '28 days')::int AS red,
       count(*) FILTER (WHERE state = 'closed')::int AS closed
FROM commerce.order_tickets;

-- name: TicketGet :one
SELECT t.id::text AS id, t.number, t.topic, t.state, t.outcome, t.opened_at, t.answered_at, t.closed_at,
       o.id::text AS order_id, o.number AS order_number, o.email::text AS email, COALESCE(o.ship_name, '')::text AS ship_name, o.is_test
FROM commerce.order_tickets t JOIN commerce.orders o ON o.id = t.order_id
WHERE t.id = sqlc.arg(id)::uuid;

-- name: TicketMessages :many
-- The whole conversation, the team's notes included, with the team member's name.
SELECT m.author, m.body, m.created_at, COALESCE(u.full_name, '')::text AS by_name
FROM commerce.ticket_messages m
LEFT JOIN admin.staff_users u ON m.actor = 'mc:' || u.id::text
WHERE m.ticket_id = sqlc.arg(ticket_id)::uuid
ORDER BY m.id;

-- name: OrderTicketsBrief :many
-- The tickets of one order, for its sheet.
SELECT id::text AS id, number, topic, state, opened_at FROM commerce.order_tickets
WHERE order_id = sqlc.arg(order_id)::uuid
ORDER BY opened_at DESC;

-- name: TicketAlertsDue :many
-- Tickets opened in the last day not alerted yet, oldest first: the first run emails nothing older.
SELECT t.id::text AS id, t.number, t.topic, t.opened_at, o.id::text AS order_id, o.number AS order_number, o.is_test,
       COALESCE((SELECT m.body FROM commerce.ticket_messages m WHERE m.ticket_id = t.id ORDER BY m.id LIMIT 1), '')::text AS first_message
FROM commerce.order_tickets t JOIN commerce.orders o ON o.id = t.order_id
WHERE t.opened_at >= now() - interval '1 day'
  AND NOT EXISTS (SELECT 1 FROM ops.ticket_alerts a WHERE a.ticket_id = t.id)
ORDER BY t.opened_at, t.id
LIMIT 50;

-- name: ClaimTicketAlert :execrows
INSERT INTO ops.ticket_alerts (ticket_id) VALUES (sqlc.arg(ticket_id)::uuid) ON CONFLICT (ticket_id) DO NOTHING;

-- name: SetTicketAlertSent :exec
UPDATE ops.ticket_alerts SET sent_to = sqlc.arg(sent_to)::int WHERE ticket_id = sqlc.arg(ticket_id)::uuid;

-- name: ReleaseTicketAlert :exec
DELETE FROM ops.ticket_alerts WHERE ticket_id = sqlc.arg(ticket_id)::uuid;
