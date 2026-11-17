-- name: LockStaffAvatar :one
-- The current picture of a person, locked so two saves cannot both keep their own and orphan the other.
SELECT avatar_key FROM admin.staff_users WHERE id = $1 FOR UPDATE;

-- name: GetStaffAvatar :one
SELECT avatar_key FROM admin.staff_users WHERE id = $1;

-- name: SetStaffAvatar :exec
-- Null removes the picture.
UPDATE admin.staff_users SET avatar_key = sqlc.narg(avatar_key)::text WHERE id = sqlc.arg(id);
