-- Face ID sign in (docs/PASSKEYS.md). Every query a person reaches is scoped to their own id.

-- name: ListPasskeys :many
SELECT id, name, credential, created_at, last_used_at
FROM admin.passkeys
WHERE staff_id = sqlc.arg(staff_id)
ORDER BY created_at, id;

-- name: CountPasskeys :one
SELECT count(*)::int FROM admin.passkeys WHERE staff_id = sqlc.arg(staff_id);

-- name: GetPasskeyByCredentialID :one
SELECT id, staff_id, name, credential FROM admin.passkeys WHERE credential_id = sqlc.arg(credential_id);

-- name: AddPasskey :one
-- No row back means this passkey is already saved.
INSERT INTO admin.passkeys (staff_id, credential_id, credential, name, created_at)
VALUES (sqlc.arg(staff_id), sqlc.arg(credential_id), sqlc.arg(credential), sqlc.arg(name), sqlc.arg(now))
ON CONFLICT (credential_id) DO NOTHING
RETURNING id, name, created_at, last_used_at;

-- name: UsePasskey :execrows
-- No row means the passkey was removed in the meantime.
UPDATE admin.passkeys SET credential = sqlc.arg(credential), last_used_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id) AND staff_id = sqlc.arg(staff_id);

-- name: RemovePasskey :one
DELETE FROM admin.passkeys WHERE id = sqlc.arg(id) AND staff_id = sqlc.arg(staff_id) RETURNING name;

-- name: DeleteStaffPasskeys :execrows
-- The owner's sign in reset (a lost phone): every passkey of that person stops working.
DELETE FROM admin.passkeys WHERE staff_id = sqlc.arg(staff_id);

-- name: CreatePasskeyChallenge :exec
INSERT INTO admin.passkey_challenges (token_hash, purpose, staff_id, data, expires_at)
VALUES (sqlc.arg(token_hash), sqlc.arg(purpose), sqlc.narg(staff_id), sqlc.arg(data), sqlc.arg(expires_at));

-- name: TakePasskeyChallenge :one
-- Takes the challenge as it is used, so it works once.
DELETE FROM admin.passkey_challenges
WHERE token_hash = sqlc.arg(token_hash) AND purpose = sqlc.arg(purpose) AND expires_at > sqlc.arg(now)
RETURNING staff_id, data;

-- name: PrunePasskeyChallenges :exec
DELETE FROM admin.passkey_challenges WHERE expires_at < sqlc.arg(before);
