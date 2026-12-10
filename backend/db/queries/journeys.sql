-- Journeys (15f): emails that go on their own. Plan: PHASE-15-CAMPAIGNS-PLAN.md 10.11.

-- name: Journeys :many
SELECT kind, is_on, on_since, wait_hours, subject, body, button_label, button_path, updated_by_name, updated_at
FROM content.journeys
ORDER BY array_position(ARRAY['batch_opening', 'back_in_size', 'checkout_left', 'win_back', 'review_request'], kind);

-- name: LockJourney :one
SELECT kind, is_on, on_since, wait_hours, subject, body, button_label, button_path, updated_by_name, updated_at
FROM content.journeys WHERE kind = sqlc.arg(kind) FOR UPDATE;

-- name: SwitchJourney :exec
UPDATE content.journeys
SET is_on = sqlc.arg(is_on), on_since = CASE WHEN sqlc.arg(is_on)::bool THEN now() ELSE on_since END,
    updated_by_name = sqlc.arg(updated_by_name)
WHERE kind = sqlc.arg(kind);

-- name: SaveJourney :exec
-- NULL words are the server's defaults.
UPDATE content.journeys
SET wait_hours = sqlc.arg(wait_hours), subject = sqlc.narg(subject), body = sqlc.narg(body),
    button_label = sqlc.narg(button_label), button_path = sqlc.narg(button_path), updated_by_name = sqlc.arg(updated_by_name)
WHERE kind = sqlc.arg(kind);

-- name: JourneyBatchesDue :many
-- Batches opened since the journey was switched on, in the last two days, not called off, whose email this journey has
-- not handed yet. The batch's state is what it is now: one called off in between sends nothing.
SELECT b.id::text AS id, b.number, b.product_id::text AS product_id, p.name AS product_name, p.slug AS product_slug,
       b.opened_at::timestamptz AS opened_at
FROM catalog.batches b
JOIN catalog.products p ON p.id = b.product_id
WHERE b.opened_at IS NOT NULL AND b.opened_at >= sqlc.arg(on_since)::timestamptz AND b.opened_at > now() - interval '2 days'
  AND b.state <> 'called_off'
  AND NOT EXISTS (SELECT 1 FROM content.journey_emails j WHERE j.kind = sqlc.arg(kind) AND j.ref_id = b.id)
ORDER BY b.opened_at, b.id
LIMIT 50;

-- name: JourneyCheckoutsDue :many
-- Orders left unpaid (still waiting, or let go by the store's unpaid sweep) at least the wait ago, made since the
-- journey was switched on and in the two days after the wait, by a person who said yes to offers, who has not paid an
-- order since and got no reminder this week. One row per person: their latest such order.
SELECT DISTINCT ON (c.id) o.id::text AS order_id, c.id::text AS customer_id
FROM commerce.orders o
JOIN commerce.customers c ON (c.id = o.customer_id OR (o.customer_id IS NULL AND c.email IS NOT NULL AND c.email = o.email))
WHERE NOT o.is_test AND o.paid_at IS NULL
  -- Still waiting, or let go by the store for not being paid (its own notes, checkout/service.go and refund.go), never
  -- one the team cancelled. shortcut: matches the store's cancel notes, so a reworded note there needs this list too.
  AND (o.status = 'pending_payment' OR (o.status = 'cancelled' AND o.cancel_reason IN
       ('Payment not received in time', 'The checkout ran out of time', 'The payment could not be started')))
  AND o.created_at <= now() - make_interval(hours => sqlc.arg(wait_hours)::int)
  AND o.created_at > now() - make_interval(hours => sqlc.arg(wait_hours)::int) - interval '2 days'
  AND o.created_at >= sqlc.arg(on_since)::timestamptz
  AND c.anonymised_at IS NULL AND c.offers_ok
  AND NOT EXISTS (SELECT 1 FROM commerce.payments p WHERE p.order_id = o.id AND p.status = 'captured')
  AND NOT EXISTS (SELECT 1 FROM commerce.orders later
                  WHERE later.paid_at IS NOT NULL AND later.created_at > o.created_at
                    AND (later.customer_id = c.id OR (later.customer_id IS NULL AND later.email = c.email)))
  -- Not while they have a newer checkout still waiting: they may be paying right now.
  AND NOT EXISTS (SELECT 1 FROM commerce.orders newer
                  WHERE newer.status = 'pending_payment' AND newer.created_at > o.created_at
                    AND (newer.customer_id = c.id OR (newer.customer_id IS NULL AND newer.email = c.email)))
  AND NOT EXISTS (SELECT 1 FROM content.journey_emails j WHERE j.kind = 'checkout_left' AND j.ref_id = o.id)
  AND NOT EXISTS (SELECT 1 FROM content.journey_emails j
                  WHERE j.customer_id = c.id AND j.kind = 'checkout_left' AND j.handed_at > now() - interval '7 days')
ORDER BY c.id, o.created_at DESC
LIMIT 200;

-- name: JourneyHanded :one
-- Whether a journey's email for this batch, order or buyer was handed to the store.
SELECT EXISTS (SELECT 1 FROM content.journey_emails WHERE kind = sqlc.arg(kind) AND ref_id = sqlc.arg(ref_id)::uuid)::bool;

-- name: JourneyRemindersPaid :many
-- Reminders handed in the last three days whose order has been paid since: they are called off at the store.
SELECT j.id::text AS id
FROM content.journey_emails j
JOIN commerce.orders o ON o.id = j.ref_id
WHERE j.kind = 'checkout_left' AND j.called_off_at IS NULL AND j.handed_at > now() - interval '3 days'
  AND (o.paid_at IS NOT NULL OR EXISTS (SELECT 1 FROM commerce.payments p WHERE p.order_id = o.id AND p.status = 'captured'))
LIMIT 200;

-- name: CallOffJourneyEmail :exec
UPDATE content.journey_emails SET called_off_at = now() WHERE id = sqlc.arg(id)::uuid AND called_off_at IS NULL;

-- name: JourneyWinBacksDue :many
-- People who said yes to offers whose last real paid order is older than the wait and not more than 30 days past it,
-- and who have not had this email for that order. It starts from that month of paid orders, not from every customer.
SELECT DISTINCT ON (c.id) c.id::text AS customer_id, o.id::text AS order_id
FROM commerce.orders o
JOIN commerce.customers c ON (c.id = o.customer_id OR (o.customer_id IS NULL AND c.email IS NOT NULL AND o.email = c.email))
WHERE o.paid_at IS NOT NULL AND NOT o.is_test AND o.status NOT IN ('cancelled', 'refunded')
  AND o.paid_at <= now() - make_interval(hours => sqlc.arg(wait_hours)::int)
  AND o.paid_at > now() - make_interval(hours => sqlc.arg(wait_hours)::int) - interval '30 days'
  AND c.anonymised_at IS NULL AND c.offers_ok
  AND NOT EXISTS (SELECT 1 FROM commerce.orders later
                  WHERE later.paid_at > o.paid_at AND NOT later.is_test AND later.status NOT IN ('cancelled', 'refunded')
                    AND (later.customer_id = c.id OR (later.customer_id IS NULL AND later.email = c.email)))
  AND NOT EXISTS (SELECT 1 FROM content.journey_emails j WHERE j.kind = 'win_back' AND j.ref_id = o.id)
ORDER BY c.id, o.paid_at DESC
LIMIT 200;

-- name: JourneyReviewsDue :many
-- Orders delivered at least the wait ago (and not more than two days past it), since the journey was switched on, that
-- have a piece left to review: kept (the store's rule, store reviews.sql: never in a return that was not refused or
-- called off) and with no review yet. Never while a return on the order is open, never a test order, only to a buyer
-- who has not said no to review requests, and once per order. The product is the first such piece's name.
SELECT o.id::text AS order_id, o.number::text AS number, c.id::text AS customer_id, coalesce(first.product_name, '')::text AS product_name
FROM commerce.orders o
JOIN commerce.customers c ON c.id = o.customer_id
CROSS JOIN LATERAL (
    SELECT ol.product_name FROM commerce.order_lines ol
    WHERE ol.order_id = o.id
      AND NOT EXISTS (SELECT 1 FROM commerce.reviews r WHERE r.order_line_id = ol.id)
      AND NOT EXISTS (SELECT 1 FROM commerce.return_lines rl JOIN commerce.return_requests rr ON rr.id = rl.request_id
                      WHERE rl.order_line_id = ol.id AND rr.state NOT IN ('refused', 'called_off'))
    ORDER BY ol.created_at, ol.id
    LIMIT 1
) first
WHERE o.status = 'delivered' AND NOT o.is_test
  AND o.delivered_at <= now() - make_interval(hours => sqlc.arg(wait_hours)::int)
  AND o.delivered_at > now() - make_interval(hours => sqlc.arg(wait_hours)::int) - interval '2 days'
  AND o.delivered_at >= sqlc.arg(on_since)::timestamptz
  AND c.anonymised_at IS NULL AND c.reviews_ok
  AND NOT EXISTS (SELECT 1 FROM commerce.return_requests rr WHERE rr.order_id = o.id AND rr.closed_at IS NULL)
  AND NOT EXISTS (SELECT 1 FROM content.journey_emails j WHERE j.kind = 'review_request' AND j.ref_id = o.id)
ORDER BY o.delivered_at, o.id
LIMIT 200;

-- name: InsertJourneyEmail :execrows
INSERT INTO content.journey_emails (id, kind, ref_id, customer_id, people)
VALUES (sqlc.arg(id)::uuid, sqlc.arg(kind), sqlc.arg(ref_id)::uuid, sqlc.narg(customer_id)::uuid, sqlc.arg(people))
ON CONFLICT DO NOTHING;

-- name: JourneyCounts :many
-- What each journey's emails did in the last 30 days, from the store's send log.
SELECT j.kind,
       count(*) FILTER (WHERE s.status IN ('sent', 'unknown'))::int AS sent,
       count(*) FILTER (WHERE s.status IN ('queued', 'sending'))::int AS waiting,
       count(*) FILTER (WHERE s.unsub_at IS NOT NULL)::int AS unsubscribed
FROM content.journey_emails j
JOIN commerce.message_sends s ON s.email_id = j.id
WHERE j.handed_at > now() - interval '30 days'
GROUP BY j.kind;
