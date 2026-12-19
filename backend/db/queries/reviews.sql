-- Reviews (Phase 8b): the store keeps them (commerce.reviews, 8a); Mission Control reads them here and decides through
-- the store's signed call. Plan: norave-workspace/08-strategy/tech/PHASE-8-REVIEWS-PLAN.md.

-- name: ReviewsList :many
-- One tab of the Reviews page, narrowed to a product, an order or a person when the page is opened from one: waiting
-- reviews oldest first (the queue), the rest newest first. went_back is a piece whose order is no longer delivered or
-- that is in a return not refused or called off: the store never shows its review. verified is a buyer's review, written
-- from an order; one written from the piece's page by someone who did not buy it (store 00053) has no order, so its
-- number, size and photo are empty and its name is the piece's.
SELECT r.id, r.stars, r.body, r.fit, r.state, r.hide_reason, r.photos_shown, r.reply, r.written_at, r.updated_at, r.decided_at,
       r.decided_by, r.product_id, r.order_id, r.customer_id, o.number, o.is_test,
       split_part(btrim(coalesce(c.full_name, '')), ' ', 1)::text AS first_name,
       coalesce(l.product_name, pr.name, '')::text AS product_name, l.size, l.colour, l.image_key,
       (SELECT count(*) FROM commerce.review_photos p WHERE p.review_id = r.id)::integer AS photos,
       (r.order_line_id IS NOT NULL)::boolean AS verified,
       (r.order_line_id IS NOT NULL AND (o.status <> 'delivered' OR commerce.line_went_back(r.order_line_id)))::boolean AS went_back
FROM commerce.reviews r
LEFT JOIN commerce.orders o ON o.id = r.order_id
LEFT JOIN commerce.order_lines l ON l.id = r.order_line_id
LEFT JOIN catalog.products pr ON pr.id = r.product_id
LEFT JOIN commerce.customers c ON c.id = r.customer_id
WHERE (sqlc.arg(state)::text = '' OR r.state = sqlc.arg(state)::text)
  AND (sqlc.narg(product_id)::uuid IS NULL OR r.product_id = sqlc.narg(product_id)::uuid)
  AND (sqlc.narg(order_id)::uuid IS NULL OR r.order_id = sqlc.narg(order_id)::uuid)
  AND (sqlc.narg(customer_id)::uuid IS NULL OR r.customer_id = sqlc.narg(customer_id)::uuid)
ORDER BY CASE WHEN r.state = 'waiting' THEN r.updated_at END ASC, r.updated_at DESC, r.id
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: ReviewCounts :one
-- How many reviews each tab holds, with the same narrowing as the list.
SELECT count(*) FILTER (WHERE r.state = 'waiting')::integer AS waiting,
       count(*) FILTER (WHERE r.state = 'shown')::integer AS shown,
       count(*) FILTER (WHERE r.state = 'hidden')::integer AS hidden,
       count(*)::integer AS total
FROM commerce.reviews r
WHERE (sqlc.narg(product_id)::uuid IS NULL OR r.product_id = sqlc.narg(product_id)::uuid)
  AND (sqlc.narg(order_id)::uuid IS NULL OR r.order_id = sqlc.narg(order_id)::uuid)
  AND (sqlc.narg(customer_id)::uuid IS NULL OR r.customer_id = sqlc.narg(customer_id)::uuid);

-- name: ReviewForDecision :one
-- One review as the team decides on it: the version it read is checked again by the store; the rest names it in the
-- audit log.
SELECT r.id, r.state, r.hide_reason, r.photos_shown, r.reply, r.updated_at, r.stars, o.number,
       coalesce(l.product_name, pr.name, '')::text AS product_name
FROM commerce.reviews r
LEFT JOIN commerce.orders o ON o.id = r.order_id
LEFT JOIN commerce.order_lines l ON l.id = r.order_line_id
LEFT JOIN catalog.products pr ON pr.id = r.product_id
WHERE r.id = sqlc.arg(id)::uuid;

-- name: ReviewPhoto :one
-- One of a review's photos, by its place (1 to 3).
SELECT image FROM commerce.review_photos WHERE review_id = sqlc.arg(review_id)::uuid AND position = sqlc.arg(position)::smallint;
