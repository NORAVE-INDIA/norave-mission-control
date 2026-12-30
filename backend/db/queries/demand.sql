-- The Demand board and the dashboard cards (S7f). Read only: the visits and events the store records, with names and
-- collection membership from the catalogue. A visit belongs to a range by when it started, as in the Funnel, and list
-- joins are counted from the list_join events, so removing a person never changes past numbers.

-- name: DemandTotals :one
SELECT
  (SELECT count(*) FROM analytics.visits WHERE started_at >= sqlc.arg(from_at)::timestamptz AND started_at < sqlc.arg(to_at)::timestamptz)::bigint AS visits,
  count(DISTINCT e.visit_id) FILTER (WHERE e.name = 'product_view')::bigint AS product_visits,
  count(*) FILTER (WHERE e.name = 'list_join')::bigint AS joins
FROM analytics.events e
JOIN analytics.visits v ON v.id = e.visit_id
WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
  AND e.name IN ('product_view', 'list_join');

-- name: DemandVisitors :one
-- People in a range: a visitor number when they allowed it, else the day number.
SELECT count(DISTINCT COALESCE(visitor_id, day_id))::bigint FROM analytics.visits
WHERE started_at >= sqlc.arg(from_at)::timestamptz AND started_at < sqlc.arg(to_at)::timestamptz;

-- name: DemandProducts :many
-- Every live product, also those nobody opened, with what people did on it.
WITH ev AS (
  SELECT e.visit_id, e.name,
         CASE WHEN e.name = 'page_leave' THEN substring(e.path FROM '^/products/([a-z0-9-]+)$') ELSE e.props->>'slug' END AS slug,
         CASE WHEN e.name = 'page_leave' THEN COALESCE((e.props->>'ms')::numeric, 0) ELSE 0 END AS ms
  FROM analytics.events e
  JOIN analytics.visits v ON v.id = e.visit_id
  WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
    AND (e.name IN ('product_view', 'size_pick', 'bag_add')
      OR (e.name = 'list_join' AND e.props->>'list' = 'product')
      OR (e.name = 'page_leave' AND e.path LIKE '/products/%'))
), st AS (
  SELECT slug,
         count(DISTINCT visit_id) FILTER (WHERE name = 'product_view') AS visits,
         sum(ms) AS ms,
         count(DISTINCT visit_id) FILTER (WHERE name = 'size_pick') AS sizes,
         count(*) FILTER (WHERE name = 'list_join') AS joins,
         count(*) FILTER (WHERE name = 'bag_add') AS bag_adds,
         -- Visits that wanted it: put a size in the bag or joined its list, each visit once.
         count(DISTINCT visit_id) FILTER (WHERE name IN ('bag_add', 'list_join')) AS wanted
  FROM ev WHERE COALESCE(slug, '') <> ''
  GROUP BY slug
)
SELECT p.id::text AS id, p.slug::text AS slug, p.name::text AS name, p.sell_state::text AS sell_state,
       COALESCE(st.visits, 0)::bigint AS visits, COALESCE(st.ms, 0)::bigint AS ms,
       COALESCE(st.sizes, 0)::bigint AS sizes, COALESCE(st.joins, 0)::bigint AS joins,
       COALESCE(st.bag_adds, 0)::bigint AS bag_adds,
       COALESCE(st.wanted, 0)::bigint AS wanted,
       -- The main photo for the Demand charts: finished and not deleted, as the store shows.
       COALESCE((SELECT a.variants FROM catalog.product_images pi JOIN catalog.media_assets a ON a.id = pi.asset_id
         WHERE pi.product_id = p.id AND pi.position = 0 AND a.status = 'ready' AND a.deleted_at IS NULL LIMIT 1), '[]'::jsonb)::jsonb AS thumb_variants,
       -- Pieces reserved in the range (S8c): batch numbers held by a confirmed payment and still held.
       (SELECT count(*) FROM catalog.batch_pieces x JOIN catalog.batches b ON b.id = x.batch_id
         WHERE b.product_id = p.id AND x.state = 'held'
           AND x.held_at >= sqlc.arg(from_at)::timestamptz AND x.held_at < sqlc.arg(to_at)::timestamptz)::bigint AS reserved,
       -- Pieces paid for in the range (S9a-4c), test orders left out as on the dashboard; counted when paid, so a later
       -- cancel never changes a past day.
       (SELECT COALESCE(sum(l.quantity), 0) FROM commerce.order_lines l
         JOIN commerce.orders o ON o.id = l.order_id
         JOIN catalog.variants cv ON cv.id = l.variant_id
         WHERE cv.product_id = p.id AND NOT o.is_test
           AND o.paid_at >= sqlc.arg(from_at)::timestamptz AND o.paid_at < sqlc.arg(to_at)::timestamptz)::bigint AS paid,
       -- Pieces saved with the heart right now (Phase 4, step 4c), whatever the range: a save is kept until let go.
       (SELECT count(*) FROM commerce.saved_pieces sp WHERE sp.product_id = p.id)::bigint AS saved,
       -- Reviews the store shows on it right now (Phase 8c), whatever the range, and their average stars: shown by the
       -- team, the order delivered and the piece never sent back, the store's own rule (its db/queries/reviews.sql).
       COALESCE(rv.n, 0)::bigint AS reviews, COALESCE(rv.stars, 0)::float8 AS stars
FROM catalog.products p
LEFT JOIN st ON st.slug = p.slug
LEFT JOIN LATERAL (
  SELECT count(*) AS n, avg(r.stars) AS stars
  FROM commerce.reviews r
  LEFT JOIN commerce.orders o ON o.id = r.order_id
  WHERE r.product_id = p.id AND r.state = 'shown'
    AND (r.order_id IS NULL OR (o.status = 'delivered' AND NOT commerce.line_went_back(r.order_line_id)))
) rv ON true
WHERE p.status = 'active' AND p.deleted_at IS NULL
ORDER BY COALESCE(st.visits, 0) DESC, p.name, p.slug;

-- name: DemandCollections :many
-- Every active collection with its live pieces, the visits that opened it, the visits that went on to one of its
-- pieces, the time on its page, and the joins on its own list and its pieces' lists.
WITH ev AS (
  SELECT e.visit_id, e.name, e.props->>'list' AS list,
         CASE WHEN e.name = 'page_leave' THEN substring(e.path FROM '^/collections/([a-z0-9-]+)$') ELSE e.props->>'slug' END AS slug,
         CASE WHEN e.name = 'page_leave' THEN COALESCE((e.props->>'ms')::numeric, 0) ELSE 0 END AS ms
  FROM analytics.events e
  JOIN analytics.visits v ON v.id = e.visit_id
  WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
    AND (e.name IN ('collection_view', 'product_view', 'list_join')
      OR (e.name = 'page_leave' AND e.path LIKE '/collections/%'))
), members AS (
  SELECT cp.collection_id, p.slug
  FROM catalog.collection_products cp
  JOIN catalog.products p ON p.id = cp.product_id AND p.status = 'active' AND p.deleted_at IS NULL
), cv AS (
  SELECT DISTINCT visit_id, slug FROM ev WHERE name = 'collection_view' AND COALESCE(slug, '') <> ''
), pv AS (
  SELECT DISTINCT visit_id, slug FROM ev WHERE name = 'product_view' AND COALESCE(slug, '') <> ''
)
SELECT c.id::text AS id, c.slug::text AS slug, c.name::text AS name,
       (SELECT count(*) FROM members m WHERE m.collection_id = c.id)::bigint AS pieces,
       (SELECT count(*) FROM cv WHERE cv.slug = c.slug)::bigint AS visits,
       (SELECT count(DISTINCT cv.visit_id) FROM cv
          JOIN pv ON pv.visit_id = cv.visit_id
          JOIN members m ON m.collection_id = c.id AND m.slug = pv.slug
        WHERE cv.slug = c.slug)::bigint AS product_visits,
       (SELECT COALESCE(sum(ev.ms), 0) FROM ev WHERE ev.name = 'page_leave' AND ev.slug = c.slug)::bigint AS ms,
       (SELECT count(*) FROM ev WHERE ev.name = 'list_join'
          AND ((ev.list = 'collection' AND ev.slug = c.slug)
            OR (ev.list = 'product' AND ev.slug IN (SELECT m.slug FROM members m WHERE m.collection_id = c.id))))::bigint AS joins,
       -- Only a finished photo that is not deleted, as the store shows.
       COALESCE((SELECT a.variants FROM catalog.media_assets a WHERE a.id = c.cover_asset_id AND a.status = 'ready' AND a.deleted_at IS NULL), '[]'::jsonb)::jsonb AS thumb_variants
FROM catalog.collections c
WHERE c.status = 'active' AND c.deleted_at IS NULL
ORDER BY 5 DESC, c.name, c.slug;

-- name: DemandOptions :many
-- The sizes and colours people picked, per product, most picked first.
WITH picks AS (
  SELECT e.visit_id, e.props->>'slug' AS slug, 'size'::text AS kind, e.props->>'size' AS value
  FROM analytics.events e
  JOIN analytics.visits v ON v.id = e.visit_id
  WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
    AND e.name = 'size_pick'
  UNION ALL
  SELECT e.visit_id, e.props->>'slug', 'colour'::text, e.props->>'colour'
  FROM analytics.events e
  JOIN analytics.visits v ON v.id = e.visit_id
  WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
    AND e.name = 'size_pick'
)
SELECT slug::text AS slug, kind::text AS kind, value::text AS value, count(DISTINCT visit_id)::bigint AS visits
FROM picks
WHERE COALESCE(slug, '') <> '' AND COALESCE(value, '') <> ''
GROUP BY slug, kind, value
ORDER BY 4 DESC, slug, kind, value
LIMIT 100;

-- name: DemandAudience :many
-- The visits of a range split by one thing about them (by: source, campaign, city, device, side, hour or weekday, the
-- last two in IST), with how many opened a product and how many joined a list.
WITH vs AS (
  SELECT v.id,
         (CASE sqlc.arg(by)::text
            WHEN 'source' THEN lower(COALESCE(v.source, ''))
            WHEN 'campaign' THEN COALESCE(v.campaign, '')
            WHEN 'city' THEN COALESCE(v.city, '')
            WHEN 'device' THEN COALESCE(v.device, '')
            WHEN 'side' THEN COALESCE(v.side, 'none')
            WHEN 'hour' THEN extract(hour FROM v.started_at AT TIME ZONE 'Asia/Kolkata')::int::text
            ELSE extract(isodow FROM v.started_at AT TIME ZONE 'Asia/Kolkata')::int::text
          END)::text AS key
  FROM analytics.visits v
  WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
), per AS (
  SELECT vs.key, vs.id,
         COALESCE(bool_or(e.name = 'product_view'), false) AS opened,
         COALESCE(bool_or(e.name = 'list_join'), false) AS joined
  FROM vs
  LEFT JOIN analytics.events e ON e.visit_id = vs.id AND e.name IN ('product_view', 'list_join')
  GROUP BY vs.key, vs.id
)
SELECT key::text AS key, count(*)::bigint AS visits,
       count(*) FILTER (WHERE opened)::bigint AS product_visits,
       count(*) FILTER (WHERE joined)::bigint AS joins
FROM per
GROUP BY key
ORDER BY 2 DESC, key;

-- name: DemandAudienceTop :many
-- The product each group opened most (by visits), one row per group.
WITH vs AS (
  SELECT v.id,
         (CASE sqlc.arg(by)::text
            WHEN 'source' THEN lower(COALESCE(v.source, ''))
            WHEN 'campaign' THEN COALESCE(v.campaign, '')
            WHEN 'city' THEN COALESCE(v.city, '')
            WHEN 'device' THEN COALESCE(v.device, '')
            WHEN 'side' THEN COALESCE(v.side, 'none')
            WHEN 'hour' THEN extract(hour FROM v.started_at AT TIME ZONE 'Asia/Kolkata')::int::text
            ELSE extract(isodow FROM v.started_at AT TIME ZONE 'Asia/Kolkata')::int::text
          END)::text AS key
  FROM analytics.visits v
  WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
), opens AS (
  SELECT vs.key, e.props->>'slug' AS slug, count(DISTINCT e.visit_id) AS visits
  FROM vs
  JOIN analytics.events e ON e.visit_id = vs.id AND e.name = 'product_view'
  WHERE COALESCE(e.props->>'slug', '') <> ''
  GROUP BY vs.key, e.props->>'slug'
)
SELECT DISTINCT ON (key) key::text AS key, slug::text AS slug, visits::bigint AS visits
FROM opens
ORDER BY key, visits DESC, slug;

-- name: DemandTopProduct :many
-- The live product the visits of a range opened most, for the dashboard card (polled, so kept small).
SELECT p.slug::text AS slug, p.name::text AS name, count(DISTINCT e.visit_id)::bigint AS visits
FROM analytics.events e
JOIN analytics.visits v ON v.id = e.visit_id
JOIN catalog.products p ON p.slug = e.props->>'slug' AND p.status = 'active' AND p.deleted_at IS NULL
WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
  AND e.name = 'product_view'
GROUP BY p.slug, p.name
ORDER BY 3 DESC, p.name, p.slug
LIMIT 1;

-- name: ChartLiveMinutes :many
-- How many visits did something in each minute since a moment (the Live line). Minutes with none are filled in Go.
SELECT date_trunc('minute', e.occurred_at)::timestamptz AS at, count(DISTINCT e.visit_id)::bigint AS visits
FROM analytics.events e
WHERE e.occurred_at >= sqlc.arg(since)::timestamptz
GROUP BY 1
ORDER BY 1;

-- name: ChartDays :many
-- Visits per IST day of a range, with those that opened a product, joined a list, and opened each
-- side of the store (a visit to both counts in each). Days with none are
-- filled in Go. Product opens and joins come from raw events, which are kept six months.
WITH vs AS (
  SELECT v.id, v.side, (v.started_at AT TIME ZONE 'Asia/Kolkata')::date AS day
  FROM analytics.visits v
  WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
), per AS (
  SELECT vs.day, vs.id, vs.side,
         COALESCE(bool_or(e.name = 'product_view'), false) AS opened,
         COALESCE(bool_or(e.name = 'list_join'), false) AS joined
  FROM vs
  LEFT JOIN analytics.events e ON e.visit_id = vs.id AND e.name IN ('product_view', 'list_join')
  GROUP BY vs.day, vs.id, vs.side
)
SELECT to_char(day, 'YYYY-MM-DD')::text AS day, count(*)::bigint AS visits,
       count(*) FILTER (WHERE opened)::bigint AS product_visits,
       count(*) FILTER (WHERE joined)::bigint AS joins,
       count(*) FILTER (WHERE side IN ('men', 'both'))::bigint AS men,
       count(*) FILTER (WHERE side IN ('women', 'both'))::bigint AS women
FROM per
GROUP BY day
ORDER BY day;

-- name: ChartHeat :many
-- Visits of a range by IST day of the week (1 Monday to 7 Sunday) and hour (0 to 23), for the heatmap.
SELECT extract(isodow FROM v.started_at AT TIME ZONE 'Asia/Kolkata')::int AS weekday,
       extract(hour FROM v.started_at AT TIME ZONE 'Asia/Kolkata')::int AS hour,
       count(*)::bigint AS visits
FROM analytics.visits v
WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
GROUP BY 1, 2
ORDER BY 1, 2;

-- name: DemandFilters :many
-- What shoppers filtered lists by (store collection-browser.tsx and the new search's Deals chip): each choice with how
-- many visits set it, most first. Sizes, colours and sell states arrive joined by commas; prices in whole rupees.
WITH f AS (
  SELECT e.visit_id, e.props
  FROM analytics.events e
  JOIN analytics.visits v ON v.id = e.visit_id
  WHERE v.started_at >= sqlc.arg(from_at)::timestamptz AND v.started_at < sqlc.arg(to_at)::timestamptz
    AND e.name = 'filter'
), picks AS (
  SELECT visit_id, 'size'::text AS kind, btrim(x) AS value FROM f, regexp_split_to_table(COALESCE(props->>'size', ''), ',') AS x
  UNION ALL
  SELECT visit_id, 'colour', btrim(x) FROM f, regexp_split_to_table(COALESCE(props->>'colour', ''), ',') AS x
  UNION ALL
  SELECT visit_id, 'state', btrim(x) FROM f, regexp_split_to_table(COALESCE(props->>'state', ''), ',') AS x
  UNION ALL
  SELECT visit_id, 'offers', 'yes' FROM f WHERE props->>'offers' IN ('true', '1')
  UNION ALL
  SELECT visit_id, 'available', 'yes' FROM f WHERE props->>'available' IN ('true', '1')
  UNION ALL
  SELECT visit_id, 'discount', props->>'discount' FROM f WHERE props->>'discount' ~ '^[1-9][0-9]?$'
  UNION ALL
  -- A bound of 0 or an odd value is no bound, so "from ₹0 to ₹3,000" and "up to ₹3,000" count as one choice.
  SELECT visit_id, 'price',
         (CASE WHEN props->>'min_price' ~ '^[1-9][0-9]{0,6}$' THEN props->>'min_price' ELSE '' END) || '-' ||
         (CASE WHEN props->>'max_price' ~ '^[1-9][0-9]{0,6}$' THEN props->>'max_price' ELSE '' END)
  FROM f WHERE props->>'min_price' ~ '^[1-9][0-9]{0,6}$' OR props->>'max_price' ~ '^[1-9][0-9]{0,6}$'
)
SELECT kind::text AS kind, value::text AS value, count(DISTINCT visit_id)::bigint AS visits
FROM picks
WHERE value <> '' AND length(value) <= 60
GROUP BY kind, value
ORDER BY 3 DESC, kind, value
LIMIT 40;
