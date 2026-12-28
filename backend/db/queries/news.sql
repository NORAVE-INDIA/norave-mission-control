-- Blinking Dot (S10a1-4): the news each team member has not seen yet, one query per kind, read from the facts the
-- store already keeps. Each takes the person (staff_id), the start of their window (since: the later of 30 days ago and
-- the day they joined) and whether test orders count (with_test: everywhere but production). Newest first, 100 at most.

-- name: NewsOrdersPaid :many
-- A paid order. reserved says it holds a pre-order piece (a batch line); gift that it goes as a gift (U7).
SELECT o.id::text AS item_key, o.id::text AS row_id, o.number::text AS number, o.paid_at::timestamptz AS at,
       EXISTS (SELECT 1 FROM commerce.order_lines l WHERE l.order_id = o.id AND l.batch_id IS NOT NULL)::bool AS reserved,
       COALESCE(o.gift, false)::bool AS gift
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

-- name: NewsReturnsAsked :many
-- A shopper asked to return or exchange pieces (5b2), whatever became of it, like a request to cancel.
SELECT rr.id::text AS item_key, o.id::text AS row_id, o.number::text AS number, rr.asked_at::timestamptz AS at,
       (rr.exchange_order_id IS NOT NULL)::bool AS exchange
FROM commerce.return_requests rr JOIN commerce.orders o ON o.id = rr.order_id
WHERE rr.asked_at >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'return_asked' AND s.item_key = rr.id::text)
ORDER BY rr.asked_at DESC
LIMIT 100;

-- name: NewsReturnsArrived :many
-- A return reached us (5b4): the courier says so and nobody has checked a piece of it in yet. Quiet, keyed by the
-- request; checking one piece settles it.
SELECT rr.id::text AS item_key, o.id::text AS row_id, (o.number || ', return ' || rr.number)::text AS number, rr.updated_at::timestamptz AS at
FROM commerce.return_requests rr JOIN commerce.orders o ON o.id = rr.order_id
WHERE rr.state = 'arrived' AND rr.updated_at >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND NOT EXISTS (SELECT 1 FROM ops.return_checks c WHERE c.request_id = rr.id)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'return_arrived' AND s.item_key = rr.id::text)
ORDER BY rr.updated_at DESC
LIMIT 100;

-- name: NewsReviewsWaiting :many
-- A review written or changed that waits for the team (Phase 8b), a buyer's or one written from the piece's page
-- without an order (then only the piece's name). Quiet, keyed by the review and when the buyer last
-- wrote it, so a change is news again; approving or hiding it settles it.
SELECT (r.id::text || '-' || floor(extract(epoch FROM r.updated_at))::bigint::text)::text AS item_key, r.id::text AS row_id,
       (coalesce(l.product_name, pr.name, '') || coalesce(', ' || o.number, ''))::text AS number, r.updated_at::timestamptz AS at
FROM commerce.reviews r
LEFT JOIN commerce.orders o ON o.id = r.order_id
LEFT JOIN commerce.order_lines l ON l.id = r.order_line_id
LEFT JOIN catalog.products pr ON pr.id = r.product_id
WHERE r.state = 'waiting' AND r.updated_at >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT coalesce(o.is_test, false))
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'review_new'
                    AND s.item_key = r.id::text || '-' || floor(extract(epoch FROM r.updated_at))::bigint::text)
ORDER BY r.updated_at DESC
LIMIT 100;

-- name: NewsTicketsOpened :many
-- Help with this order, or a question from the contact page (no order): a new ticket.
SELECT t.id::text AS item_key, t.id::text AS row_id, t.number::text AS number, COALESCE(o.number, '')::text AS order_number, t.opened_at::timestamptz AS at
FROM commerce.order_tickets t LEFT JOIN commerce.orders o ON o.id = t.order_id
WHERE t.opened_at >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR o.is_test IS NOT TRUE)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'ticket_opened' AND s.item_key = t.id::text)
ORDER BY t.opened_at DESC
LIMIT 100;

-- name: NewsShopperWrote :many
-- A shopper writing again on a ticket: every shopper message but the one that opened it.
SELECT m.id::text AS item_key, t.id::text AS row_id, t.number::text AS number, m.created_at::timestamptz AS at
FROM commerce.ticket_messages m
JOIN commerce.order_tickets t ON t.id = m.ticket_id
LEFT JOIN commerce.orders o ON o.id = t.order_id
WHERE m.author = 'shopper' AND m.created_at >= sqlc.arg(since)::timestamptz
  AND m.id <> (SELECT min(f.id) FROM commerce.ticket_messages f WHERE f.ticket_id = m.ticket_id)
  AND (sqlc.arg(with_test)::bool OR o.is_test IS NOT TRUE)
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

-- BD-3: the other kinds. Same shape: the person, the start of their window, newest first, 100 at most.

-- name: NewsTicketClock :many
-- An open ticket passing three weeks, then four (the month the law gives to settle it), in IST days like its clock.
SELECT (t.id::text || '-' || w.weeks || 'w')::text AS item_key, t.id::text AS row_id, t.number::text AS number, w.weeks::int AS weeks,
       (((t.opened_at AT TIME ZONE 'Asia/Kolkata')::date + w.weeks * 7)::timestamp AT TIME ZONE 'Asia/Kolkata')::timestamptz AS at
FROM commerce.order_tickets t
LEFT JOIN commerce.orders o ON o.id = t.order_id
CROSS JOIN (VALUES (3), (4)) AS w (weeks)
WHERE t.state <> 'closed'
  AND (now() AT TIME ZONE 'Asia/Kolkata')::date - (t.opened_at AT TIME ZONE 'Asia/Kolkata')::date >= w.weeks * 7
  AND (((t.opened_at AT TIME ZONE 'Asia/Kolkata')::date + w.weeks * 7)::timestamp AT TIME ZONE 'Asia/Kolkata') >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR o.is_test IS NOT TRUE)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'ticket_clock' AND s.item_key = t.id::text || '-' || w.weeks || 'w')
ORDER BY at DESC
LIMIT 100;

-- name: NewsParcelProblems :many
-- The courier says a parcel needs a look: a missed delivery, a hold, a return to us.
SELECT e.id::text AS item_key, o.id::text AS row_id, o.number::text AS number, e.at::timestamptz AS at
FROM commerce.parcel_events e JOIN commerce.orders o ON o.id = e.order_id
WHERE e.step = 'attention' AND e.at >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'parcel_problem' AND s.item_key = e.id::text)
ORDER BY e.at DESC
LIMIT 100;

-- name: NewsParcelsLong :many
-- A parcel on its way that reached the line in Sales, Delivery in whole IST days without a delivery (13b-3a), once
-- per time on the road (ops.road_start: the dispatch or the last Send again; none while it is back with us).
SELECT (o.id::text || '-' || to_char(ops.road_start(o.id, o.shipped_at), 'YYYYMMDD'))::text AS item_key, o.id::text AS row_id,
       o.number::text AS number,
       ((ops.road_start(o.id, o.shipped_at) + r.days)::timestamp AT TIME ZONE 'Asia/Kolkata')::timestamptz AS at
FROM commerce.orders o
CROSS JOIN (SELECT COALESCE((SELECT road_days FROM ops.delivery_settings ORDER BY version DESC LIMIT 1), 7) AS days) r
WHERE o.status = 'shipped' AND ((now() AT TIME ZONE 'Asia/Kolkata')::date - ops.road_start(o.id, o.shipped_at)) >= r.days
  AND ((ops.road_start(o.id, o.shipped_at) + r.days)::timestamp AT TIME ZONE 'Asia/Kolkata') >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'parcel_long'
                    AND s.item_key = o.id::text || '-' || to_char(ops.road_start(o.id, o.shipped_at), 'YYYYMMDD'))
ORDER BY at DESC
LIMIT 100;

-- name: NewsPickupsFailed :many
-- A pickup Shiprocket did not book (Phase 5a2), until a later ask works: a parcel's, or a return's (5b3, on the order's
-- return part, while the request waits for its pickup). Keyed by the ask, so a failure again after one was seen is
-- news again.
SELECT x.item_key::text AS item_key, x.row_id::text AS row_id, x.number::text AS number, x.part::text AS part, x.at::timestamptz AS at
FROM (
  SELECT b.order_id::text || '-' || extract(epoch FROM b.pickup_asked_at)::bigint::text AS item_key, o.id::text AS row_id,
         o.number AS number, 'parcel' AS part, b.pickup_asked_at AS at
  FROM ops.order_bookings b JOIN commerce.orders o ON o.id = b.order_id
  WHERE b.pickup_error IS NOT NULL AND o.status = 'shipped' AND b.pickup_asked_at >= sqlc.arg(since)::timestamptz
    AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  UNION ALL
  SELECT rb.request_id::text || '-' || extract(epoch FROM rb.pickup_asked_at)::bigint::text, o.id::text,
         o.number || ', return ' || rr.number, 'return-request', rb.pickup_asked_at
  FROM ops.return_bookings rb
  JOIN commerce.return_requests rr ON rr.id = rb.request_id
  JOIN commerce.orders o ON o.id = rb.order_id
  WHERE rb.pickup_error IS NOT NULL AND rr.state = 'pickup_booked' AND rb.pickup_asked_at >= sqlc.arg(since)::timestamptz
    AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
) x
WHERE NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'pickup_failed' AND s.item_key = x.item_key)
ORDER BY x.at DESC
LIMIT 100;

-- name: NewsParcelsBack :many
-- A parcel marked as come back to us (13b-3c) by someone else: it waits for Send again or a refund.
SELECT pr.id::text AS item_key, o.id::text AS row_id, o.number::text AS number, pr.created_by_name::text AS by_name,
       pr.created_at::timestamptz AS at
FROM ops.parcel_returns pr JOIN commerce.orders o ON o.id = pr.order_id
WHERE pr.settled_at IS NULL AND o.status = 'shipped' AND pr.created_at >= sqlc.arg(since)::timestamptz
  AND pr.created_by IS DISTINCT FROM sqlc.arg(staff_id)::uuid
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'parcel_back' AND s.item_key = pr.id::text)
ORDER BY pr.created_at DESC
LIMIT 100;

-- name: NewsStockLow :many
-- A size falling to its low stock line, or selling out. What was left after each movement is worked back from the
-- stock on hand now, so it is right however the size was first stocked.
WITH m AS (
  SELECT sm.id, sm.variant_id, sm.delta, sm.created_at,
         v.stock_on_hand - COALESCE(sum(sm.delta) OVER (PARTITION BY sm.variant_id ORDER BY sm.id
                                                        ROWS BETWEEN 1 FOLLOWING AND UNBOUNDED FOLLOWING), 0) AS after
  FROM catalog.stock_movements sm JOIN catalog.variants v ON v.id = sm.variant_id
  WHERE sm.created_at >= sqlc.arg(since)::timestamptz
)
SELECT m.id::text AS item_key, p.id::text AS row_id, p.name::text AS product, v.size::text AS size,
       GREATEST(m.after, 0)::int AS left_over, m.created_at::timestamptz AS at
FROM m
JOIN catalog.variants v ON v.id = m.variant_id
JOIN catalog.products p ON p.id = v.product_id AND p.deleted_at IS NULL
WHERE m.delta < 0
  AND ((m.after <= v.low_stock_threshold AND m.after - m.delta > v.low_stock_threshold) OR (m.after <= 0 AND m.after - m.delta > 0))
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'stock_low' AND s.item_key = m.id::text)
ORDER BY m.created_at DESC
LIMIT 100;

-- name: NewsBatchMilestones :many
-- A batch reaching its go ahead number, or every piece reserved.
SELECT (b.id::text || '-' || m.what)::text AS item_key, b.id::text AS row_id, p.name::text AS product, b.number::int AS number,
       m.what::text AS what, m.at::timestamptz AS at
FROM catalog.batches b
JOIN catalog.products p ON p.id = b.product_id
CROSS JOIN LATERAL (VALUES
  ('ahead', b.went_ahead_at),
  ('full', (SELECT max(bp.held_at) FROM catalog.batch_pieces bp
            WHERE bp.batch_id = b.id AND bp.state = 'held' HAVING count(*) >= b.pieces))
) AS m (what, at)
WHERE m.at IS NOT NULL AND m.at >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'batch_milestone' AND s.item_key = b.id::text || '-' || m.what)
ORDER BY at DESC
LIMIT 100;

-- name: NewsBatchClock :many
-- A batch still to be dispatched whose clock turned red: three days or less to its dispatch date (catalog's
-- batchClockRedAt), in IST days. Planned batches are left out, as on the Batches tile (catalog.BatchTotals). The key
-- holds the date, so a batch moved to a new date warns again.
SELECT (b.id::text || '-clock-' || to_char(b.dispatch_by, 'YYYYMMDD'))::text AS item_key, b.id::text AS row_id, p.name::text AS product, b.number::int AS number,
       ((b.dispatch_by - 3)::timestamp AT TIME ZONE 'Asia/Kolkata')::timestamptz AS at
FROM catalog.batches b JOIN catalog.products p ON p.id = b.product_id
WHERE b.state NOT IN ('planned', 'dispatched', 'called_off')
  AND (now() AT TIME ZONE 'Asia/Kolkata')::date >= b.dispatch_by - 3
  AND ((b.dispatch_by - 3)::timestamp AT TIME ZONE 'Asia/Kolkata') >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'batch_clock'
                    AND s.item_key = b.id::text || '-clock-' || to_char(b.dispatch_by, 'YYYYMMDD'))
ORDER BY at DESC
LIMIT 100;

-- name: NewsRefundsMade :many
-- A refund that went through, whoever started it, except the person asking (their own action is not news to them).
SELECT r.id::text AS item_key, o.id::text AS row_id, o.number::text AS number, r.amount_paise::bigint AS amount_paise,
       COALESCE(r.updated_at, r.created_at)::timestamptz AS at
FROM commerce.refunds r JOIN commerce.orders o ON o.id = r.order_id
WHERE r.status = 'processed' AND COALESCE(r.updated_at, r.created_at) >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND r.actor IS DISTINCT FROM 'mc:' || lower(sqlc.arg(staff_id)::uuid::text)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'refund_made' AND s.item_key = r.id::text)
ORDER BY at DESC
LIMIT 100;

-- name: NewsRefundsFailed :many
-- A refund the payment engine refused (13b-3d), until a later refund of the same order went through. It is news to
-- everyone who sees money, the person who started it too: the money has not gone back, so someone sends it again.
SELECT r.id::text AS item_key, o.id::text AS row_id, o.number::text AS number, r.amount_paise::bigint AS amount_paise,
       COALESCE(r.updated_at, r.created_at)::timestamptz AS at
FROM commerce.refunds r JOIN commerce.orders o ON o.id = r.order_id
WHERE r.status = 'failed' AND COALESCE(r.updated_at, r.created_at) >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  -- A settled return's refund (5b5) is cleared only by a later one for the same return, not another return's.
  AND NOT EXISTS (SELECT 1 FROM commerce.refunds d WHERE d.order_id = r.order_id AND d.status = 'processed'
                  AND d.return_id IS NOT DISTINCT FROM r.return_id)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'refund_failed' AND s.item_key = r.id::text)
ORDER BY at DESC
LIMIT 100;

-- name: NewsStoreCallsFailed :many
-- A change to the store that gave up after its tries.
SELECT x.id::text AS item_key, x.id::text AS row_id, x.dead_at::timestamptz AS at
FROM ops.outbox x
WHERE x.status = 'dead' AND x.dead_at >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'store_call_failed' AND s.item_key = x.id::text)
ORDER BY x.dead_at DESC
LIMIT 100;

-- name: NewsAmazonDifferences :many
-- A product whose sizes differ from Amazon in a check, when none of them differed in the check before. Checks the
-- person ran themselves are not news to them.
WITH d AS (
  SELECT DISTINCT md5(c.id::text || i.product_id::text) AS item_key, i.product_id, c.created_at
  FROM catalog.amazon_checks c
  JOIN catalog.amazon_check_items i ON i.check_id = c.id AND i.state = 'differs'
  WHERE c.status = 'done' AND c.created_at >= sqlc.arg(since)::timestamptz
    AND c.created_by IS DISTINCT FROM sqlc.arg(staff_id)::uuid
    -- The first check ever has nothing to be new against, so it is not news.
    AND EXISTS (SELECT 1 FROM catalog.amazon_checks pc WHERE pc.status = 'done' AND pc.created_at < c.created_at)
    AND NOT EXISTS (SELECT 1 FROM catalog.amazon_check_items pi
                    WHERE pi.product_id = i.product_id AND pi.state = 'differs'
                      AND pi.check_id = (SELECT pc.id FROM catalog.amazon_checks pc
                                         WHERE pc.status = 'done' AND pc.created_at < c.created_at
                                         ORDER BY pc.created_at DESC LIMIT 1))
)
SELECT d.item_key::text AS item_key, p.id::text AS row_id, p.name::text AS product, d.created_at::timestamptz AS at
FROM d JOIN catalog.products p ON p.id = d.product_id
WHERE NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'amazon_difference' AND s.item_key = d.item_key)
ORDER BY d.created_at DESC
LIMIT 100;

-- name: NewsListJoins :many
-- People joining a Notify me list: one piece of news per list per IST day; the key holds the count, so more joins
-- later that day light it again.
WITH j AS (
  SELECT j.list_kind, j.list_id, (j.joined_at AT TIME ZONE 'Asia/Kolkata')::date AS day, count(*)::int AS people, max(j.joined_at) AS at
  FROM commerce.list_joins j
  JOIN commerce.customers c ON c.id = j.customer_id AND c.anonymised_at IS NULL
  WHERE j.joined_at >= sqlc.arg(since)::timestamptz
  GROUP BY j.list_kind, j.list_id, 3
)
SELECT (j.list_id::text || '-' || to_char(j.day, 'YYYYMMDD') || '-' || j.people)::text AS item_key, (j.list_kind || ':' || j.list_id::text)::text AS row_id,
       concat_ws(', ', COALESCE(p.name, cl.name), NULLIF(v.size, ''), NULLIF(v.colour, ''))::text AS name, j.people, j.at::timestamptz AS at
FROM j
LEFT JOIN catalog.variants v ON j.list_kind = 'variant' AND v.id = j.list_id
LEFT JOIN catalog.products p ON p.id = CASE j.list_kind WHEN 'product' THEN j.list_id WHEN 'variant' THEN v.product_id END
LEFT JOIN catalog.collections cl ON j.list_kind = 'collection' AND cl.id = j.list_id
WHERE NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'list_joins'
                    AND s.item_key = j.list_id::text || '-' || to_char(j.day, 'YYYYMMDD') || '-' || j.people)
ORDER BY j.at DESC
LIMIT 100;

-- name: NewsShareOpened :many
-- A share link opened (Phase 17, step 17c): one piece of news per link per IST day; the key holds the count, so more
-- openings later that day light it again.
WITH o AS (
  SELECT v.link_id, (v.opened_at AT TIME ZONE 'Asia/Kolkata')::date AS day, count(*)::int AS openings, max(v.opened_at) AS at
  FROM commerce.share_views v
  WHERE v.opened_at >= sqlc.arg(since)::timestamptz
  GROUP BY v.link_id, 2
)
SELECT (o.link_id::text || '-' || to_char(o.day, 'YYYYMMDD') || '-' || o.openings)::text AS item_key, o.link_id::text AS row_id,
       l.name, o.openings, o.at::timestamptz AS at
FROM o
JOIN catalog.share_links l ON l.id = o.link_id
WHERE NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'share_opened'
                    AND s.item_key = o.link_id::text || '-' || to_char(o.day, 'YYYYMMDD') || '-' || o.openings)
ORDER BY o.at DESC
LIMIT 100;

-- name: NewsSeenOf :many
-- Which of these items of one kind the person has seen (for news worked out in Go, like a GST return falling due).
SELECT item_key FROM admin.news_seen
WHERE staff_id = sqlc.arg(staff_id)::uuid AND kind = sqlc.arg(kind)::text AND item_key = ANY (sqlc.arg(item_keys)::text[]);

-- name: NewsSignInLocked :many
-- An account locked everywhere after many wrong sign in tries from many addresses (opening check 2, S14b): news to
-- the people who manage the team, so a partner who cannot get in is helped and a guessing attack is noticed.
SELECT l.id::text AS item_key, s.id::text AS row_id, s.full_name::text AS full_name, l.created_at::timestamptz AS at
FROM admin.audit_log l JOIN admin.staff_users s ON s.id::text = l.entity_id
WHERE l.action = 'auth.locked' AND l.entity = 'staff_user' AND l.created_at >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen n
                  WHERE n.staff_id = sqlc.arg(staff_id)::uuid AND n.kind = 'sign_in_locked' AND n.item_key = l.id::text)
ORDER BY at DESC
LIMIT 100;

-- name: NewsPeopleForgotten :many
-- Phase 6c: a customer deleted their account on the store (removed, or anonymised as orders stay for GST). The record
-- names nobody, so the news says only that it happened and how.
SELECT f.id::text AS item_key, f.id::text AS row_id, f.outcome::text AS outcome, f.at::timestamptz AS at
FROM commerce.forget_requests f
WHERE f.at >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen n
                  WHERE n.staff_id = sqlc.arg(staff_id)::uuid AND n.kind = 'people_forgotten' AND n.item_key = f.id::text)
ORDER BY at DESC
LIMIT 100;

-- name: NewsCodesNearlyUsed :many
-- A code that is on, with a limit of 3 uses or more, reaching 80 percent of it (never the last use: that is "used up",
-- not "nearly"), at the paid order that took it there (Phase 7e). Keyed by the code and its limit, so raising the limit
-- later tells again at the new mark. Only limited codes that are on are read.
WITH c AS (
  SELECT id, code, max_uses, LEAST(ceil(max_uses * 0.8)::int, max_uses - 1) AS mark
  FROM catalog.discount_codes
  WHERE active AND max_uses >= 3 AND batch_size IS NULL -- a batch's limit is per code, so it is never "nearly used up"
), u AS (
  SELECT o.code_id, o.paid_at, row_number() OVER (PARTITION BY o.code_id ORDER BY o.paid_at, o.id) AS n,
         count(*) OVER (PARTITION BY o.code_id) AS used
  FROM commerce.orders o JOIN c ON c.id = o.code_id
  WHERE o.status IN ('paid', 'packed', 'shipped', 'delivered') AND o.paid_at IS NOT NULL
    AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
)
SELECT (c.id::text || '-' || c.max_uses::text)::text AS item_key, c.id::text AS row_id, c.code::text AS code,
       c.max_uses::int AS max_uses, u.used::int AS used, u.paid_at::timestamptz AS at
FROM c JOIN u ON u.code_id = c.id AND u.n = c.mark
WHERE u.paid_at >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'code_nearly_used'
                    AND s.item_key = c.id::text || '-' || c.max_uses::text)
ORDER BY u.paid_at DESC
LIMIT 100;

-- name: NewsCreatorCodesUsed :many
-- An order paid with a creator's code (Phase 7e): one item per order, on the code's row in Discounts.
SELECT o.number::text AS item_key, c.id::text AS row_id, COALESCE(o.code, c.code)::text AS code, c.creator::text AS creator,
       o.paid_at::timestamptz AS at
FROM commerce.orders o
LEFT JOIN catalog.discount_batch_codes b ON b.id = o.code_id
JOIN catalog.discount_codes c ON c.id = COALESCE(b.offer_id, o.code_id) AND c.creator IS NOT NULL
WHERE o.status IN ('paid', 'packed', 'shipped', 'delivered') AND o.paid_at >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'creator_code_used' AND s.item_key = o.number::text)
ORDER BY o.paid_at DESC
LIMIT 100;

-- name: NewsExpenseShares :many
-- Phase 9d: an expense another partner paid, in which the person asking (a partner) has a share. Not the payer's own,
-- not one the person added, and only while it is recorded.
SELECT e.id::text AS item_key, e.id::text AS row_id, e.vendor_name, s.amount_paise::bigint AS amount_paise,
       payer.name AS payer_name, e.created_at::timestamptz AS at
FROM finance.expense_shares s
JOIN finance.partners me ON me.id = s.partner_id
JOIN finance.expenses e ON e.id = s.expense_id
JOIN finance.partners payer ON payer.id = e.paid_by_partner
WHERE me.staff_user_id = sqlc.arg(staff_id)::uuid
  AND e.status = 'recorded' AND e.paid_by = 'partner' AND e.paid_by_partner <> s.partner_id AND s.amount_paise > 0
  AND e.recurring_id IS NULL -- a recurring one is news as recurring_added
  AND e.created_at >= sqlc.arg(since)::timestamptz
  AND e.created_by IS DISTINCT FROM sqlc.arg(staff_id)::uuid
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen n
                  WHERE n.staff_id = sqlc.arg(staff_id)::uuid AND n.kind = 'expense_share' AND n.item_key = e.id::text)
ORDER BY at DESC
LIMIT 100;

-- name: NewsRecurringAdded :many
-- Phase 11c: an expense a recurring cost added by itself. Money roles (all) see every one; a partner sees the ones they
-- have a share in.
SELECT e.id::text AS item_key, e.id::text AS row_id, e.vendor_name, e.total_paise, e.created_at::timestamptz AS at
FROM finance.expenses e
WHERE e.recurring_id IS NOT NULL AND e.status = 'recorded' AND e.created_at >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(all_expenses)::boolean OR EXISTS (
        SELECT 1 FROM finance.expense_shares s JOIN finance.partners me ON me.id = s.partner_id
        WHERE s.expense_id = e.id AND me.staff_user_id = sqlc.arg(staff_id)::uuid AND s.amount_paise > 0))
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen n
                  WHERE n.staff_id = sqlc.arg(staff_id)::uuid AND n.kind = 'recurring_added' AND n.item_key = e.id::text)
ORDER BY at DESC
LIMIT 100;

-- name: NewsRecurringPaused :many
-- Phase 11c: a recurring cost that paused itself (its partner left, no partners, its category archived). Money roles see
-- every one; a partner sees the ones they pay. A later pause of the same cost is new news (the key has the time).
SELECT (r.id::text || '-' || floor(extract(epoch FROM r.paused_at))::bigint::text)::text AS item_key, ('recurring-' || r.id::text)::text AS row_id,
       r.vendor_name, r.pause_reason, r.paused_at::timestamptz AS at
FROM finance.recurring_costs r
LEFT JOIN finance.partners p ON p.id = r.paid_by_partner
WHERE r.paused_at IS NOT NULL AND r.pause_reason <> '' AND r.paused_at >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(all_expenses)::boolean OR p.staff_user_id = sqlc.arg(staff_id)::uuid)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen n
                  WHERE n.staff_id = sqlc.arg(staff_id)::uuid AND n.kind = 'recurring_paused'
                    AND n.item_key = r.id::text || '-' || floor(extract(epoch FROM r.paused_at))::bigint::text)
ORDER BY at DESC
LIMIT 100;

-- name: NewsPurchaseOrdersLate :many
-- Phase 12a: an ordered purchase order whose expected day has gone by (IST), from the day after it. The key holds the
-- day, so a PO moved to a new day warns again; it stops once received, closed short or cancelled.
SELECT (p.id::text || '-late-' || to_char(p.expected_on, 'YYYYMMDD'))::text AS item_key, p.id::text AS row_id, p.number::int AS number,
       v.name::text AS vendor_name, ((p.expected_on + 1)::timestamp AT TIME ZONE 'Asia/Kolkata')::timestamptz AS at
FROM finance.purchase_orders p JOIN finance.vendors v ON v.id = p.vendor_id
WHERE p.state = 'ordered' AND p.expected_on < (now() AT TIME ZONE 'Asia/Kolkata')::date
  AND ((p.expected_on + 1)::timestamp AT TIME ZONE 'Asia/Kolkata') >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'po_late'
                    AND s.item_key = p.id::text || '-late-' || to_char(p.expected_on, 'YYYYMMDD'))
ORDER BY at DESC
LIMIT 100;

-- name: NewsBISExpiry :many
-- Phase 12d: a BIS licence entering its last 30 days (from the day 30 days before its end), and again once it has ended
-- (the day after). The key holds the stage and the end day, so a new end day warns again; a removed one stops.
SELECT x.item_key::text AS item_key, x.vendor_id::text AS row_id, x.number::text AS number, x.vendor_name::text AS vendor_name,
       x.ended::boolean AS ended, x.at::timestamptz AS at
FROM (
  SELECT l.id::text || '-' || CASE WHEN l.valid_until < today.d THEN 'ended' ELSE 'ending' END || '-' || to_char(l.valid_until, 'YYYYMMDD') AS item_key,
         l.vendor_id, l.number, v.name AS vendor_name, l.valid_until < today.d AS ended,
         -- An ending licence stays news through its last 30 days, also for someone who joined during them.
         CASE WHEN l.valid_until < today.d THEN ((l.valid_until + 1)::timestamp AT TIME ZONE 'Asia/Kolkata')
              ELSE greatest(((l.valid_until - 30)::timestamp AT TIME ZONE 'Asia/Kolkata'), sqlc.arg(since)::timestamptz) END AS at
  FROM finance.vendor_licences l
  JOIN finance.vendors v ON v.id = l.vendor_id
  CROSS JOIN (SELECT (now() AT TIME ZONE 'Asia/Kolkata')::date AS d) today
  WHERE l.removed_at IS NULL AND l.valid_until - 30 <= today.d
) x
WHERE x.at >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'bis_expiry' AND s.item_key = x.item_key)
ORDER BY x.at DESC
LIMIT 100;

-- name: NewsTaskAssigned :many
-- Phase 12e: a board card someone else gave this person (made for them, or changed to them). The key holds the time it
-- was given, so giving it again warns again.
SELECT (c.id::text || '-' || floor(extract(epoch FROM c.assigned_at))::bigint::text)::text AS item_key, c.id::text AS row_id,
       c.title::text AS title, COALESCE(g.full_name, c.updated_by_name)::text AS by_name, c.assigned_at::timestamptz AS at
FROM admin.board_cards c
LEFT JOIN admin.staff_users g ON g.id = c.assigned_by
WHERE c.for_staff_id = sqlc.arg(staff_id)::uuid AND c.assigned_at >= sqlc.arg(since)::timestamptz
  AND c.assigned_by IS DISTINCT FROM sqlc.arg(staff_id)::uuid AND c.lane <> 'done'
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'task_assigned'
                    AND s.item_key = c.id::text || '-' || floor(extract(epoch FROM c.assigned_at))::bigint::text)
ORDER BY c.assigned_at DESC
LIMIT 100;

-- name: NewsAppConnected :many
-- An app connected to a member's account by MCP (Phase 18): news to the people who see the team, on the member's row.
SELECT c.id::text AS item_key, c.staff_id::text AS row_id, u.full_name::text AS full_name, c.app_name, c.can_change,
       c.created_at::timestamptz AS at
FROM admin.mcp_connections c JOIN admin.staff_users u ON u.id = c.staff_id
WHERE c.created_at >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'app_connected' AND s.item_key = c.id::text)
ORDER BY c.created_at DESC
LIMIT 100;

-- name: NewsAppBlocked :many
-- An app disconnected because its sign in came back after it was used (a copied refresh token, Phase 18). Loud.
SELECT c.id::text AS item_key, c.staff_id::text AS row_id, u.full_name::text AS full_name, c.app_name,
       c.ended_at::timestamptz AS at
FROM admin.mcp_connections c JOIN admin.staff_users u ON u.id = c.staff_id
WHERE c.end_reason = 'refresh_reused' AND c.ended_at >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'app_blocked' AND s.item_key = c.id::text)
ORDER BY c.ended_at DESC
LIMIT 100;

-- name: NewsCampaignLive :many
-- A campaign that went live (15b): from its first day (IST) while it runs. The key holds the first day, so a campaign
-- moved to a new first day is news again.
SELECT (c.id::text || '-' || to_char(c.starts_on, 'YYYYMMDD'))::text AS item_key, c.id::text AS row_id, c.title,
       (c.starts_on::timestamp AT TIME ZONE 'Asia/Kolkata')::timestamptz AS at
FROM content.campaigns c
WHERE c.deleted_at IS NULL
  AND c.starts_on <= (sqlc.arg(now)::timestamptz AT TIME ZONE 'Asia/Kolkata')::date
  AND (c.ends_on IS NULL OR c.ends_on >= (sqlc.arg(now)::timestamptz AT TIME ZONE 'Asia/Kolkata')::date)
  AND (c.starts_on::timestamp AT TIME ZONE 'Asia/Kolkata') >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'campaign_live'
                    AND s.item_key = c.id::text || '-' || to_char(c.starts_on, 'YYYYMMDD'))
ORDER BY c.starts_on DESC, c.id
LIMIT 100;

-- name: NewsCampaignEmailSent :many
-- A campaign email the store took (15d): news from that moment, on the campaign's card.
SELECT e.id::text AS item_key, e.campaign_id::text AS row_id, e.subject, c.title, e.handed_at::timestamptz AS at
FROM content.campaign_emails e
JOIN content.campaigns c ON c.id = e.campaign_id AND c.deleted_at IS NULL
WHERE e.handed_at >= sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'campaign_email_sent' AND s.item_key = e.id::text)
ORDER BY e.handed_at DESC, e.id
LIMIT 100;

-- name: NewsCampaignsHeld :many
-- The store's send run held for one of reasons (15f), recorded on the store_messages run as "held: <why>"; one item
-- per IST day. waiting_only keeps a day only while an email still waits to go, so a share used with nothing left to
-- send is not news.
SELECT g.item_key::text AS item_key, g.at::timestamptz AS at
FROM (
  SELECT replace(sqlc.arg(kind)::text, '_', '-') || '-' || to_char(r.started_at AT TIME ZONE 'Asia/Kolkata', 'YYYYMMDD') AS item_key,
    min(r.started_at) AS at
  FROM admin.job_runs r
  WHERE r.job = 'store_messages' AND r.outcome = 'done' AND r.started_at >= sqlc.arg(since)::timestamptz
    AND r.reason = ANY(sqlc.arg(reasons)::text[])
  GROUP BY 1
) g
WHERE (NOT sqlc.arg(waiting_only)::bool OR EXISTS (SELECT 1 FROM commerce.message_sends s WHERE s.status = 'queued'))
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = sqlc.arg(kind)::text AND s.item_key = g.item_key)
ORDER BY g.at DESC
LIMIT 100;

-- name: NewsStoreDesign :many
-- The store design switch moved in a published version (Phase 19a): news to every role, as the whole team should know
-- the store looks different. Not for the person who published it. Anything but team or everyone is today's store, as
-- the store reads it; the first version ever published is not a move.
WITH v AS (
  SELECT version, published_at, published_by,
         CASE WHEN payload->>'design' IN ('team', 'everyone') THEN payload->>'design' ELSE 'current' END AS design
  FROM content.site_versions
  WHERE status <> 'draft' AND published_at IS NOT NULL
), moved AS (
  SELECT version, published_at, published_by, design, lag(design) OVER (ORDER BY version) AS before FROM v
)
SELECT m.version::text AS item_key, m.design::text AS design, coalesce(u.full_name, '')::text AS full_name,
       m.published_at::timestamptz AS at
FROM moved m LEFT JOIN admin.staff_users u ON u.id = m.published_by
WHERE m.before IS NOT NULL AND m.design <> m.before
  AND m.published_at >= sqlc.arg(since)::timestamptz
  AND m.published_by IS DISTINCT FROM sqlc.arg(staff_id)::uuid
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'store_design' AND s.item_key = m.version::text)
ORDER BY m.published_at DESC
LIMIT 100;

-- name: NewsWomensSide :many
-- The women's side was opened, closed or put on for the team in a published version (H2): news to every role, but not to
-- the person who published it. Anything but team or everyone is off, as the store reads it.
WITH v AS (
  SELECT version, published_at, published_by,
         CASE WHEN payload->'women'->>'state' IN ('team', 'everyone') THEN payload->'women'->>'state' ELSE 'off' END AS state
  FROM content.site_versions
  WHERE status <> 'draft' AND published_at IS NOT NULL
), moved AS (
  SELECT version, published_at, published_by, state, lag(state) OVER (ORDER BY version) AS before FROM v
)
SELECT m.version::text AS item_key, m.state::text AS state, coalesce(u.full_name, '')::text AS full_name,
       m.published_at::timestamptz AS at
FROM moved m LEFT JOIN admin.staff_users u ON u.id = m.published_by
WHERE m.before IS NOT NULL AND m.state <> m.before
  AND m.published_at >= sqlc.arg(since)::timestamptz
  AND m.published_by IS DISTINCT FROM sqlc.arg(staff_id)::uuid
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'womens_side' AND s.item_key = m.version::text)
ORDER BY m.published_at DESC
LIMIT 100;

-- name: NewsSeasonLook :many
-- The season's look turned on or off, or its dates moved while it runs by dates, in a published version (W2): news to
-- every role, as the store looks different or soon will. Not for the person who published it. The first version ever
-- published is not a move. Dates saved while the look does not use them are not news.
WITH v AS (
  SELECT version, published_at, published_by,
         CASE WHEN payload->'season'->>'look' IN ('christmas', 'new_year', 'dates') THEN payload->'season'->>'look' ELSE 'off' END AS look,
         CASE WHEN payload->'season'->>'look' = 'dates' THEN concat_ws('|', payload->'season'->'christmas'->>'from', payload->'season'->'christmas'->>'to',
           payload->'season'->'new_year'->>'from', payload->'season'->'new_year'->>'to') ELSE '' END AS dates
  FROM content.site_versions
  WHERE status <> 'draft' AND published_at IS NOT NULL
), moved AS (
  SELECT version, published_at, published_by, look, dates,
         lag(look) OVER (ORDER BY version) AS look_before, lag(dates) OVER (ORDER BY version) AS dates_before FROM v
)
SELECT m.version::text AS item_key, m.look::text AS look, (m.look = m.look_before)::boolean AS only_dates,
       coalesce(u.full_name, '')::text AS full_name, m.published_at::timestamptz AS at
FROM moved m LEFT JOIN admin.staff_users u ON u.id = m.published_by
WHERE m.look_before IS NOT NULL AND (m.look <> m.look_before OR m.dates <> m.dates_before)
  AND m.published_at >= sqlc.arg(since)::timestamptz
  AND m.published_by IS DISTINCT FROM sqlc.arg(staff_id)::uuid
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'season_look' AND s.item_key = m.version::text)
ORDER BY m.published_at DESC
LIMIT 100;

-- name: NewsAddressChecks :many
-- Address needs a look before dispatch (Phase 5a1): a paid or packed order whose check of its current address found
-- something nobody marked right. Keyed by the order and the address checked, so a changed address flagged again is news.
SELECT (o.id::text || '-' || left(c.address_key, 8))::text AS item_key, o.id::text AS row_id, o.number::text AS number,
       c.checked_at::timestamptz AS at
FROM ops.order_address_checks c
JOIN commerce.orders o ON o.id = c.order_id
WHERE cardinality(c.problems) > 0 AND c.fine_at IS NULL AND o.status IN ('paid', 'packed')
  AND c.address_key = ops.address_key(o.ship_phone, o.ship_line1, o.ship_line2, o.ship_landmark, o.ship_city, o.ship_state_code, o.ship_pincode)
  AND c.checked_at >= sqlc.arg(since)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
  AND NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = 'address_check'
                    AND s.item_key = o.id::text || '-' || left(c.address_key, 8))
ORDER BY c.checked_at DESC
LIMIT 100;

-- name: NewsLiveNoCategory :many
-- E3c: a live product in no category on the store (no published category holds it), so a shopper browsing never
-- meets it. Worked out on read; keyed by the product and when it was last published, so publishing it again while it
-- is still in no category is news again.
SELECT p.id::text AS row_id, p.name::text AS product,
       (p.id::text || '-' || extract(epoch FROM COALESCE(p.published_at, p.created_at))::bigint::text)::text AS item_key,
       COALESCE(p.published_at, p.created_at)::timestamptz AS at
FROM catalog.products p
WHERE p.deleted_at IS NULL AND p.status = 'active'
  AND NOT EXISTS (SELECT 1 FROM catalog.collection_products cp JOIN catalog.collections c ON c.id = cp.collection_id
                  WHERE cp.product_id = p.id AND c.deleted_at IS NULL AND c.status = 'active')
ORDER BY p.name
LIMIT 100;
