-- Journeys (15f): emails that go on their own. Plan: PHASE-15-CAMPAIGNS-PLAN.md 10.11.

-- name: Journeys :many
SELECT kind, is_on, on_since, wait_hours, subject, body, button_label, button_path, updated_by_name, updated_at
FROM content.journeys
ORDER BY array_position(ARRAY['batch_opening', 'back_in_size', 'back_in_stock', 'saved_less', 'birthday', 'welcome', 'checkout_left', 'win_back', 'review_request'], kind);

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
-- have a piece left to review: kept (the store's rule, commerce.line_went_back), still sold on the store (a piece no
-- longer sold cannot be reviewed) and with no review yet. Never while a return on the order is open, never a test order, only to a buyer
-- who has not said no to review requests, and once per order. The product is the first such piece's name.
SELECT o.id::text AS order_id, o.number::text AS number, c.id::text AS customer_id, coalesce(first.product_name, '')::text AS product_name
FROM commerce.orders o
JOIN commerce.customers c ON c.id = o.customer_id
CROSS JOIN LATERAL (
    SELECT ol.product_name FROM commerce.order_lines ol
    JOIN catalog_public.variants_v2 v ON v.id = ol.variant_id
    WHERE ol.order_id = o.id
      AND NOT EXISTS (SELECT 1 FROM commerce.reviews r WHERE r.order_line_id = ol.id)
      AND NOT commerce.line_went_back(ol.id)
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

-- name: JourneySizeWaiters :many
-- G3: who waits for a sold out size of a product by email (agreed as on every list), the earliest first, for Back for
-- your size.
SELECT j.id::text AS join_id, j.customer_id::text AS customer_id, j.list_id::text AS variant_id, j.joined_at::timestamptz AS joined_at, j.told_at
FROM commerce.list_joins j
JOIN catalog.variants v ON v.id = j.list_id
JOIN commerce.customers c ON c.id = j.customer_id AND c.anonymised_at IS NULL
WHERE j.list_kind = 'variant' AND v.product_id = sqlc.arg(product_id)::uuid AND c.email IS NOT NULL AND (c.contact_ok OR j.told_ok)
ORDER BY j.joined_at, j.id;

-- name: JourneyStockDue :many
-- G3: people not told yet whose size, or piece (its Notify me list), can be bought from ready stock now, one row a
-- person, a list's earliest first and sizes before products. Someone who joined before the journey was switched on counts only once stock came in
-- after it. Someone with only a number is left waiting, for the team to tell.
SELECT j.id::text AS join_id, j.customer_id::text AS customer_id, j.list_kind::text AS list_kind, j.list_id::text AS list_id,
       j.joined_at::timestamptz AS joined_at, p.name AS product_name, p.slug AS product_slug,
       COALESCE(v.size, '')::text AS size, COALESCE(v.colour, '')::text AS colour
FROM commerce.list_joins j
JOIN commerce.customers c ON c.id = j.customer_id AND c.anonymised_at IS NULL
LEFT JOIN catalog.variants v ON j.list_kind = 'variant' AND v.id = j.list_id
JOIN catalog.products p ON p.id = CASE j.list_kind WHEN 'product' THEN j.list_id WHEN 'variant' THEN v.product_id END
WHERE j.told_at IS NULL AND c.email IS NOT NULL AND (c.contact_ok OR j.told_ok) AND p.sell_state = 'ready'
  -- variants_v3 holds only sizes on sale of a live product.
  AND EXISTS (SELECT 1 FROM catalog_public.variants_v3 a WHERE a.product_id = p.id AND a.available > 0 AND (v.id IS NULL OR a.id = v.id))
  AND (j.joined_at >= sqlc.arg(on_since)::timestamptz
       OR EXISTS (SELECT 1 FROM catalog.stock_movements m JOIN catalog.variants mv ON mv.id = m.variant_id
                  WHERE mv.product_id = p.id AND (v.id IS NULL OR mv.id = v.id) AND m.delta > 0
                    AND m.created_at >= sqlc.arg(on_since)::timestamptz))
ORDER BY j.list_kind DESC, j.list_id, j.joined_at, j.id
LIMIT 2000;

-- name: JourneyMarkTold :exec
-- The waits an email answered. Only the ones it read, so someone who joined a moment later still waits.
UPDATE commerce.list_joins SET told_at = sqlc.arg(at)::timestamptz
WHERE id = ANY(sqlc.arg(join_ids)::uuid[]) AND told_at IS NULL;

-- name: JourneySavedLessDue :many
-- G3: people who said yes to offers and saved a piece that costs less since a price that started in the last two days
-- (and since the journey was switched on): the lowest price of the sizes they can buy now, against the same sizes just
-- before it. Not someone who saved it after the price came down, who bought it, or who got this email this week. One
-- row a person: the piece they saved last.
WITH started AS (
  SELECT v.product_id, min(vp.starts_at)::timestamptz AS at
  FROM catalog.variant_prices vp
  JOIN catalog.variants v ON v.id = vp.variant_id
  WHERE vp.cancelled_at IS NULL AND vp.starts_at <= now() AND vp.starts_at > now() - interval '2 days'
    AND vp.starts_at >= sqlc.arg(on_since)::timestamptz AND (vp.ends_at IS NULL OR vp.ends_at > now())
  GROUP BY v.product_id
), less AS (
  SELECT s.product_id, s.at, p.name, p.slug
  FROM started s
  JOIN catalog.products p ON p.id = s.product_id
  JOIN LATERAL (
    SELECT min(a.price_paise) AS now_paise, min(b.price_paise) AS before_paise
    FROM catalog_public.variants_v3 a
    LEFT JOIN LATERAL catalog.effective_price(a.id, s.at - interval '1 microsecond') b ON true
    WHERE a.product_id = p.id
      AND ((p.sell_state = 'ready' AND a.available > 0)
           OR (p.sell_state = 'preorder' AND EXISTS (SELECT 1 FROM catalog.batches t WHERE t.product_id = p.id AND t.state = 'open')))
  ) c ON c.now_paise < c.before_paise
)
SELECT DISTINCT ON (c.id) c.id::text AS customer_id, l.product_id::text AS product_id, l.at::timestamptz AS at,
       l.name AS product_name, l.slug AS product_slug
FROM less l
JOIN commerce.saved_pieces sp ON sp.product_id = l.product_id AND sp.saved_at < l.at
JOIN commerce.customers c ON c.id = sp.customer_id
WHERE c.anonymised_at IS NULL AND c.email IS NOT NULL AND c.offers_ok
  AND NOT EXISTS (SELECT 1 FROM commerce.orders o JOIN commerce.order_lines ol ON ol.order_id = o.id JOIN catalog.variants bv ON bv.id = ol.variant_id
                  WHERE o.customer_id = c.id AND o.paid_at IS NOT NULL AND o.status NOT IN ('cancelled', 'refunded') AND bv.product_id = l.product_id)
  AND NOT EXISTS (SELECT 1 FROM content.journey_emails j
                  WHERE j.customer_id = c.id AND j.kind = 'saved_less' AND j.handed_at > now() - interval '7 days')
ORDER BY c.id, sp.saved_at DESC, l.product_id
LIMIT 200;

-- name: JourneyBirthdaysDue :many
-- G3: people whose birthday is today in IST (29 February is kept on the 28th in a year without one, as the store checks
-- when it sends) and who have not had this year's note.
WITH d AS (SELECT (now() AT TIME ZONE 'Asia/Kolkata')::date AS today)
SELECT c.id::text AS customer_id, extract(year FROM d.today)::int AS year
FROM d
JOIN commerce.customer_profiles b ON b.birth_month = extract(month FROM d.today)::int
  AND least(b.birth_day::int, extract(day FROM date_trunc('month', d.today) + interval '1 month - 1 day')::int) = extract(day FROM d.today)::int
JOIN commerce.customers c ON c.id = b.customer_id
WHERE c.anonymised_at IS NULL AND c.email IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM content.journey_emails j
                  WHERE j.customer_id = c.id AND j.kind = 'birthday' AND j.handed_at > now() - interval '300 days')
ORDER BY c.id
LIMIT 200;

-- name: JourneyWelcomesDue :many
-- G5: people who made an account at least the wait ago (and not more than two days past it), since the journey was
-- switched on, who said yes to offers. Once a person, ever.
SELECT c.id::text AS customer_id
FROM commerce.customers c
WHERE c.signed_up_at >= sqlc.arg(on_since)::timestamptz
  AND c.signed_up_at <= now() - make_interval(hours => sqlc.arg(wait_hours)::int)
  AND c.signed_up_at > now() - make_interval(hours => sqlc.arg(wait_hours)::int) - interval '2 days'
  AND c.anonymised_at IS NULL AND c.sign_in_blocked_at IS NULL AND c.email IS NOT NULL AND c.offers_ok
  AND NOT EXISTS (SELECT 1 FROM content.journey_emails j WHERE j.customer_id = c.id AND j.kind = 'welcome')
ORDER BY c.signed_up_at, c.id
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
