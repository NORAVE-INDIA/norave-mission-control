-- name: ListTeam :many
SELECT id, full_name, email, role, status, (totp_enabled_at IS NOT NULL AND two_factor_on)::boolean AS two_factor,
       last_login_at, created_at
FROM admin.staff_users
ORDER BY full_name, id;

-- name: GetTeamMember :one
SELECT id, full_name, email, role, status, (totp_enabled_at IS NOT NULL AND two_factor_on)::boolean AS two_factor,
       last_login_at, created_at
FROM admin.staff_users WHERE id = $1;

-- name: CreateStaff :one
INSERT INTO admin.staff_users (email, full_name, role) VALUES ($1, $2, $3) RETURNING id;

-- name: LockStaff :one
SELECT * FROM admin.staff_users WHERE id = $1 FOR UPDATE;

-- name: LockOwners :many
-- Locks every owner that counts toward the two owner rule, so two people cannot demote the last two at once.
SELECT id FROM admin.staff_users
WHERE role = 'owner' AND status IN ('active', 'invited')
ORDER BY id
FOR UPDATE;

-- name: UpdateStaffRole :exec
UPDATE admin.staff_users SET role = $2 WHERE id = $1;

-- name: UpdateStaffStatus :exec
UPDATE admin.staff_users SET
  status = sqlc.arg(status)::text,
  disabled_at = CASE WHEN sqlc.arg(status)::text = 'disabled' THEN sqlc.arg(at)::timestamptz ELSE NULL END
WHERE id = sqlc.arg(id);
