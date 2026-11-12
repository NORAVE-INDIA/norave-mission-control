-- name: CountOrphanOrderLines :one
-- Order lines whose variant no longer exists in the catalog.
SELECT count(*) FROM commerce.order_lines ol
WHERE NOT EXISTS (SELECT 1 FROM catalog.variants v WHERE v.id = ol.variant_id);

-- name: SampleOrphanOrderLines :many
SELECT COALESCE(ol.id::text, '')::text AS id FROM commerce.order_lines ol
WHERE NOT EXISTS (SELECT 1 FROM catalog.variants v WHERE v.id = ol.variant_id)
ORDER BY ol.created_at
LIMIT 5;

-- name: CountOrphanReservations :one
-- Reservations older than an hour that still hold or took stock (committed,
-- or active and unexpired) but whose order does not exist in commerce. Lapsed
-- or released holds take no stock, so a checkout that never became an order
-- is not counted.
SELECT count(*) FROM catalog.stock_reservations r
WHERE r.created_at < now() - interval '1 hour'
  AND (r.status = 'committed' OR (r.status = 'active' AND r.expires_at > now()))
  AND NOT EXISTS (SELECT 1 FROM commerce.orders o WHERE o.id = r.order_id);

-- name: SampleOrphanReservations :many
SELECT COALESCE(r.id::text, '')::text AS id FROM catalog.stock_reservations r
WHERE r.created_at < now() - interval '1 hour'
  AND (r.status = 'committed' OR (r.status = 'active' AND r.expires_at > now()))
  AND NOT EXISTS (SELECT 1 FROM commerce.orders o WHERE o.id = r.order_id)
ORDER BY r.created_at
LIMIT 5;
