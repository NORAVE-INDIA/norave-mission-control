-- Balances and settling up (Phase 9, step 9d). Balances are summed here on every read, never stored. Only expenses a
-- partner paid move them: the company paying leaves nobody owing.

-- name: PartnerBalances :many
-- Every partner, past ones too: what they paid for expenses, their share of the expenses partners paid, and the
-- payments they sent and received.
WITH paid AS (
  SELECT paid_by_partner AS pid, sum(total_paise) AS v FROM finance.expenses
  WHERE status = 'recorded' AND paid_by = 'partner' GROUP BY 1),
share AS (
  SELECT s.partner_id AS pid, sum(s.amount_paise) AS v FROM finance.expense_shares s
  JOIN finance.expenses e ON e.id = s.expense_id
  WHERE e.status = 'recorded' AND e.paid_by = 'partner' GROUP BY 1),
sent AS (
  SELECT from_partner AS pid, sum(amount_paise) AS v FROM finance.settlements WHERE status = 'recorded' GROUP BY 1),
got AS (
  SELECT to_partner AS pid, sum(amount_paise) AS v FROM finance.settlements WHERE status = 'recorded' GROUP BY 1)
SELECT p.id::text AS id, p.name, p.active, COALESCE(p.staff_user_id::text, '')::text AS staff_id,
       COALESCE(paid.v, 0)::bigint AS paid_paise, COALESCE(share.v, 0)::bigint AS share_paise,
       COALESCE(sent.v, 0)::bigint AS sent_paise, COALESCE(got.v, 0)::bigint AS received_paise
FROM finance.partners p
LEFT JOIN paid ON paid.pid = p.id
LEFT JOIN share ON share.pid = p.id
LEFT JOIN sent ON sent.pid = p.id
LEFT JOIN got ON got.pid = p.id
ORDER BY p.active DESC, p.position, p.name;

-- name: SettlementPartner :one
SELECT id::text AS id, name FROM finance.partners WHERE id = sqlc.arg(id)::uuid;

-- name: InsertSettlement :one
INSERT INTO finance.settlements (from_partner, to_partner, amount_paise, paid_on, payment_mode, note, created_by, created_by_name)
VALUES (sqlc.arg(from_partner)::uuid, sqlc.arg(to_partner)::uuid, sqlc.arg(amount_paise), sqlc.arg(paid_on), sqlc.arg(payment_mode),
  sqlc.arg(note), sqlc.narg(created_by)::uuid, sqlc.arg(by_name))
RETURNING id::text AS id;

-- name: LockSettlement :one
SELECT s.id::text AS id, s.status, s.amount_paise, COALESCE(s.created_by::text, '')::text AS created_by,
       f.name AS from_name, t.name AS to_name
FROM finance.settlements s
JOIN finance.partners f ON f.id = s.from_partner
JOIN finance.partners t ON t.id = s.to_partner
WHERE s.id = sqlc.arg(id)::uuid
FOR UPDATE OF s;

-- name: DeleteSettlement :exec
UPDATE finance.settlements SET status = 'deleted', deleted_by_name = sqlc.arg(by_name)::text, deleted_at = now(),
  delete_reason = sqlc.arg(reason)::text
WHERE id = sqlc.arg(id)::uuid AND status = 'recorded';

-- name: RecentSettlements :many
-- The payments made, newest first: recorded ones, and deleted ones with their reason.
SELECT s.id::text AS id, s.status, s.from_partner::text AS from_partner, f.name AS from_name, s.to_partner::text AS to_partner,
       t.name AS to_name, s.amount_paise, s.paid_on, s.payment_mode, s.note, s.created_by_name,
       COALESCE(s.created_by::text, '')::text AS created_by, s.created_at, s.deleted_by_name, s.delete_reason
FROM finance.settlements s
JOIN finance.partners f ON f.id = s.from_partner
JOIN finance.partners t ON t.id = s.to_partner
ORDER BY s.paid_on DESC, s.created_at DESC
LIMIT 50;
