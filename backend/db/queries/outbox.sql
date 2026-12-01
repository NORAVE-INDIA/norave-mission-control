-- Outbox (S5b): calls to tell the store about a change, written in the same transaction as the change.

-- name: InsertOutbox :one
-- A repeated dedupe_key inserts nothing (no row comes back).
INSERT INTO ops.outbox (target, event, entity, entity_id, entity_version, tags, dedupe_key, created_by)
VALUES ('store_api', sqlc.arg(event), sqlc.arg(entity), sqlc.arg(entity_id), sqlc.narg(entity_version), sqlc.arg(tags)::text[],
        sqlc.narg(dedupe_key), sqlc.narg(created_by))
ON CONFLICT (dedupe_key) WHERE dedupe_key IS NOT NULL DO NOTHING
RETURNING id;

-- name: ClaimOutboxDue :many
-- Up to the limit of pending rows that are due and not leased, leased for 5 minutes (a batch of 50 at 5 seconds each). SKIP LOCKED means two
-- dispatchers never take the same row.
UPDATE ops.outbox SET locked_until = now() + interval '5 minutes'
WHERE id IN (
  SELECT o.id FROM ops.outbox o
  WHERE o.status = 'pending' AND o.next_attempt_at <= now() AND (o.locked_until IS NULL OR o.locked_until < now())
  ORDER BY o.next_attempt_at, o.id
  LIMIT sqlc.arg(max_rows)
  FOR UPDATE SKIP LOCKED)
RETURNING *;

-- name: ClaimOutboxIDs :many
-- The same lease for the rows a request has just written.
UPDATE ops.outbox SET locked_until = now() + interval '5 minutes'
WHERE id IN (
  SELECT o.id FROM ops.outbox o
  WHERE o.id = ANY(sqlc.arg(ids)::uuid[]) AND o.status = 'pending' AND o.next_attempt_at <= now()
    AND (o.locked_until IS NULL OR o.locked_until < now())
  ORDER BY o.id
  FOR UPDATE SKIP LOCKED)
RETURNING *;

-- name: MarkOutboxSent :exec
UPDATE ops.outbox SET status = 'sent', attempts = attempts + 1, sent_at = now(), last_status = sqlc.narg(last_status),
  last_error = NULL, locked_until = NULL
WHERE id = sqlc.arg(id) AND status = 'pending';

-- name: MarkOutboxRetry :exec
UPDATE ops.outbox SET attempts = attempts + 1, next_attempt_at = sqlc.arg(next_attempt_at), last_status = sqlc.narg(last_status),
  last_error = sqlc.narg(last_error), locked_until = NULL
WHERE id = sqlc.arg(id) AND status = 'pending';

-- name: MarkOutboxDead :exec
UPDATE ops.outbox SET status = 'dead', attempts = attempts + 1, dead_at = now(), last_status = sqlc.narg(last_status),
  last_error = sqlc.narg(last_error), locked_until = NULL
WHERE id = sqlc.arg(id) AND status = 'pending';

-- name: ReleaseOutbox :exec
-- Gives a claimed row back without counting an attempt (the caller ran out of time before sending it).
UPDATE ops.outbox SET locked_until = NULL WHERE id = sqlc.arg(id) AND status = 'pending';

-- name: OutboxSummary :one
SELECT count(*) FILTER (WHERE status = 'pending')::int AS pending,
       count(*) FILTER (WHERE status = 'dead')::int AS dead,
       count(*) FILTER (WHERE status = 'pending' AND attempts >= 3)::int AS struggling,
       min(created_at) FILTER (WHERE status = 'pending') AS oldest_pending_at
FROM ops.outbox WHERE status IN ('pending', 'dead');

-- name: ListOutbox :many
-- One page, newest first. about names what the change is about: the product, collection or order, or the site.
SELECT o.id, o.event, o.entity, o.entity_id, o.status, o.attempts, o.last_status, o.last_error, o.created_at, o.next_attempt_at,
       o.sent_at, o.dead_at,
       (CASE o.entity
          WHEN 'product' THEN COALESCE((SELECT p.name FROM catalog.products p WHERE p.id = o.entity_id::uuid), 'A product')
          WHEN 'collection' THEN COALESCE((SELECT c.name FROM catalog.collections c WHERE c.id = o.entity_id::uuid), 'A collection')
          WHEN 'order' THEN COALESCE((SELECT r.number FROM commerce.orders r WHERE r.id = o.entity_id::uuid), 'An order')
          WHEN 'trending' THEN 'Trending rail'
          WHEN 'store' THEN 'Store hourly clean up'
          ELSE 'Site' END)::text AS about,
       count(*) OVER ()::bigint AS total_rows
FROM ops.outbox o
WHERE (sqlc.arg(status)::text = 'all' OR o.status = sqlc.arg(status)::text)
ORDER BY o.created_at DESC, o.id DESC
LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(page_offset);

-- name: RetryOutboxRow :execrows
UPDATE ops.outbox SET status = 'pending', attempts = 0, next_attempt_at = now(), dead_at = NULL, locked_until = NULL
WHERE id = sqlc.arg(id) AND status = 'dead';

-- name: RetryAllDeadOutbox :execrows
UPDATE ops.outbox SET status = 'pending', attempts = 0, next_attempt_at = now(), dead_at = NULL, locked_until = NULL
WHERE status = 'dead';

-- name: DismissOutboxRow :execrows
UPDATE ops.outbox SET status = 'dismissed', dismissed_at = now(), locked_until = NULL
WHERE id = sqlc.arg(id) AND status = 'dead';

-- name: DismissAllDeadOutbox :execrows
UPDATE ops.outbox SET status = 'dismissed', dismissed_at = now(), locked_until = NULL
WHERE status = 'dead';

-- name: PurgeSentOutbox :one
SELECT ops.outbox_purge(sqlc.arg(older_than)::interval)::int;
