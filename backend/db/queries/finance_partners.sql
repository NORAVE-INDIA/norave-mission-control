-- Partners (Phase 9, step 9a): who shares the company's costs, and in what shares. Only the owner changes them, all at
-- once, under the partner set's lock.

-- name: ListPartners :many
-- Every partner, those still partners first in their order, with the team member they are (gone when removed from the team).
SELECT p.id::text AS id, COALESCE(p.staff_user_id::text, '')::text AS staff_id, p.name, p.share_bp, p.active, p.position,
       p.joined_at, p.left_at, COALESCE(u.role, '')::text AS role, COALESCE(u.status, '')::text AS status
FROM finance.partners p
LEFT JOIN admin.staff_users u ON u.id = p.staff_user_id
ORDER BY p.active DESC, p.position, p.joined_at;

-- name: PartnerSet :one
-- The partners' revision and whether they share equally.
SELECT revision, equal FROM finance.partner_set WHERE id = 1;

-- name: LockPartnerSet :one
-- One change to the partners at a time; an expense save reads it FOR SHARE (9b), so a split never changes under it.
SELECT revision FROM finance.partner_set WHERE id = 1 FOR UPDATE;

-- name: BumpPartnerSet :one
UPDATE finance.partner_set SET revision = revision + 1, equal = sqlc.arg(equal), updated_at = now() WHERE id = 1 RETURNING revision;

-- name: PartnerCandidate :one
-- A team member who may be made a partner: anyone invited or active (a disabled person ends their sign in, not a
-- partnership, but is not made a new partner).
SELECT id::text AS id, full_name, status FROM admin.staff_users WHERE id = sqlc.arg(id)::uuid;

-- name: KeepPartner :exec
-- A partner kept or made, at their share and place; a person who was a partner before takes up their row again.
INSERT INTO finance.partners (staff_user_id, name, share_bp, active, position, updated_by_name)
VALUES (sqlc.arg(staff_user_id)::uuid, sqlc.arg(name), sqlc.arg(share_bp), true, sqlc.arg(position), sqlc.arg(by_name))
ON CONFLICT (staff_user_id) WHERE staff_user_id IS NOT NULL
DO UPDATE SET name = EXCLUDED.name, share_bp = EXCLUDED.share_bp, active = true, position = EXCLUDED.position,
              left_at = NULL, updated_by_name = EXCLUDED.updated_by_name, updated_at = now();

-- name: EndOtherPartners :execrows
-- Everyone not in the new list stops being a partner today; their past shares stay where they are.
UPDATE finance.partners
SET active = false, share_bp = 0, left_at = now(), updated_by_name = sqlc.arg(by_name), updated_at = now()
WHERE active AND (staff_user_id IS NULL OR NOT (staff_user_id = ANY(sqlc.arg(keep)::uuid[])));

-- name: StaffIsPartner :one
-- Whether a team member is a partner now (their rights to expenses follow it on every request).
SELECT EXISTS (SELECT 1 FROM finance.partners WHERE staff_user_id = sqlc.arg(id)::uuid AND active)::bool AS partner;

-- name: PartnerChoices :many
-- The team members the owner may make partners: everyone invited or active, by name.
SELECT id::text AS id, full_name, role, status FROM admin.staff_users WHERE status <> 'disabled' ORDER BY full_name;
