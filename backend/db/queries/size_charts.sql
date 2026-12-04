-- Size charts (Phase 4, step 4a): built once, linked to many products, live when saved.

-- name: ListSizeCharts :many
-- Every chart, with how many products link to it (live or not) and how many of them are live.
SELECT c.*, count(p.id)::int AS products, count(p.id) FILTER (WHERE p.status = 'active')::int AS live_products
FROM catalog.size_charts c
LEFT JOIN catalog.products p ON p.size_chart_id = c.id AND p.deleted_at IS NULL
GROUP BY c.id
ORDER BY lower(c.name);

-- name: GetSizeChart :one
SELECT * FROM catalog.size_charts WHERE id = $1;

-- name: LockSizeChart :one
SELECT * FROM catalog.size_charts WHERE id = $1 FOR UPDATE;

-- name: ShareSizeChart :one
-- A product that picks a chart holds it, so a delete running at the same time waits.
SELECT id FROM catalog.size_charts WHERE id = $1 FOR SHARE;

-- name: InsertSizeChart :one
INSERT INTO catalog.size_charts (name, kind, columns, rows, note, created_by_name, updated_by_name)
VALUES (sqlc.arg(name), sqlc.arg(kind), sqlc.arg(columns)::jsonb, sqlc.arg(rows)::jsonb, sqlc.arg(note), sqlc.arg(by_name), sqlc.arg(by_name))
RETURNING *;

-- name: UpdateSizeChart :one
-- Saves only over the version the editor read, so two people never overwrite each other unseen.
UPDATE catalog.size_charts SET name = sqlc.arg(name), kind = sqlc.arg(kind), columns = sqlc.arg(columns)::jsonb,
  rows = sqlc.arg(rows)::jsonb, note = sqlc.arg(note), updated_by_name = sqlc.arg(by_name), version = version + 1
WHERE id = sqlc.arg(id) AND version = sqlc.arg(version)
RETURNING *;

-- name: DeleteSizeChart :exec
DELETE FROM catalog.size_charts WHERE id = $1;

-- name: SizeChartNameTaken :one
SELECT EXISTS (SELECT 1 FROM catalog.size_charts WHERE lower(name) = lower(sqlc.arg(name)) AND id <> sqlc.arg(id)::uuid)::bool;

-- name: SizeChartUsers :many
-- The products that would lose this chart: linked now (in the trash too), or in an unpublished draft.
SELECT p.id, p.name, p.status FROM catalog.products p WHERE p.size_chart_id = sqlc.arg(id)
UNION
SELECT p.id, p.name, p.status FROM catalog.entity_drafts d JOIN catalog.products p ON p.id = d.entity_id
WHERE d.entity = 'product' AND d.payload->>'size_chart_id' = sqlc.arg(id)::text
ORDER BY name;

-- name: LiveProductsWithSizeChart :many
-- The live products showing this chart, whose store pages a change refreshes.
SELECT id FROM catalog.products WHERE size_chart_id = $1 AND status = 'active' AND deleted_at IS NULL ORDER BY id;

-- name: CountProductsWithSizeChart :one
-- How many products link to this chart, live or not, as the list counts them: a saved chart answers with it.
SELECT count(*)::int FROM catalog.products WHERE size_chart_id = $1 AND deleted_at IS NULL;
