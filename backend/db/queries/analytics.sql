-- Visits to the store (S7c). The store writes analytics.visits and analytics.events; these only read them,
-- plus the one store secret that marks team devices.

-- name: AnalyticsLiveCount :one
SELECT count(*)::bigint FROM analytics.visits WHERE last_at >= sqlc.arg(since)::timestamptz;

-- name: AnalyticsLiveVisits :many
SELECT id::text AS id, started_at, last_at, COALESCE(source, '')::text AS source, COALESCE(campaign, '')::text AS campaign,
       COALESCE(city, '')::text AS city, COALESCE(region, '')::text AS region, COALESCE(device, '')::text AS device,
       COALESCE(landing_path, '')::text AS landing_path, COALESCE(last_path, '')::text AS last_path,
       COALESCE(pages, 0)::int AS pages, COALESCE(returning_visitor, false)::boolean AS returning_visitor,
       COALESCE(consent, false)::boolean AS consent, COALESCE(side, '')::text AS side
FROM analytics.visits
WHERE last_at >= sqlc.arg(since)::timestamptz
ORDER BY last_at DESC, id DESC
LIMIT 20;

-- name: AnalyticsLiveFeed :many
SELECT e.occurred_at, v.id::text AS visit_id, COALESCE(e.name, '')::text AS name, COALESCE(e.path, '')::text AS path, e.props,
       COALESCE(v.city, '')::text AS city, COALESCE(v.source, '')::text AS source, COALESCE(v.campaign, '')::text AS campaign,
       COALESCE(v.returning_visitor, false)::boolean AS returning_visitor
FROM analytics.events e
JOIN analytics.visits v ON v.id = e.visit_id
WHERE e.occurred_at >= sqlc.arg(since)::timestamptz AND e.name <> 'page_leave'
ORDER BY e.occurred_at DESC, e.id DESC
LIMIT 50;

-- name: AnalyticsListVisits :many
-- sides (H7b): which of men, women, both and none a visit may be; left out it is every visit.
SELECT id::text AS id, started_at, last_at, COALESCE(source, '')::text AS source, COALESCE(campaign, '')::text AS campaign,
       COALESCE(city, '')::text AS city, COALESCE(region, '')::text AS region, COALESCE(device, '')::text AS device,
       COALESCE(landing_path, '')::text AS landing_path, COALESCE(last_path, '')::text AS last_path,
       COALESCE(pages, 0)::int AS pages, COALESCE(returning_visitor, false)::boolean AS returning_visitor,
       COALESCE(consent, false)::boolean AS consent, COALESCE(side, '')::text AS side
FROM analytics.visits
WHERE started_at >= sqlc.arg(from_at)::timestamptz AND started_at < sqlc.arg(to_at)::timestamptz
  AND (sqlc.narg(source)::text IS NULL OR lower(source) = lower(sqlc.narg(source)::text))
  AND (sqlc.narg(device)::text IS NULL OR device = sqlc.narg(device)::text)
  AND (sqlc.narg(sides)::text[] IS NULL OR COALESCE(side, 'none') = ANY(sqlc.narg(sides)::text[]))
  -- Only the visits that did one thing of the season (W6).
  AND (sqlc.narg(did)::text IS NULL OR EXISTS (SELECT 1 FROM analytics.events e WHERE e.visit_id = visits.id
       AND e.name = sqlc.narg(did)::text AND e.props @> sqlc.arg(did_props)::jsonb))
ORDER BY started_at DESC, id DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: AnalyticsCountVisits :one
SELECT count(*)::bigint FROM analytics.visits
WHERE started_at >= sqlc.arg(from_at)::timestamptz AND started_at < sqlc.arg(to_at)::timestamptz
  AND (sqlc.narg(source)::text IS NULL OR lower(source) = lower(sqlc.narg(source)::text))
  AND (sqlc.narg(device)::text IS NULL OR device = sqlc.narg(device)::text)
  AND (sqlc.narg(sides)::text[] IS NULL OR COALESCE(side, 'none') = ANY(sqlc.narg(sides)::text[]))
  AND (sqlc.narg(did)::text IS NULL OR EXISTS (SELECT 1 FROM analytics.events e WHERE e.visit_id = visits.id
       AND e.name = sqlc.narg(did)::text AND e.props @> sqlc.arg(did_props)::jsonb));

-- name: AnalyticsGetVisit :one
SELECT id::text AS id, started_at, last_at, COALESCE(source, '')::text AS source, COALESCE(campaign, '')::text AS campaign,
       COALESCE(city, '')::text AS city, COALESCE(region, '')::text AS region, COALESCE(device, '')::text AS device,
       COALESCE(landing_path, '')::text AS landing_path, COALESCE(last_path, '')::text AS last_path,
       COALESCE(pages, 0)::int AS pages, COALESCE(returning_visitor, false)::boolean AS returning_visitor,
       COALESCE(consent, false)::boolean AS consent, COALESCE(side, '')::text AS side
FROM analytics.visits WHERE id = sqlc.arg(id)::uuid;

-- name: AnalyticsVisitEvents :many
SELECT occurred_at, COALESCE(name, '')::text AS name, COALESCE(path, '')::text AS path, props FROM analytics.events
WHERE visit_id = sqlc.arg(id)::uuid
ORDER BY occurred_at, id
LIMIT 500;

-- name: AnalyticsFunnel :one
SELECT
  (SELECT count(*) FROM analytics.visits v WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
    AND (sqlc.narg(sides)::text[] IS NULL OR COALESCE(v.side, 'none') = ANY(sqlc.narg(sides)::text[])))::bigint AS visits,
  -- The browsing step: a collection or the shop page (S6j), which shares the collection list.
  count(DISTINCT e.visit_id) FILTER (WHERE e.name IN ('collection_view', 'shop_view'))::bigint AS collections,
  count(DISTINCT e.visit_id) FILTER (WHERE e.name = 'product_view')::bigint AS products,
  count(DISTINCT e.visit_id) FILTER (WHERE e.name = 'size_pick')::bigint AS sizes,
  count(DISTINCT e.visit_id) FILTER (WHERE e.name IN ('list_join', 'bag_add'))::bigint AS bag,
  -- Checkout and paying (S9a-4c), written by the store's server. Paid is a visit whose Pay made an order that was
  -- then paid, test orders left out as on the dashboard.
  count(DISTINCT e.visit_id) FILTER (WHERE e.name = 'checkout_open')::bigint AS checkout,
  count(DISTINCT e.visit_id) FILTER (WHERE e.name = 'pay_start' AND EXISTS (SELECT 1 FROM commerce.orders o
      WHERE o.number = e.props->>'order' AND o.paid_at IS NOT NULL AND NOT o.is_test))::bigint AS paid
FROM analytics.events e
JOIN analytics.visits v ON v.id = e.visit_id
WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
  AND (sqlc.narg(sides)::text[] IS NULL OR COALESCE(v.side, 'none') = ANY(sqlc.narg(sides)::text[]))
  AND e.name IN ('collection_view', 'shop_view', 'product_view', 'size_pick', 'list_join', 'bag_add', 'checkout_open', 'pay_start');

-- name: AnalyticsFunnelCollections :many
-- One row per collection, and one for the shop page under the address "/shop" (never a collection's word).
WITH ev AS (
  SELECT e.visit_id, e.name, CASE WHEN e.name = 'shop_view' THEN '/shop' ELSE COALESCE(e.props->>'slug', '') END::text AS slug
  FROM analytics.events e
  JOIN analytics.visits v ON v.id = e.visit_id
  WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
    AND (sqlc.narg(sides)::text[] IS NULL OR COALESCE(v.side, 'none') = ANY(sqlc.narg(sides)::text[]))
    AND e.name IN ('collection_view', 'shop_view', 'product_view', 'size_pick')
), cv AS (
  SELECT DISTINCT visit_id, slug FROM ev WHERE name IN ('collection_view', 'shop_view') AND slug <> ''
), pv AS (
  SELECT DISTINCT visit_id FROM ev WHERE name = 'product_view'
), sp AS (
  SELECT DISTINCT visit_id FROM ev WHERE name = 'size_pick'
)
SELECT cv.slug::text AS slug, count(*)::bigint AS visits,
       count(pv.visit_id)::bigint AS products, count(sp.visit_id)::bigint AS sizes
FROM cv
LEFT JOIN pv ON pv.visit_id = cv.visit_id
LEFT JOIN sp ON sp.visit_id = cv.visit_id
GROUP BY cv.slug
ORDER BY count(*) DESC, cv.slug;

-- name: AnalyticsProductNames :many
SELECT slug, name FROM catalog.products WHERE deleted_at IS NULL;

-- name: AnalyticsCollectionNames :many
SELECT slug, name FROM catalog.collections WHERE deleted_at IS NULL;

-- name: AnalyticsInsertStoreSecretIfMissing :execrows
INSERT INTO vault.store_secrets (name, ciphertext, nonce, key_version, updated_by)
VALUES (sqlc.arg(name), sqlc.arg(ciphertext), sqlc.arg(nonce), sqlc.arg(key_version), sqlc.narg(actor))
ON CONFLICT (name) DO NOTHING;

-- name: AnalyticsLiveOrders :many
-- The order moments of the live feed (S9a-4b), read from the store's own order history: paid, packed, dispatched,
-- delivered, cancelled, came back. A Mission Control person is named, matched as text so a strange actor can never
-- fail the feed. How it was paid is looked up for the paid line only.
SELECT e.id, e.created_at, o.number, o.is_test, o.total_paise, e.to_status, e.actor,
       COALESCE(s.full_name, '')::text AS actor_name, COALESCE(o.courier, '')::text AS courier,
       COALESCE(CASE WHEN e.to_status = 'paid' THEN (SELECT p.method FROM commerce.payments p
                 WHERE p.order_id = o.id AND p.status = 'captured' ORDER BY p.created_at DESC LIMIT 1) END, '')::text AS method
FROM commerce.order_events e
JOIN commerce.orders o ON o.id = e.order_id
LEFT JOIN admin.staff_users s ON e.actor LIKE 'mc:%' AND s.id::text = substr(e.actor, 4)
WHERE e.created_at >= sqlc.arg(since)::timestamptz
  AND e.to_status IN ('paid', 'packed', 'shipped', 'delivered', 'cancelled', 'returned')
ORDER BY e.created_at DESC, e.id DESC
LIMIT 50;

-- name: AnalyticsLiveFailedPayments :many
-- Payments that failed in the feed window, with the payment service's reason.
SELECT p.updated_at, o.number, o.is_test, COALESCE(p.failure_reason, '')::text AS reason
FROM commerce.payments p
JOIN commerce.orders o ON o.id = p.order_id
WHERE p.status = 'failed' AND p.updated_at >= sqlc.arg(since)::timestamptz
ORDER BY p.updated_at DESC, p.id DESC
LIMIT 20;

-- name: SearchReadingTotals :one
-- How the store read the searches shoppers sent in a range (Shop search bot page): how many, how many Groq read and
-- called, why the store's own rules answered the rest, and the ones that went wrong. "dropped" may be JSON null.
SELECT
  count(*)::int AS searches,
  count(*) FILTER (WHERE read_by = 'ai')::int AS by_ai,
  count(*) FILTER (WHERE groq_called)::int AS groq_calls,
  count(*) FILTER (WHERE results = 0)::int AS nothing_found,
  count(*) FILTER (WHERE CASE WHEN jsonb_typeof(understood->'dropped') = 'array' THEN jsonb_array_length(understood->'dropped') > 0 ELSE false END)::int AS let_go,
  count(*) FILTER (WHERE cardinality(closed) > 0)::int AS closed,
  count(*) FILTER (WHERE fell_back = 'no_key')::int AS no_key,
  count(*) FILTER (WHERE fell_back = 'resting')::int AS resting,
  count(*) FILTER (WHERE fell_back = 'minute_full')::int AS minute_full,
  count(*) FILTER (WHERE fell_back = 'failed')::int AS failed,
  count(*) FILTER (WHERE fell_back = 'empty')::int AS empty,
  -- Only the calls Groq answered, so a timeout never reads as a slow answer.
  COALESCE(avg(duration_ms) FILTER (WHERE groq_called AND fell_back = ''), 0)::int AS avg_ms
FROM analytics.search_readings
WHERE read_at >= sqlc.arg(from_at)::timestamptz AND read_at < sqlc.arg(to_at)::timestamptz;

-- name: SearchReadings :many
-- The newest 50 searches in a range, all of them or only one kind that went wrong: nothing found, a wish let go, a
-- chip the shopper closed, or read by the store's own rules when AI was wanted.
SELECT COALESCE(id, 0)::bigint AS id, read_at, COALESCE(words, '')::text AS words, COALESCE(read_by, '')::text AS read_by, COALESCE(groq_called, false)::bool AS groq_called,
  COALESCE(fell_back, '')::text AS fell_back, COALESCE(model, '')::text AS model, COALESCE(duration_ms, 0)::int AS duration_ms,
  COALESCE(results, 0)::int AS results, COALESCE(understood, '{}')::jsonb AS understood, COALESCE(closed, '{}')::text[] AS closed
FROM analytics.search_readings
WHERE read_at >= sqlc.arg(from_at)::timestamptz AND read_at < sqlc.arg(to_at)::timestamptz
  AND CASE sqlc.arg(show)::text
    WHEN 'nothing' THEN results = 0
    WHEN 'let_go' THEN CASE WHEN jsonb_typeof(understood->'dropped') = 'array' THEN jsonb_array_length(understood->'dropped') > 0 ELSE false END
    WHEN 'closed' THEN cardinality(closed) > 0
    WHEN 'rules' THEN fell_back <> ''
    ELSE true END
ORDER BY read_at DESC, id DESC
LIMIT 50;

-- name: SeasonDays :many
-- Visits per IST day for the season's result (W6), with what they did in them. The product and bag steps are the
-- Funnel's own, so the two screens agree. Days with none are filled in Go.
WITH per AS (
  SELECT v.id, (v.started_at AT TIME ZONE 'Asia/Kolkata')::date AS day,
         COALESCE(bool_or(e.name = 'product_view'), false) AS product,
         COALESCE(bool_or(e.name IN ('list_join', 'bag_add')), false) AS bag,
         COALESCE(bool_or(e.name = 'midnight' AND e.props @> '{"step": "seen"}'), false) AS seen,
         COALESCE(bool_or(e.name = 'midnight' AND e.props @> '{"step": "skipped"}'), false) AS skipped
  FROM analytics.visits v
  LEFT JOIN analytics.events e ON e.visit_id = v.id AND e.name IN ('product_view', 'list_join', 'bag_add', 'midnight')
  WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
  GROUP BY v.id, day
)
SELECT to_char(day, 'YYYY-MM-DD')::text AS day, count(*)::bigint AS visits,
       count(*) FILTER (WHERE product)::bigint AS products, count(*) FILTER (WHERE bag)::bigint AS bags,
       count(*) FILTER (WHERE seen)::bigint AS seen, count(*) FILTER (WHERE skipped)::bigint AS skipped
FROM per
GROUP BY day
ORDER BY day;
