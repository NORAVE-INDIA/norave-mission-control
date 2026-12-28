-- People and Lists (S7e). The store writes commerce.customers and commerce.list_joins; Mission Control reads them,
-- marks a list as told (told_at only) and removes a person on request. The one tap tokens are never read here.

-- name: PeopleList :many
-- One page of people who joined a list, signed up for every new batch on a page (signup_page, S6j) or made an account
-- (S8b-4). Filters are optional (NULL means all). A list looks at list joins only; a day range takes a join, a signup
-- or an account made in those days. account is 'yes' (has an account) or 'no' (Notify me only). q matches a
-- name, an email or a number.
SELECT c.id::text AS id, COALESCE(c.phone, '')::text AS phone, COALESCE(c.email::text, '')::text AS email,
       COALESCE(c.full_name, '')::text AS full_name, c.contact_ok::boolean AS contact_ok, c.created_at,
       c.signed_up_at, c.sign_in_blocked_at,
       EXISTS (SELECT 1 FROM commerce.customer_identities i WHERE i.customer_id = c.id AND i.provider = 'google')::bool AS has_google,
       COALESCE(v.source, '')::text AS source, COALESCE(v.campaign, '')::text AS campaign, COALESCE(v.city, '')::text AS city,
       COALESCE(c.signup_page, '')::text AS signup_page,
       count(*) OVER ()::bigint AS total_rows
FROM commerce.customers c
LEFT JOIN analytics.visits v ON v.id = c.first_visit_id
WHERE c.anonymised_at IS NULL
  AND (
    -- The Every new batch list: who said yes to every batch themselves (see PeopleBatchCounts), on that day.
    (sqlc.arg(batch)::bool AND c.contact_ok AND (c.signup_page IS NOT NULL OR (c.signed_up_at IS NOT NULL AND c.contact_ok_at IS NOT NULL))
     AND (sqlc.narg(from_at)::timestamptz IS NULL OR COALESCE(c.signup_at, c.contact_ok_at, c.created_at) >= sqlc.narg(from_at)::timestamptz)
     AND (sqlc.narg(to_at)::timestamptz IS NULL OR COALESCE(c.signup_at, c.contact_ok_at, c.created_at) < sqlc.narg(to_at)::timestamptz))
    OR (NOT sqlc.arg(batch)::bool AND (
    (sqlc.narg(list_kind)::text IS NULL AND c.signed_up_at IS NOT NULL
     AND (sqlc.narg(from_at)::timestamptz IS NULL OR c.signed_up_at >= sqlc.narg(from_at)::timestamptz)
     AND (sqlc.narg(to_at)::timestamptz IS NULL OR c.signed_up_at < sqlc.narg(to_at)::timestamptz))
    OR (sqlc.narg(list_kind)::text IS NULL AND c.signup_page IS NOT NULL
     AND (sqlc.narg(from_at)::timestamptz IS NULL OR c.created_at >= sqlc.narg(from_at)::timestamptz)
     AND (sqlc.narg(to_at)::timestamptz IS NULL OR c.created_at < sqlc.narg(to_at)::timestamptz))
    OR EXISTS (
      SELECT 1 FROM commerce.list_joins j
      WHERE j.customer_id = c.id
        AND (sqlc.narg(list_kind)::text IS NULL OR (j.list_kind = sqlc.narg(list_kind)::text AND j.list_id = sqlc.narg(list_id)::uuid))
        AND (sqlc.narg(from_at)::timestamptz IS NULL OR j.joined_at >= sqlc.narg(from_at)::timestamptz)
        AND (sqlc.narg(to_at)::timestamptz IS NULL OR j.joined_at < sqlc.narg(to_at)::timestamptz)))))
  AND (sqlc.narg(account)::text IS NULL
       OR (sqlc.narg(account)::text = 'yes' AND c.signed_up_at IS NOT NULL)
       OR (sqlc.narg(account)::text = 'no' AND c.signed_up_at IS NULL))
  AND (sqlc.narg(q)::text IS NULL OR c.email::text ILIKE '%' || sqlc.narg(q)::text || '%'
       OR c.full_name ILIKE '%' || sqlc.narg(q)::text || '%'
       OR (sqlc.narg(digits)::text IS NOT NULL AND c.phone LIKE '%' || sqlc.narg(digits)::text || '%'))
ORDER BY c.created_at DESC, c.id DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: PeopleGet :one
-- One person with their account (S8b-4): never a token, a password or Google's account number.
SELECT c.id::text AS id, COALESCE(c.phone, '')::text AS phone, COALESCE(c.email::text, '')::text AS email,
       COALESCE(c.full_name, '')::text AS full_name, COALESCE(c.photo_url, '')::text AS photo_url,
       c.contact_ok::boolean AS contact_ok, c.created_at, c.contact_ok_at,
       c.signed_up_at, c.last_sign_in_at, c.sign_in_blocked_at, c.terms_accepted_at,
       EXISTS (SELECT 1 FROM commerce.customer_identities i WHERE i.customer_id = c.id AND i.provider = 'google')::bool AS has_google,
       (SELECT pw.set_at FROM commerce.customer_passwords pw WHERE pw.customer_id = c.id) AS password_set_at,
       COALESCE((SELECT s.method FROM commerce.sign_ins s WHERE s.customer_id = c.id ORDER BY s.at DESC, s.id DESC LIMIT 1), '')::text AS last_method,
       COALESCE(v.source, '')::text AS source, COALESCE(v.campaign, '')::text AS campaign, COALESCE(v.city, '')::text AS city,
       COALESCE(c.signup_page, '')::text AS signup_page,
       -- Phase 6a: the yes to every new batch by the one rule of the Every new batch list, the offers choice, and the
       -- review requests choice (8d, on until they say no).
       (c.contact_ok AND (c.signup_page IS NOT NULL OR (c.signed_up_at IS NOT NULL AND c.contact_ok_at IS NOT NULL)))::boolean AS new_batches,
       COALESCE(c.signup_at, c.contact_ok_at) AS new_batches_at, c.offers_ok::boolean AS offers_ok, c.offers_ok_at,
       c.reviews_ok::boolean AS reviews_ok, c.reviews_ok_at,
       -- Onboarding (store O2, O3): what they told the store's welcome, every part optional. Never the photo itself.
       COALESCE(pr.birth_day, 0)::int AS birth_day, COALESCE(pr.birth_month, 0)::int AS birth_month,
       COALESCE(pr.age_range, '')::text AS age_range, COALESCE(pr.gender, '')::text AS gender,
       COALESCE(pr.picture, '')::text AS picture
FROM commerce.customers c
LEFT JOIN analytics.visits v ON v.id = c.first_visit_id
LEFT JOIN commerce.customer_profiles pr ON pr.customer_id = c.id
WHERE c.id = sqlc.arg(id)::uuid AND c.anonymised_at IS NULL;

-- name: PeoplePhoto :one
-- The photo a person gave the store as their account picture (store O3), only while it is their chosen picture.
SELECT pr.photo
FROM commerce.customer_profiles pr
JOIN commerce.customers c ON c.id = pr.customer_id
WHERE pr.customer_id = sqlc.arg(id)::uuid AND pr.picture = 'upload' AND pr.photo IS NOT NULL AND c.anonymised_at IS NULL;

-- name: PeopleChoices :many
-- Phase 6a: a person's choice record, newest first: each yes and no with the words shown, where and when, and the
-- product, collection or size a Notify me yes was for.
SELECT k.id::text AS id, k.channel::text AS channel, k.yes::boolean AS yes, k.place::text AS place, k.words::text AS words, k.at,
       concat_ws(', ', COALESCE(p.name, cl.name), NULLIF(v.size, ''), NULLIF(v.colour, ''))::text AS list_name
FROM commerce.consents k
LEFT JOIN catalog.variants v ON k.list_kind = 'variant' AND v.id = k.list_id
LEFT JOIN catalog.products p ON p.id = CASE k.list_kind WHEN 'product' THEN k.list_id WHEN 'variant' THEN v.product_id END
LEFT JOIN catalog.collections cl ON k.list_kind = 'collection' AND cl.id = k.list_id
WHERE k.customer_id = sqlc.arg(id)::uuid
ORDER BY k.at DESC, k.id DESC
LIMIT 50;

-- name: PeopleJoins :many
-- The lists of some people, newest first, with the name and address word of the product or collection; a wait for a
-- sold out size (G3) is named as the piece and its size.
SELECT j.customer_id::text AS customer_id, j.list_kind::text AS list_kind, j.list_id::text AS list_id,
       concat_ws(', ', COALESCE(p.name, cl.name), NULLIF(v.size, ''), NULLIF(v.colour, ''))::text AS name, COALESCE(p.slug, cl.slug, '')::text AS slug,
       j.joined_at, j.told_at
FROM commerce.list_joins j
LEFT JOIN catalog.variants v ON j.list_kind = 'variant' AND v.id = j.list_id
LEFT JOIN catalog.products p ON p.id = CASE j.list_kind WHEN 'product' THEN j.list_id WHEN 'variant' THEN v.product_id END
LEFT JOIN catalog.collections cl ON j.list_kind = 'collection' AND cl.id = j.list_id
WHERE j.customer_id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY j.joined_at DESC, j.id DESC;

-- name: PeopleVisits :many
-- The visits of one person: the ones they joined or signed in on, their first one, and every visit of a device they
-- allowed to be linked. Newest first.
SELECT v.id::text AS id, v.started_at, v.last_at, COALESCE(v.source, '')::text AS source, COALESCE(v.campaign, '')::text AS campaign,
       COALESCE(v.city, '')::text AS city, COALESCE(v.device, '')::text AS device, COALESCE(v.landing_path, '')::text AS landing_path,
       COALESCE(v.pages, 0)::int AS pages
FROM analytics.visits v
WHERE v.id IN (SELECT j.visit_id FROM commerce.list_joins j WHERE j.customer_id = sqlc.arg(id)::uuid AND j.visit_id IS NOT NULL)
   OR v.id = (SELECT c.first_visit_id FROM commerce.customers c WHERE c.id = sqlc.arg(id)::uuid)
   OR v.visitor_id IN (SELECT cv.visitor_id FROM commerce.customer_visitors cv WHERE cv.customer_id = sqlc.arg(id)::uuid)
   OR v.id IN (SELECT s.visit_id FROM commerce.sign_ins s WHERE s.customer_id = sqlc.arg(id)::uuid AND s.visit_id IS NOT NULL)
ORDER BY v.started_at DESC, v.id DESC
LIMIT 50;

-- name: PeopleByVisits :many
-- Which of these visits belong to a person (joined or signed in on, first visit or a linked device), for the link in
-- Visitors.
SELECT DISTINCT ON (v.id) v.id::text AS visit_id, c.id::text AS person_id
FROM analytics.visits v
JOIN commerce.customers c ON c.anonymised_at IS NULL AND (
     c.first_visit_id = v.id
  OR EXISTS (SELECT 1 FROM commerce.list_joins j WHERE j.customer_id = c.id AND j.visit_id = v.id)
  OR EXISTS (SELECT 1 FROM commerce.customer_visitors cv WHERE cv.customer_id = c.id AND cv.visitor_id = v.visitor_id)
  OR EXISTS (SELECT 1 FROM commerce.sign_ins s WHERE s.customer_id = c.id AND s.visit_id = v.id))
WHERE v.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY v.id, c.created_at;

-- name: PeopleLists :many
-- One row per product, collection or sold out size that has people on it.
WITH j AS (
  SELECT j.list_kind, j.list_id,
         count(*)::int AS people,
         -- Agreed to be told about this list: agreed in general, or a signed in shopper's yes to this list (S8b-3).
         count(*) FILTER (WHERE c.contact_ok OR j.told_ok)::int AS agreed,
         count(*) FILTER (WHERE j.joined_at >= sqlc.arg(today_from)::timestamptz)::int AS today,
         count(*) FILTER (WHERE j.joined_at >= sqlc.arg(week_from)::timestamptz)::int AS week,
         count(*) FILTER (WHERE j.told_at IS NULL)::int AS untold,
         CASE WHEN count(j.told_at) > 0 THEN max(j.told_at) END AS last_told_at
  FROM commerce.list_joins j
  JOIN commerce.customers c ON c.id = j.customer_id AND c.anonymised_at IS NULL
  GROUP BY j.list_kind, j.list_id
)
SELECT j.list_kind::text AS kind, j.list_id::text AS id, concat_ws(', ', COALESCE(p.name, cl.name), NULLIF(v.size, ''), NULLIF(v.colour, ''))::text AS name, COALESCE(p.slug, cl.slug, '')::text AS slug,
       j.people, j.agreed, j.today, j.week, j.untold, j.last_told_at AS last_told_at
FROM j
LEFT JOIN catalog.variants v ON j.list_kind = 'variant' AND v.id = j.list_id
LEFT JOIN catalog.products p ON p.id = CASE j.list_kind WHEN 'product' THEN j.list_id WHEN 'variant' THEN v.product_id END
LEFT JOIN catalog.collections cl ON j.list_kind = 'collection' AND cl.id = j.list_id
ORDER BY j.today DESC, j.week DESC, j.people DESC, 3;

-- name: ListsByPhone :many
-- G5: lists of a product or a sold out size that can be bought now (ready stock, or an open batch) and still hold people
-- who agreed to be told but left only a number, so no email reaches them. since is when it last came in, or when the
-- last of them joined if that is later. shortcut: collections have no single moment of coming in, so they are left out.
SELECT j.list_kind::text AS kind, j.list_id::text AS id, concat_ws(', ', p.name, NULLIF(v.size, ''), NULLIF(v.colour, ''))::text AS name,
       count(DISTINCT j.id)::int AS people, greatest(max(j.joined_at), max(came.at), max(b.opened_at))::timestamptz AS since
FROM commerce.list_joins j
JOIN commerce.customers c ON c.id = j.customer_id AND c.anonymised_at IS NULL
LEFT JOIN catalog.variants v ON j.list_kind = 'variant' AND v.id = j.list_id
JOIN catalog.products p ON p.id = CASE j.list_kind WHEN 'product' THEN j.list_id WHEN 'variant' THEN v.product_id END
LEFT JOIN catalog.batches b ON p.sell_state = 'preorder' AND b.product_id = p.id AND b.state = 'open'
LEFT JOIN LATERAL (
  SELECT max(m.created_at) AS at FROM catalog.stock_movements m JOIN catalog.variants mv ON mv.id = m.variant_id
  WHERE mv.product_id = p.id AND (v.id IS NULL OR mv.id = v.id) AND m.delta > 0
) came ON p.sell_state = 'ready'
WHERE j.told_at IS NULL AND c.email IS NULL AND c.phone IS NOT NULL AND (c.contact_ok OR j.told_ok)
  -- variants_v3 holds only sizes on sale of a live product.
  AND EXISTS (SELECT 1 FROM catalog_public.variants_v3 a WHERE a.product_id = p.id AND (v.id IS NULL OR a.id = v.id)
                AND ((p.sell_state = 'ready' AND a.available > 0) OR b.id IS NOT NULL))
GROUP BY j.list_kind, j.list_id, p.name, v.size, v.colour
ORDER BY since DESC, name
LIMIT 100;

-- name: PeopleListName :one
-- The name of a product, collection or size, whether it still has people on it or not. No row means it does not exist.
SELECT concat_ws(', ', COALESCE(p.name, cl.name), NULLIF(v.size, ''), NULLIF(v.colour, ''))::text AS name
FROM (SELECT 1) one
LEFT JOIN catalog.variants v ON sqlc.arg(kind)::text = 'variant' AND v.id = sqlc.arg(id)::uuid
LEFT JOIN catalog.products p ON p.id = CASE sqlc.arg(kind)::text WHEN 'product' THEN sqlc.arg(id)::uuid WHEN 'variant' THEN v.product_id END
LEFT JOIN catalog.collections cl ON sqlc.arg(kind)::text = 'collection' AND cl.id = sqlc.arg(id)::uuid
WHERE p.id IS NOT NULL OR cl.id IS NOT NULL;

-- name: PeopleListDays :many
-- Joins per IST day for one list.
SELECT (j.joined_at AT TIME ZONE 'Asia/Kolkata')::date AS day, count(*)::int AS joins
FROM commerce.list_joins j
WHERE j.list_kind = sqlc.arg(kind)::text AND j.list_id = sqlc.arg(id)::uuid
  AND j.joined_at >= sqlc.arg(from_at)::timestamptz AND j.joined_at < sqlc.arg(to_at)::timestamptz
GROUP BY 1
ORDER BY 1;

-- name: PeopleListExport :many
-- Only the people who agreed to be contacted, or said yes to being told about this list (S8b-3), oldest join first.
-- The id is for a campaign's import (15c); the download leaves it out.
SELECT c.id::text AS id, COALESCE(c.full_name, '')::text AS full_name, COALESCE(c.phone, '')::text AS phone,
       COALESCE(c.email::text, '')::text AS email, j.joined_at
FROM commerce.list_joins j
JOIN commerce.customers c ON c.id = j.customer_id AND c.anonymised_at IS NULL
WHERE j.list_kind = sqlc.arg(kind)::text AND j.list_id = sqlc.arg(id)::uuid AND (c.contact_ok OR j.told_ok)
ORDER BY j.joined_at, j.id;

-- name: PeopleMarkTold :execrows
-- joined_by, when given, keeps it to joins up to then: a journey marks only the people it read, not someone who
-- joined a moment later. Mark told on the screen gives none.
UPDATE commerce.list_joins SET told_at = sqlc.arg(at)::timestamptz
WHERE list_kind = sqlc.arg(kind)::text AND list_id = sqlc.arg(id)::uuid AND told_at IS NULL
  AND (sqlc.narg(joined_by)::timestamptz IS NULL OR joined_at <= sqlc.narg(joined_by)::timestamptz);

-- name: PeopleRemove :execrows
DELETE FROM commerce.customers WHERE id = sqlc.arg(id)::uuid;

-- name: PeopleRevealedSince :one
-- Whether this team member already opened this person's full contact since the given time. Served by
-- audit_log_entity_idx (entity, entity_id, created_at DESC), so it reads a handful of rows at most.
SELECT EXISTS (
  SELECT 1 FROM admin.audit_log
  WHERE entity = 'people' AND entity_id = sqlc.arg(person_id)::text AND created_at > sqlc.arg(since)::timestamptz
    AND action = 'people.revealed' AND actor_id = sqlc.arg(actor_id)::uuid
)::bool AS revealed;

-- name: PeopleDevices :many
-- The devices a person is signed in on now (S8b-4), newest use first. Never the token.
SELECT s.id::text AS id, s.device, s.created_at, s.last_seen_at
FROM commerce.shopper_sessions s
WHERE s.customer_id = sqlc.arg(id)::uuid AND s.idle_expires_at > now() AND s.absolute_expires_at > now()
ORDER BY s.last_seen_at DESC, s.id DESC
LIMIT 20;

-- name: PeopleBag :one
-- A person's account bag now (S8b-4): its pieces and their value at today's price, and when it last changed. No row
-- when the bag is empty, expired or missing.
SELECT COALESCE(sum(l.quantity), 0)::int AS pieces,
       COALESCE(sum(l.quantity::bigint * pv.price_paise), 0)::bigint AS value_paise,
       max(b.updated_at)::timestamptz AS updated_at
FROM commerce.bags b
JOIN commerce.bag_lines l ON l.bag_id = b.id
LEFT JOIN catalog_public.variants_v2 pv ON pv.id = l.variant_id
WHERE b.customer_id = sqlc.arg(id)::uuid AND b.expires_at > now()
HAVING count(l.id) > 0;

-- name: PeopleAccountCounts :one
-- The Accounts card (S8b-4): every account, and the ones made since the start of today in IST.
SELECT count(*)::int AS total,
       count(*) FILTER (WHERE c.signed_up_at >= sqlc.arg(today_from)::timestamptz)::int AS today
FROM commerce.customers c
WHERE c.signed_up_at IS NOT NULL AND c.anonymised_at IS NULL;

-- name: PeopleEndSessions :one
-- Signs a person out on every device through the store's guarded function (S8b-1). Returns how many sessions ended.
SELECT commerce.mc_end_shopper_sessions(sqlc.arg(id)::uuid)::int AS ended;

-- name: PeopleSetSignInBlocked :one
-- Blocks (also signing them out everywhere) or unblocks a person's sign in through the store's guarded function.
-- False when nothing changed.
SELECT commerce.mc_set_sign_in_blocked(sqlc.arg(id)::uuid, sqlc.arg(blocked)::bool)::bool AS changed;

-- name: PeopleBagLines :many
-- What is in a person's account bag now (S8b-4): each piece with its size, colour and today's price. A piece no
-- longer on the store has no price.
SELECT COALESCE(p.name, 'A piece no longer on the store')::text AS name, COALESCE(cv.size, '')::text AS size,
       COALESCE(cv.colour, '')::text AS colour, l.quantity, pv.price_paise
FROM commerce.bags b
JOIN commerce.bag_lines l ON l.bag_id = b.id
LEFT JOIN catalog.variants cv ON cv.id = l.variant_id
LEFT JOIN catalog.products p ON p.id = cv.product_id
LEFT JOIN catalog_public.variants_v2 pv ON pv.id = l.variant_id
WHERE b.customer_id = sqlc.arg(id)::uuid AND b.expires_at > now()
ORDER BY l.added_at, l.id
LIMIT 20;

-- name: PeopleActivity :one
-- How active a person is on the store, over the same visits PeopleVisits shows (joined or signed in on, first visit,
-- a device they allowed to be linked): how many visits, the last time they were there, pages seen.
WITH mine AS (
  SELECT v.id, v.last_at, v.pages
  FROM analytics.visits v
  WHERE v.id IN (SELECT j.visit_id FROM commerce.list_joins j WHERE j.customer_id = sqlc.arg(id)::uuid AND j.visit_id IS NOT NULL)
     OR v.id = (SELECT c.first_visit_id FROM commerce.customers c WHERE c.id = sqlc.arg(id)::uuid)
     OR v.visitor_id IN (SELECT cv.visitor_id FROM commerce.customer_visitors cv WHERE cv.customer_id = sqlc.arg(id)::uuid)
     OR v.id IN (SELECT s.visit_id FROM commerce.sign_ins s WHERE s.customer_id = sqlc.arg(id)::uuid AND s.visit_id IS NOT NULL)
)
SELECT count(*)::int AS visits, max(last_at) AS last_seen_at, COALESCE(sum(pages), 0)::int AS pages
FROM mine;

-- name: PeopleProductsViewed :many
-- The products a person looked at most, over the same visits: how many of their visits opened each one.
WITH mine AS (
  SELECT v.id
  FROM analytics.visits v
  WHERE v.id IN (SELECT j.visit_id FROM commerce.list_joins j WHERE j.customer_id = sqlc.arg(id)::uuid AND j.visit_id IS NOT NULL)
     OR v.id = (SELECT c.first_visit_id FROM commerce.customers c WHERE c.id = sqlc.arg(id)::uuid)
     OR v.visitor_id IN (SELECT cv.visitor_id FROM commerce.customer_visitors cv WHERE cv.customer_id = sqlc.arg(id)::uuid)
     OR v.id IN (SELECT s.visit_id FROM commerce.sign_ins s WHERE s.customer_id = sqlc.arg(id)::uuid AND s.visit_id IS NOT NULL)
)
SELECT p.name::text AS name, p.slug::text AS slug, count(DISTINCT e.visit_id)::int AS visits, max(e.occurred_at)::timestamptz AS last_at
FROM analytics.events e
JOIN mine m ON m.id = e.visit_id
JOIN catalog.products p ON p.slug = e.props->>'slug'
WHERE e.name = 'product_view'
GROUP BY p.name, p.slug
ORDER BY visits DESC, last_at DESC
LIMIT 5;

-- The Every new batch list (S6j): people who said yes to every new batch themselves, through a signup section
-- (signup_page) or by turning batch emails on in their account (contact_ok_at is set only by that choice). A guest
-- who joined one product's list, even one who later made an account, agreed to that piece only, so is not here.
-- The day is when they signed up or turned it on.

-- name: PeopleBatchCounts :one
SELECT count(*)::int AS people,
       count(*) FILTER (WHERE COALESCE(c.signup_at, c.contact_ok_at, c.created_at) >= sqlc.arg(today_from)::timestamptz)::int AS today,
       count(*) FILTER (WHERE COALESCE(c.signup_at, c.contact_ok_at, c.created_at) >= sqlc.arg(week_from)::timestamptz)::int AS week
FROM commerce.customers c
WHERE c.anonymised_at IS NULL AND c.contact_ok AND (c.signup_page IS NOT NULL OR (c.signed_up_at IS NOT NULL AND c.contact_ok_at IS NOT NULL));

-- name: PeopleBatchDays :many
SELECT (COALESCE(c.signup_at, c.contact_ok_at, c.created_at) AT TIME ZONE 'Asia/Kolkata')::date AS day, count(*)::int AS joins
FROM commerce.customers c
WHERE c.anonymised_at IS NULL AND c.contact_ok AND (c.signup_page IS NOT NULL OR (c.signed_up_at IS NOT NULL AND c.contact_ok_at IS NOT NULL))
  AND COALESCE(c.signup_at, c.contact_ok_at, c.created_at) >= sqlc.arg(from_at)::timestamptz
  AND COALESCE(c.signup_at, c.contact_ok_at, c.created_at) < sqlc.arg(to_at)::timestamptz
GROUP BY 1
ORDER BY 1;

-- name: PeopleBatchExport :many
-- The id is for a campaign's import (15c); the download leaves it out.
SELECT c.id::text AS id, COALESCE(c.full_name, '')::text AS full_name, COALESCE(c.phone, '')::text AS phone,
       COALESCE(c.email::text, '')::text AS email, COALESCE(c.signup_at, c.contact_ok_at, c.created_at)::timestamptz AS joined_at
FROM commerce.customers c
WHERE c.anonymised_at IS NULL AND c.contact_ok AND (c.signup_page IS NOT NULL OR (c.signed_up_at IS NOT NULL AND c.contact_ok_at IS NOT NULL))
ORDER BY 5, c.id;

-- name: PeopleOrders :many
-- A person's paid orders (S9a-4e), newest first: on their account, or a guest order with the same email. The count
-- and the total come from PeopleOrderTotals; this is only the last ten to open.
SELECT o.id::text AS id, o.number, o.status, o.is_test, o.total_paise, o.paid_at,
       -- A return or exchange in progress on it (5b2), empty when none; whether a piece changes size.
       COALESCE((SELECT rr.state FROM commerce.return_requests rr WHERE rr.order_id = o.id AND rr.closed_at IS NULL LIMIT 1), '')::text AS return_state,
       EXISTS (SELECT 1 FROM commerce.return_requests rr WHERE rr.order_id = o.id AND rr.closed_at IS NULL AND rr.exchange_order_id IS NOT NULL)::bool AS return_exchange
FROM commerce.orders o
JOIN commerce.customers c ON c.id = sqlc.arg(id)::uuid
WHERE o.paid_at IS NOT NULL
  AND (o.customer_id = c.id OR (o.customer_id IS NULL AND c.email IS NOT NULL AND o.email = c.email))
ORDER BY o.paid_at DESC, o.id DESC
LIMIT 10;

-- name: PeopleOrderTotals :one
-- How many real orders a person paid for, and what they spent: paid totals less money refunded. Test orders never
-- count, nor cancelled or refunded ones (a cancelled order whose refund is still on its way is not spend).
SELECT count(*)::int AS orders,
       COALESCE(sum(o.total_paise - COALESCE((SELECT sum(r.amount_paise) FROM commerce.refunds r WHERE r.order_id = o.id AND r.status = 'processed'), 0)), 0)::bigint AS spent_paise
FROM commerce.orders o
JOIN commerce.customers c ON c.id = sqlc.arg(id)::uuid
WHERE o.paid_at IS NOT NULL AND NOT o.is_test AND o.status NOT IN ('cancelled', 'refunded')
  AND (o.customer_id = c.id OR (o.customer_id IS NULL AND c.email IS NOT NULL AND o.email = c.email));

-- name: PeopleMerge :one
-- Phase 6b: merges a record without an account into an account, in the store's own function (it checks both, moves
-- the lists, visitor links and choices, then removes the merged record). Its answer as JSON: result and counts.
SELECT row_to_json(commerce.mc_merge_people(sqlc.arg(from_id)::uuid, sqlc.arg(into_id)::uuid))::text AS merged;

-- name: PeopleTickets :many
-- Phase 6c: a person's complaints (Help with an order), newest first, on the orders that are theirs as on Orders: on
-- their account, or a guest order with the same email; and the questions asked from the contact page with their email
-- (no order). Only for a role that may look at complaints.
SELECT t.id::text AS id, t.number, t.topic, t.state, t.opened_at, COALESCE(o.number, '')::text AS order_number
FROM commerce.order_tickets t
LEFT JOIN commerce.orders o ON o.id = t.order_id
JOIN commerce.customers c ON c.id = sqlc.arg(id)::uuid
WHERE o.customer_id = c.id OR (o.customer_id IS NULL AND c.email IS NOT NULL AND o.email = c.email)
   OR (t.order_id IS NULL AND c.email = (to_jsonb(t)->>'email')::public.citext)
ORDER BY t.opened_at DESC, t.id DESC
LIMIT 20;
