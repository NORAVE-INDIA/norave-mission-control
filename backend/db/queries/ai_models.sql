-- name: ListAIModels :many
SELECT m.purpose, m.model, m.updated_at, coalesce(s.full_name, '')::text AS updated_by_name
  FROM admin.ai_models m LEFT JOIN admin.staff_users s ON s.id = m.updated_by;

-- name: GetAIModel :one
SELECT model FROM admin.ai_models WHERE purpose = $1;

-- name: SaveAIModel :exec
INSERT INTO admin.ai_models (purpose, model, updated_by) VALUES (sqlc.arg(purpose), sqlc.arg(model), sqlc.narg(updated_by)::uuid)
ON CONFLICT (purpose) DO UPDATE SET model = EXCLUDED.model, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: ResetAIModel :exec
DELETE FROM admin.ai_models WHERE purpose = $1;
