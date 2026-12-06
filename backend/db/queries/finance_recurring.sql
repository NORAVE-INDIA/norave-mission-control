-- Recurring costs (Phase 11, step 11c): a cost added as an expense by itself every month.

-- name: ListRecurring :many
-- shortcut: every recurring cost in one answer, fine for a few dozen; page it past a few hundred.
-- Active first, then paused, then ended; with the month last added.
SELECT r.id::text AS id, r.vendor_name, COALESCE(r.vendor_gstin, '')::text AS vendor_gstin, COALESCE(r.vendor_id::text, '')::text AS vendor_id,
       r.category_id::text AS category_id, c.name AS category_name, r.description, r.payment_mode, r.paid_by,
       COALESCE(r.paid_by_partner::text, '')::text AS paid_by_partner, COALESCE(p.name, '')::text AS paid_by_name,
       r.taxable_paise, r.cgst_paise, r.sgst_paise, r.igst_paise, r.cess_paise, r.total_paise, r.day_of_month,
       to_char(r.starts_on, 'YYYY-MM-DD')::text AS starts_on, COALESCE(to_char(r.ends_on, 'YYYY-MM-DD'), '')::text AS ends_on,
       COALESCE(to_char(r.next_due, 'YYYY-MM-DD'), '')::text AS next_due, r.paused_at, r.pause_reason, r.version,
       COALESCE(r.created_by::text, '')::text AS created_by, r.created_by_name, r.updated_by_name, r.updated_at,
       COALESCE((SELECT to_char(max(e.recurring_month), 'YYYY-MM') FROM finance.expenses e WHERE e.recurring_id = r.id AND e.status = 'recorded'), '')::text AS last_month
FROM finance.recurring_costs r
JOIN finance.expense_categories c ON c.id = r.category_id
LEFT JOIN finance.partners p ON p.id = r.paid_by_partner
ORDER BY (r.next_due IS NULL), (r.paused_at IS NOT NULL), r.day_of_month, lower(r.vendor_name)
LIMIT 500;

-- name: LockRecurring :one
SELECT id::text AS id, version, paid_by, COALESCE(paid_by_partner::text, '')::text AS paid_by_partner,
       COALESCE(created_by::text, '')::text AS created_by, vendor_name, total_paise, day_of_month,
       to_char(starts_on, 'YYYY-MM-DD')::text AS starts_on, COALESCE(to_char(ends_on, 'YYYY-MM-DD'), '')::text AS ends_on,
       COALESCE(to_char(next_due, 'YYYY-MM-DD'), '')::text AS next_due, paused_at, pause_reason
FROM finance.recurring_costs WHERE id = sqlc.arg(id)::uuid FOR UPDATE;

-- name: InsertRecurring :one
INSERT INTO finance.recurring_costs (vendor_name, vendor_gstin, vendor_id, category_id, description, payment_mode, paid_by, paid_by_partner,
  taxable_paise, cgst_paise, sgst_paise, igst_paise, cess_paise, total_paise, day_of_month, starts_on, ends_on, next_due,
  created_by, created_by_name, updated_by_name)
VALUES (sqlc.arg(vendor_name), sqlc.narg(vendor_gstin), sqlc.narg(vendor_id)::uuid, sqlc.arg(category_id)::uuid, sqlc.arg(description),
  sqlc.arg(payment_mode), sqlc.arg(paid_by), sqlc.narg(paid_by_partner)::uuid, sqlc.arg(taxable_paise), sqlc.arg(cgst_paise),
  sqlc.arg(sgst_paise), sqlc.arg(igst_paise), sqlc.arg(cess_paise), sqlc.arg(total_paise), sqlc.arg(day_of_month), sqlc.arg(starts_on),
  sqlc.narg(ends_on), sqlc.narg(next_due), sqlc.narg(created_by)::uuid, sqlc.arg(by_name), sqlc.arg(by_name))
RETURNING id::text AS id;

-- name: UpdateRecurring :one
-- Saves over the version the editor read; no row means someone else saved first.
UPDATE finance.recurring_costs SET vendor_name = sqlc.arg(vendor_name), vendor_gstin = sqlc.narg(vendor_gstin), vendor_id = sqlc.narg(vendor_id)::uuid,
  category_id = sqlc.arg(category_id)::uuid, description = sqlc.arg(description), payment_mode = sqlc.arg(payment_mode), paid_by = sqlc.arg(paid_by),
  paid_by_partner = sqlc.narg(paid_by_partner)::uuid, taxable_paise = sqlc.arg(taxable_paise), cgst_paise = sqlc.arg(cgst_paise),
  sgst_paise = sqlc.arg(sgst_paise), igst_paise = sqlc.arg(igst_paise), cess_paise = sqlc.arg(cess_paise), total_paise = sqlc.arg(total_paise),
  day_of_month = sqlc.arg(day_of_month), starts_on = sqlc.arg(starts_on), ends_on = sqlc.narg(ends_on), next_due = sqlc.narg(next_due),
  updated_by_name = sqlc.arg(by_name), version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)
RETURNING id::text AS id;

-- name: SetRecurringState :one
-- Pause, resume or end, over the version the screen read.
UPDATE finance.recurring_costs SET paused_at = sqlc.narg(paused_at), pause_reason = sqlc.arg(pause_reason), next_due = sqlc.narg(next_due),
  ends_on = sqlc.narg(ends_on), updated_by_name = sqlc.arg(by_name), version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)
RETURNING id::text AS id;

-- name: DueRecurring :many
-- What the worker adds this tick: due on or before today and not paused.
SELECT id::text AS id FROM finance.recurring_costs
WHERE next_due IS NOT NULL AND next_due <= sqlc.arg(today)::date AND paused_at IS NULL
ORDER BY next_due LIMIT 200;

-- name: LockDueRecurring :one
-- One due cost, locked so two workers never add it at once (the other skips it).
SELECT id::text AS id, vendor_name, COALESCE(vendor_gstin, '')::text AS vendor_gstin, COALESCE(vendor_id::text, '')::text AS vendor_id,
       category_id::text AS category_id, description, payment_mode, paid_by, COALESCE(paid_by_partner::text, '')::text AS paid_by_partner,
       taxable_paise, cgst_paise, sgst_paise, igst_paise, cess_paise, total_paise, day_of_month,
       COALESCE(to_char(ends_on, 'YYYY-MM-DD'), '')::text AS ends_on, to_char(next_due, 'YYYY-MM-DD')::text AS next_due
FROM finance.recurring_costs
WHERE id = sqlc.arg(id)::uuid AND next_due IS NOT NULL AND next_due <= sqlc.arg(today)::date AND paused_at IS NULL
FOR UPDATE SKIP LOCKED;

-- name: AdvanceRecurring :exec
-- The next due day after a month was added (empty once past its end). Not a person's change, so the version stays.
UPDATE finance.recurring_costs SET next_due = sqlc.narg(next_due) WHERE id = sqlc.arg(id)::uuid;

-- name: PauseRecurringItself :exec
UPDATE finance.recurring_costs SET paused_at = now(), pause_reason = sqlc.arg(reason), updated_by_name = 'Recurring', version = version + 1
WHERE id = sqlc.arg(id)::uuid;
