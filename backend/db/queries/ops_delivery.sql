-- Delivery settings (S9c).

-- name: LockDeliverySettings :exec
-- Serialises saves, so two people saving at once get versions in order.
SELECT pg_advisory_xact_lock(hashtext('ops.delivery_settings'));

-- name: CurrentDeliverySettings :one
SELECT id, version, ready_min_days, ready_max_days, road_days, courier_min_days, courier_max_days, couriers, created_by_name, created_at
  FROM ops.delivery_settings
 ORDER BY version DESC
 LIMIT 1;

-- name: InsertDeliverySettings :one
INSERT INTO ops.delivery_settings (version, ready_min_days, ready_max_days, road_days, courier_min_days, courier_max_days, couriers, created_by, created_by_name)
VALUES ((SELECT coalesce(max(version), 0) + 1 FROM ops.delivery_settings),
        sqlc.arg(ready_min_days), sqlc.arg(ready_max_days), sqlc.arg(road_days), sqlc.arg(courier_min_days), sqlc.arg(courier_max_days),
        sqlc.arg(couriers), sqlc.narg(created_by), sqlc.arg(created_by_name))
RETURNING id, version;

-- name: ListDeliveryVersions :many
-- The latest versions, newest first, for the history under the form.
SELECT version, ready_min_days, ready_max_days, road_days, courier_min_days, courier_max_days, jsonb_array_length(couriers)::int AS couriers, created_by_name, created_at
  FROM ops.delivery_settings
 ORDER BY version DESC
 LIMIT 20;
