-- name: ServiceFacts :one
-- What System's Services card reads (Phase 13a2): facts already kept, so a visit calls no outside service. The last
-- change the store took, how many changes the store did not answer and are being tried again, and Razorpay's last
-- good read, last try and problem.
SELECT so.sent_at AS store_sent_at, sr.retrying AS store_retrying,
  s.last_ok_at AS razorpay_ok_at, s.last_try_at AS razorpay_try_at, s.last_problem AS razorpay_problem
FROM finance.razorpay_sync s
LEFT JOIN LATERAL (SELECT o.sent_at FROM ops.outbox o WHERE o.status = 'sent' ORDER BY o.sent_at DESC NULLS LAST LIMIT 1) so ON true
CROSS JOIN LATERAL (SELECT count(*)::int AS retrying FROM ops.outbox o WHERE o.status = 'pending' AND o.attempts > 0) sr;

-- name: SavedIntegrations :many
-- Which integrations have settings saved (the part before the dot of each saved setting); values are never read.
SELECT DISTINCT split_part(i.integration_key, '.', 1)::text AS service
FROM vault.items i
WHERE i.kind = 'integration' AND i.deleted_at IS NULL;

-- name: LastReadyUpload :one
-- When the last upload finished (file storage answered then).
SELECT m.created_at FROM catalog.media_assets m WHERE m.status = 'ready' ORDER BY m.created_at DESC LIMIT 1;
