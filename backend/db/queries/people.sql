-- People and Lists (S7e). The store writes commerce.customers and commerce.list_joins; Mission Control reads them,
-- marks a list as told (told_at only) and removes a person on request. The one tap tokens are never read here.

-- name: PeopleList :many
-- One page of people who joined a list. Filters are optional (NULL means all). q matches an email or number.
SELECT c.id::text AS id, COALESCE(c.phone, '')::text AS phone, COALESCE(c.email::text, '')::text AS email,
       c.contact_ok::boolean AS contact_ok, c.created_at,
       COALESCE(v.source, '')::text AS source, COALESCE(v.campaign, '')::text AS campaign, COALESCE(v.city, '')::text AS city,
       count(*) OVER ()::bigint AS total_rows
FROM commerce.customers c
LEFT JOIN analytics.visits v ON v.id = c.first_visit_id
WHERE c.anonymised_at IS NULL
  AND EXISTS (
    SELECT 1 FROM commerce.list_joins j
    WHERE j.customer_id = c.id
      AND (sqlc.narg(list_kind)::text IS NULL OR (j.list_kind = sqlc.narg(list_kind)::text AND j.list_id = sqlc.narg(list_id)::uuid))
      AND (sqlc.narg(from_at)::timestamptz IS NULL OR j.joined_at >= sqlc.narg(from_at)::timestamptz)
      AND (sqlc.narg(to_at)::timestamptz IS NULL OR j.joined_at < sqlc.narg(to_at)::timestamptz))
  AND (sqlc.narg(q)::text IS NULL OR c.email::text ILIKE '%' || sqlc.narg(q)::text || '%'
       OR (sqlc.narg(digits)::text IS NOT NULL AND c.phone LIKE '%' || sqlc.narg(digits)::text || '%'))
ORDER BY c.created_at DESC, c.id DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: PeopleGet :one
SELECT c.id::text AS id, COALESCE(c.phone, '')::text AS phone, COALESCE(c.email::text, '')::text AS email,
       c.contact_ok::boolean AS contact_ok, c.created_at,
       COALESCE(v.source, '')::text AS source, COALESCE(v.campaign, '')::text AS campaign, COALESCE(v.city, '')::text AS city
FROM commerce.customers c
LEFT JOIN analytics.visits v ON v.id = c.first_visit_id
WHERE c.id = sqlc.arg(id)::uuid AND c.anonymised_at IS NULL;

-- name: PeopleJoins :many
-- The lists of some people, newest first, with the name and address word of the product or collection.
SELECT j.customer_id::text AS customer_id, j.list_kind::text AS list_kind, j.list_id::text AS list_id,
       COALESCE(p.name, cl.name, '')::text AS name, COALESCE(p.slug, cl.slug, '')::text AS slug,
       j.joined_at, j.told_at
FROM commerce.list_joins j
LEFT JOIN catalog.products p ON j.list_kind = 'product' AND p.id = j.list_id
LEFT JOIN catalog.collections cl ON j.list_kind = 'collection' AND cl.id = j.list_id
WHERE j.customer_id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY j.joined_at DESC, j.id DESC;

-- name: PeopleVisits :many
-- The visits of one person: the ones they joined on, their first one, and every visit of a device they allowed to
-- be linked. Newest first.
SELECT v.id::text AS id, v.started_at, v.last_at, COALESCE(v.source, '')::text AS source, COALESCE(v.campaign, '')::text AS campaign,
       COALESCE(v.city, '')::text AS city, COALESCE(v.device, '')::text AS device, COALESCE(v.landing_path, '')::text AS landing_path,
       COALESCE(v.pages, 0)::int AS pages
FROM analytics.visits v
WHERE v.id IN (SELECT j.visit_id FROM commerce.list_joins j WHERE j.customer_id = sqlc.arg(id)::uuid AND j.visit_id IS NOT NULL)
   OR v.id = (SELECT c.first_visit_id FROM commerce.customers c WHERE c.id = sqlc.arg(id)::uuid)
   OR v.visitor_id IN (SELECT cv.visitor_id FROM commerce.customer_visitors cv WHERE cv.customer_id = sqlc.arg(id)::uuid)
ORDER BY v.started_at DESC, v.id DESC
LIMIT 50;

-- name: PeopleByVisits :many
-- Which of these visits belong to a person (joined on, first visit or a linked device), for the link in Visitors.
SELECT DISTINCT ON (v.id) v.id::text AS visit_id, c.id::text AS person_id
FROM analytics.visits v
JOIN commerce.customers c ON c.anonymised_at IS NULL AND (
     c.first_visit_id = v.id
  OR EXISTS (SELECT 1 FROM commerce.list_joins j WHERE j.customer_id = c.id AND j.visit_id = v.id)
  OR EXISTS (SELECT 1 FROM commerce.customer_visitors cv WHERE cv.customer_id = c.id AND cv.visitor_id = v.visitor_id))
WHERE v.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY v.id, c.created_at;

-- name: PeopleLists :many
-- One row per product or collection that has people on it.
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
SELECT j.list_kind::text AS kind, j.list_id::text AS id, COALESCE(p.name, cl.name, '')::text AS name, COALESCE(p.slug, cl.slug, '')::text AS slug,
       j.people, j.agreed, j.today, j.week, j.untold, j.last_told_at AS last_told_at
FROM j
LEFT JOIN catalog.products p ON j.list_kind = 'product' AND p.id = j.list_id
LEFT JOIN catalog.collections cl ON j.list_kind = 'collection' AND cl.id = j.list_id
ORDER BY j.today DESC, j.week DESC, j.people DESC, 3;

-- name: PeopleListName :one
-- The name of a product or collection, whether it still has people on it or not. No row means it does not exist.
SELECT COALESCE(p.name, cl.name)::text AS name
FROM (SELECT 1) one
LEFT JOIN catalog.products p ON sqlc.arg(kind)::text = 'product' AND p.id = sqlc.arg(id)::uuid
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
SELECT COALESCE(c.phone, '')::text AS phone, COALESCE(c.email::text, '')::text AS email, j.joined_at
FROM commerce.list_joins j
JOIN commerce.customers c ON c.id = j.customer_id AND c.anonymised_at IS NULL
WHERE j.list_kind = sqlc.arg(kind)::text AND j.list_id = sqlc.arg(id)::uuid AND (c.contact_ok OR j.told_ok)
ORDER BY j.joined_at, j.id;

-- name: PeopleMarkTold :execrows
UPDATE commerce.list_joins SET told_at = sqlc.arg(at)::timestamptz
WHERE list_kind = sqlc.arg(kind)::text AND list_id = sqlc.arg(id)::uuid AND told_at IS NULL;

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
