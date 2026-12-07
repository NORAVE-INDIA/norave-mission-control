-- name: InsertAuditLog :exec
INSERT INTO admin.audit_log (actor_id, actor_label, action, entity, entity_id, before, after, ip, request_id, via)
VALUES (
  sqlc.narg(actor_id), sqlc.arg(actor_label), sqlc.arg(action), sqlc.arg(entity),
  NULLIF(sqlc.arg(entity_id)::text, ''), sqlc.narg(before), sqlc.narg(after),
  NULLIF(sqlc.arg(ip)::text, '')::inet, NULLIF(sqlc.arg(request_id)::text, ''), NULLIF(sqlc.arg(via)::text, '')
);

-- name: ListAuditLog :many
SELECT id, created_at, actor_label, action, entity, COALESCE(entity_id, '')::text AS entity_id,
       before, after, COALESCE(host(ip), '')::text AS ip, COALESCE(via, '')::text AS via
FROM admin.audit_log
WHERE (sqlc.narg(actor_id)::uuid IS NULL OR actor_id = sqlc.narg(actor_id)::uuid)
  AND (sqlc.narg(actor_label)::text IS NULL OR actor_label ILIKE '%' || sqlc.narg(actor_label)::text || '%')
  AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action)::text)
  AND (sqlc.narg(entity)::text IS NULL OR entity = sqlc.narg(entity)::text)
  AND (sqlc.narg(from_at)::timestamptz IS NULL OR created_at >= sqlc.narg(from_at)::timestamptz)
  AND (sqlc.narg(to_at)::timestamptz IS NULL OR created_at < sqlc.narg(to_at)::timestamptz)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: CountAuditLog :one
SELECT count(*) FROM admin.audit_log
WHERE (sqlc.narg(actor_id)::uuid IS NULL OR actor_id = sqlc.narg(actor_id)::uuid)
  AND (sqlc.narg(actor_label)::text IS NULL OR actor_label ILIKE '%' || sqlc.narg(actor_label)::text || '%')
  AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action)::text)
  AND (sqlc.narg(entity)::text IS NULL OR entity = sqlc.narg(entity)::text)
  AND (sqlc.narg(from_at)::timestamptz IS NULL OR created_at >= sqlc.narg(from_at)::timestamptz)
  AND (sqlc.narg(to_at)::timestamptz IS NULL OR created_at < sqlc.narg(to_at)::timestamptz);

-- name: CountAuditActionSince :one
SELECT count(*) FROM admin.audit_log
WHERE actor_id = sqlc.arg(actor_id)::uuid AND action = sqlc.arg(action)::text AND created_at > sqlc.arg(since)::timestamptz;
