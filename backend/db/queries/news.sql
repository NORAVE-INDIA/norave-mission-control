-- Blinking Dot (S10a1-4): the news each team member has not seen yet, one query per kind, read from the facts the
-- store already keeps. Each takes the person (staff_id), the start of their window (since: the later of 30 days ago and
-- the day they joined) and whether test orders count (with_test: everywhere but production). Newest first, 100 at most.

-- name: NewsOrdersPaid :many
-- A paid order. reserved says it holds a pre-order piece (a batch line).
SELECT o.id::text AS item_key, o.id::text AS row_id, o.number::text AS number, o.paid_at::timestamptz AS at,
       EXISTS (SELECT 1 FROM commerce.order_lines l WHERE l.order_id = o.id AND l.batch_id IS NOT NULL)::bool AS reserved
FROM commerce.orders o
WHERE o.created_at >= sqlc.arg(since)::timestamptz AND o.paid_at IS NOT NULL
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'order_paid' AND s.item_key = o.id::text)
ORDER BY o.paid_at DESC
LIMIT 100;

-- name: NewsCancelRequests :many
-- A shopper's request to cancel, whatever became of it: a partner settling it does not clear it for the others.
SELECT r.id::text AS item_key, o.id::text AS row_id, o.number::text AS number, r.requested_at::timestamptz AS at
FROM commerce.cancel_requests r JOIN commerce.orders o ON o.id = r.order_id
WHERE r.requested_at >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'cancel_requested' AND s.item_key = r.id::text)
ORDER BY r.requested_at DESC
LIMIT 100;

-- name: NewsTicketsOpened :many
-- Help with this order: a new ticket.
SELECT t.id::text AS item_key, t.id::text AS row_id, t.number::text AS number, o.number::text AS order_number, t.opened_at::timestamptz AS at
FROM commerce.order_tickets t JOIN commerce.orders o ON o.id = t.order_id
WHERE t.opened_at >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'ticket_opened' AND s.item_key = t.id::text)
ORDER BY t.opened_at DESC
LIMIT 100;

-- name: NewsShopperWrote :many
-- A shopper writing again on a ticket: every shopper message but the one that opened it.
SELECT m.id::text AS item_key, t.id::text AS row_id, t.number::text AS number, m.created_at::timestamptz AS at
FROM commerce.ticket_messages m
JOIN commerce.order_tickets t ON t.id = m.ticket_id
JOIN commerce.orders o ON o.id = t.order_id
WHERE m.author = 'shopper' AND m.created_at >= sqlc.arg(since)::timestamptz
  AND m.id <> (SELECT min(f.id) FROM commerce.ticket_messages f WHERE f.ticket_id = m.ticket_id)
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'shopper_wrote' AND s.item_key = m.id::text)
ORDER BY m.created_at DESC
LIMIT 100;

-- name: NewsLooked :many
SELECT tab, looked_at FROM admin.news_looked WHERE staff_id = sqlc.arg(staff_id)::uuid;

-- name: StaffJoinedAt :one
SELECT created_at FROM admin.staff_users WHERE id = sqlc.arg(staff_id)::uuid;

-- name: MarkNewsSeen :exec
-- Seen by this person only; seeing it twice is fine.
INSERT INTO admin.news_seen (staff_id, kind, item_key)
SELECT sqlc.arg(staff_id)::uuid, sqlc.arg(kind)::text, k FROM unnest(sqlc.arg(item_keys)::text[]) AS k
ON CONFLICT DO NOTHING;

-- name: MarkNewsLooked :exec
INSERT INTO admin.news_looked (staff_id, tab) VALUES (sqlc.arg(staff_id)::uuid, sqlc.arg(tab)::text)
ON CONFLICT (staff_id, tab) DO UPDATE SET looked_at = now();

-- name: ForgetMySeenNews :exec
-- Development only ("Show my dots again"): the person's own seen marks go, so their dots come back to try again.
DELETE FROM admin.news_seen WHERE staff_id = sqlc.arg(staff_id)::uuid;

-- name: ForgetMyLookedNews :exec
DELETE FROM admin.news_looked WHERE staff_id = sqlc.arg(staff_id)::uuid;

-- name: PurgeNewsSeen :execrows
-- The daily clean up: news is only shown for 30 days, so what was seen more than 60 days ago is not needed.
DELETE FROM admin.news_seen WHERE seen_at < now() - interval '60 days';
