-- Complaints, Help with this order (S10a1-3). The store writes the tickets; Mission Control reads them here and asks
-- the store to reply, note and close (internal/orders/tickets.go). Tickets are counted in IST calendar days.
-- A question from the contact page (G4) has no order: the asker's name and email stand on the ticket. They are read
-- through to_jsonb, so these queries also run on a store whose migration 00060 has not landed yet.

-- name: TicketsList :many
-- One page of tickets. state: "open" (open or answered, the oldest first, as the clock runs) or "closed" (the newest
-- closed first) or NULL for all.
SELECT t.id::text AS id, t.number, t.topic, t.state, t.opened_at, t.answered_at, t.closed_at,
       COALESCE(o.id::text, '')::text AS order_id, COALESCE(o.number, '')::text AS order_number,
       COALESCE(o.ship_name, to_jsonb(t)->>'name', '')::text AS ship_name, COALESCE(o.is_test, false)::bool AS is_test,
       COALESCE((SELECT m.author FROM commerce.ticket_messages m WHERE m.ticket_id = t.id AND m.author <> 'note' ORDER BY m.id DESC LIMIT 1), '')::text AS last_author,
       count(*) OVER ()::bigint AS total_rows
FROM commerce.order_tickets t
LEFT JOIN commerce.orders o ON o.id = t.order_id
WHERE (sqlc.narg(state)::text IS NULL
       OR (sqlc.narg(state)::text = 'open' AND t.state <> 'closed')
       OR (sqlc.narg(state)::text = 'closed' AND t.state = 'closed'))
ORDER BY CASE WHEN sqlc.narg(state)::text = 'closed' THEN t.closed_at END DESC,
         t.opened_at ASC, t.id
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: TicketCounts :one
-- The tabs and the dashboard tile: open tickets, those past three and four weeks, and closed ones.
-- Counted in IST calendar days, the same as each row's clock (ticketClock).
SELECT count(*) FILTER (WHERE state <> 'closed')::int AS open,
       count(*) FILTER (WHERE state <> 'closed' AND (now() AT TIME ZONE 'Asia/Kolkata')::date - (opened_at AT TIME ZONE 'Asia/Kolkata')::date >= 21)::int AS amber,
       count(*) FILTER (WHERE state <> 'closed' AND (now() AT TIME ZONE 'Asia/Kolkata')::date - (opened_at AT TIME ZONE 'Asia/Kolkata')::date >= 28)::int AS red,
       count(*) FILTER (WHERE state = 'closed')::int AS closed
FROM commerce.order_tickets;

-- name: TicketGet :one
SELECT t.id::text AS id, t.number, t.topic, t.state, t.outcome, t.opened_at, t.answered_at, t.closed_at,
       COALESCE(o.id::text, '')::text AS order_id, COALESCE(o.number, '')::text AS order_number,
       COALESCE(o.email::text, to_jsonb(t)->>'email', '')::text AS email,
       COALESCE(o.ship_name, to_jsonb(t)->>'name', '')::text AS ship_name, COALESCE(o.is_test, false)::bool AS is_test
FROM commerce.order_tickets t LEFT JOIN commerce.orders o ON o.id = t.order_id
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
-- Open tickets whose shopper wrote in the last day after the team was last told: a new ticket, or the shopper
-- answering again. Oldest first; the first run emails nothing older than a day.
SELECT t.id::text AS id, t.number, t.topic, t.opened_at, COALESCE(o.number, '')::text AS order_number, COALESCE(o.is_test, false)::bool AS is_test,
       COALESCE(o.email::text, to_jsonb(t)->>'email', '')::text AS shopper_email,
       lm.body AS last_message, lm.created_at AS last_at, a.sent_at AS alerted_at
FROM commerce.order_tickets t
LEFT JOIN commerce.orders o ON o.id = t.order_id
JOIN LATERAL (SELECT m.body, m.created_at FROM commerce.ticket_messages m
              WHERE m.ticket_id = t.id AND m.author = 'shopper' ORDER BY m.id DESC LIMIT 1) lm ON true
LEFT JOIN ops.ticket_alerts a ON a.ticket_id = t.id
WHERE t.state <> 'closed' AND lm.created_at >= now() - interval '1 day'
  AND (a.ticket_id IS NULL OR a.sent_at < lm.created_at)
ORDER BY lm.created_at, t.id
LIMIT 50;

-- name: ClaimTicketAlert :execrows
-- Taken by one run only: a second run at the same moment finds it taken and sends nothing.
INSERT INTO ops.ticket_alerts (ticket_id) VALUES (sqlc.arg(ticket_id)::uuid)
ON CONFLICT (ticket_id) DO UPDATE SET sent_at = now(), sent_to = 0
WHERE ops.ticket_alerts.sent_at < sqlc.arg(last_at)::timestamptz;

-- name: SetTicketAlertSent :exec
UPDATE ops.ticket_alerts SET sent_to = sqlc.arg(sent_to)::int WHERE ticket_id = sqlc.arg(ticket_id)::uuid;

-- name: ReleaseTicketAlert :exec
-- No email went out: a first alert is let go, an alert for a later answer goes back to when it was last sent.
UPDATE ops.ticket_alerts SET sent_at = sqlc.arg(alerted_at)::timestamptz WHERE ticket_id = sqlc.arg(ticket_id)::uuid;

-- name: ForgetTicketAlert :exec
DELETE FROM ops.ticket_alerts WHERE ticket_id = sqlc.arg(ticket_id)::uuid;
