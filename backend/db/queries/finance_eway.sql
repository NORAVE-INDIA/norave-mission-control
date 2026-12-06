-- E-way bills (Phase 13, step 13e).

-- name: GetEwaySettings :one
SELECT between_paise, within_paise, version, updated_by_name, updated_at FROM finance.eway_settings WHERE id = 1;

-- name: SaveEwaySettings :execrows
-- Saved over the version the person saw, so two people never overwrite each other unseen.
UPDATE finance.eway_settings
SET between_paise = sqlc.arg(between_paise), within_paise = sqlc.arg(within_paise), version = version + 1,
    updated_by_name = sqlc.arg(updated_by_name), updated_at = now()
WHERE id = 1 AND version = sqlc.arg(version);

-- name: GetOrderEway :one
SELECT number, entered_by_name, entered_at FROM ops.order_eway WHERE order_id = sqlc.arg(order_id)::uuid;

-- name: SetOrderEway :exec
INSERT INTO ops.order_eway (order_id, number, entered_by_name) VALUES (sqlc.arg(order_id)::uuid, sqlc.arg(number), sqlc.arg(entered_by_name))
ON CONFLICT (order_id) DO UPDATE SET number = EXCLUDED.number, entered_by_name = EXCLUDED.entered_by_name, entered_at = now();
