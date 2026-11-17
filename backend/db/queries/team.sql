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

-- name: InviteEmailWaitSeconds :one
-- Seconds left in the minute after an invite link was last emailed to this person, 0 when none was or the minute
-- is over. Worked out by the database, on the same clock that stamped the audit row.
SELECT COALESCE(GREATEST(0, EXTRACT(EPOCH FROM (MAX(created_at) + interval '1 minute' - now()))), 0)::float8
FROM admin.audit_log
WHERE entity = 'staff_user' AND entity_id = sqlc.arg(staff_id)::text AND action = 'team.invite_emailed';

-- name: DeleteStaffSessions :exec
DELETE FROM admin.sessions WHERE staff_id = $1;

-- name: DeleteStaffChallenges :exec
DELETE FROM admin.mfa_challenges WHERE staff_id = $1;

-- name: DeleteStaffRecoveryCodes :exec
DELETE FROM admin.recovery_codes WHERE staff_id = $1;

-- name: DeleteStaffInvites :exec
DELETE FROM admin.invites WHERE staff_id = $1;

-- name: DeleteStaff :one
-- Removes the person for good: name, email, password, 2FA secret. Password resets go with it (ON DELETE CASCADE).
DELETE FROM admin.staff_users WHERE id = $1 RETURNING avatar_key;
