-- name: ListVaultItems :many
SELECT i.id, i.name, i.category, i.hint, (i.notes_ciphertext IS NOT NULL)::boolean AS has_notes,
       i.updated_at, COALESCE(u.full_name, CASE WHEN i.updated_by IS NOT NULL THEN 'Former team member' END, '')::text AS updated_by_name,
       i.last_revealed_at, COALESCE(r.full_name, CASE WHEN i.last_revealed_by IS NOT NULL THEN 'Former team member' END, '')::text AS last_revealed_by_name
FROM vault.items i
LEFT JOIN admin.staff_users u ON u.id = i.updated_by
LEFT JOIN admin.staff_users r ON r.id = i.last_revealed_by
WHERE i.kind = 'record' AND i.deleted_at IS NULL
  AND (sqlc.arg(category)::text = '' OR i.category = sqlc.arg(category)::text)
  AND (sqlc.arg(q)::text = '' OR i.name ILIKE '%' || sqlc.arg(q)::text || '%' ESCAPE '\'
       OR i.category ILIKE '%' || sqlc.arg(q)::text || '%' ESCAPE '\')
ORDER BY lower(i.category), lower(i.name), i.id;

-- name: ListVaultCategories :many
SELECT DISTINCT category FROM vault.items
WHERE kind = 'record' AND deleted_at IS NULL
ORDER BY category;

-- name: GetVaultSummary :one
SELECT i.id, i.name, i.category, i.hint, (i.notes_ciphertext IS NOT NULL)::boolean AS has_notes,
       i.updated_at, COALESCE(u.full_name, CASE WHEN i.updated_by IS NOT NULL THEN 'Former team member' END, '')::text AS updated_by_name,
       i.last_revealed_at, COALESCE(r.full_name, CASE WHEN i.last_revealed_by IS NOT NULL THEN 'Former team member' END, '')::text AS last_revealed_by_name
FROM vault.items i
LEFT JOIN admin.staff_users u ON u.id = i.updated_by
LEFT JOIN admin.staff_users r ON r.id = i.last_revealed_by
WHERE i.id = $1 AND i.kind = 'record' AND i.deleted_at IS NULL;

-- name: GetVaultRecordForUpdate :one
SELECT * FROM vault.items WHERE id = $1 AND kind = 'record' AND deleted_at IS NULL FOR UPDATE;

-- name: GetVaultRecord :one
SELECT * FROM vault.items WHERE id = $1 AND kind = 'record' AND deleted_at IS NULL;

-- name: InsertVaultItem :exec
INSERT INTO vault.items (
  id, kind, name, category, integration_key, hint, notes_ciphertext, notes_nonce,
  value_ciphertext, value_nonce, wrapped_key, wrapped_key_nonce, key_version, created_by, updated_by
) VALUES (
  sqlc.arg(id), sqlc.arg(kind), sqlc.arg(name), sqlc.arg(category), sqlc.narg(integration_key), sqlc.narg(hint),
  sqlc.narg(notes_ciphertext), sqlc.narg(notes_nonce), sqlc.arg(value_ciphertext), sqlc.arg(value_nonce),
  sqlc.arg(wrapped_key), sqlc.arg(wrapped_key_nonce), sqlc.arg(key_version), sqlc.narg(actor), sqlc.narg(actor)
);

-- name: UpdateVaultItem :exec
UPDATE vault.items SET
  name = sqlc.arg(name), category = sqlc.arg(category), hint = sqlc.narg(hint),
  notes_ciphertext = sqlc.narg(notes_ciphertext), notes_nonce = sqlc.narg(notes_nonce),
  value_ciphertext = sqlc.arg(value_ciphertext), value_nonce = sqlc.arg(value_nonce),
  wrapped_key = sqlc.arg(wrapped_key), wrapped_key_nonce = sqlc.arg(wrapped_key_nonce),
  key_version = sqlc.arg(key_version), updated_by = sqlc.narg(actor)
WHERE id = sqlc.arg(id);

-- name: SoftDeleteVaultRecord :execrows
UPDATE vault.items SET deleted_at = sqlc.arg(at), updated_by = sqlc.narg(actor)
WHERE id = sqlc.arg(id) AND kind = 'record' AND deleted_at IS NULL;

-- name: MarkVaultRevealed :exec
UPDATE vault.items SET last_revealed_at = sqlc.arg(at), last_revealed_by = sqlc.arg(actor)
WHERE id = sqlc.arg(id);

-- name: LockRevealQuota :exec
-- One reveal check per person at a time, so parallel requests cannot all slip under the hourly cap.
SELECT pg_advisory_xact_lock(hashtextextended('vault.reveal:' || sqlc.arg(actor)::text, 0));

-- name: CountRecentReveals :one
SELECT count(*) FROM admin.audit_log
WHERE actor_id = sqlc.arg(actor) AND action = 'vault.revealed' AND created_at > sqlc.arg(since)::timestamptz;

-- name: ListIntegrationItems :many
SELECT * FROM vault.items WHERE kind = 'integration' AND deleted_at IS NULL;

-- name: GetIntegrationItemForUpdate :one
SELECT * FROM vault.items WHERE kind = 'integration' AND integration_key = sqlc.arg(integration_key)::text AND deleted_at IS NULL FOR UPDATE;

-- name: GetIntegrationItem :one
SELECT * FROM vault.items WHERE kind = 'integration' AND integration_key = sqlc.arg(integration_key)::text AND deleted_at IS NULL;

-- name: UpsertStoreSecret :exec
INSERT INTO vault.store_secrets (name, ciphertext, nonce, key_version, updated_by)
VALUES (sqlc.arg(name), sqlc.arg(ciphertext), sqlc.arg(nonce), sqlc.arg(key_version), sqlc.narg(actor))
ON CONFLICT (name) DO UPDATE SET ciphertext = EXCLUDED.ciphertext, nonce = EXCLUDED.nonce,
  key_version = EXCLUDED.key_version, updated_by = EXCLUDED.updated_by;

-- name: GetStoreSecret :one
SELECT name, ciphertext, nonce, key_version FROM vault.store_secrets WHERE name = $1;

-- name: GetIntegrationTest :one
SELECT * FROM vault.integration_tests WHERE integration_key = $1;

-- name: ListIntegrationTests :many
SELECT * FROM vault.integration_tests;

-- name: SetIntegrationTest :exec
INSERT INTO vault.integration_tests (integration_key, tested_at, ok, tested_by)
VALUES (sqlc.arg(integration_key), sqlc.arg(tested_at), sqlc.arg(ok), sqlc.narg(actor))
ON CONFLICT (integration_key) DO UPDATE SET tested_at = EXCLUDED.tested_at, ok = EXCLUDED.ok, tested_by = EXCLUDED.tested_by;

-- name: ClearIntegrationTest :exec
DELETE FROM vault.integration_tests WHERE integration_key = $1;

-- name: LockPaymentsSwitch :exec
-- Held until the transaction ends, so two changes to the payments switch (or a Razorpay key save) take turns.
SELECT pg_advisory_xact_lock(hashtext('norave.payments_switch'));
