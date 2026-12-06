-- Vendors (Phase 11, step 11a): the people and companies NORAVÉ buys from or pays. Switched off, never removed.

-- name: ListVendors :many
-- shortcut: the close-spelling match scans the table, fine for a few hundred vendors; add a word_similarity index past that.
-- Vendors by name, active first, by a search (name, GSTIN, what they make; close spellings too) and active or not.
SELECT v.id::text AS id, v.name, COALESCE(v.gstin, '')::text AS gstin, v.makes, v.phone, v.active,
       count(*) OVER ()::int AS total,
       -- BIS (12d): the last day a licence in force today runs to ('' when none), and whether one has ended.
       COALESCE((SELECT to_char(max(l.valid_until), 'YYYY-MM-DD') FROM finance.vendor_licences l
                 WHERE l.vendor_id = v.id AND l.removed_at IS NULL AND l.valid_from <= sqlc.arg(today)::date AND l.valid_until >= sqlc.arg(today)::date), '')::text AS bis_until,
       EXISTS (SELECT 1 FROM finance.vendor_licences l
               WHERE l.vendor_id = v.id AND l.removed_at IS NULL AND l.valid_until < sqlc.arg(today)::date)::boolean AS bis_ended
FROM finance.vendors v
WHERE (sqlc.narg(active)::boolean IS NULL OR v.active = sqlc.narg(active)::boolean)
  AND (sqlc.arg(q)::text = ''
       OR (v.name || ' ' || COALESCE(v.gstin, '') || ' ' || v.makes) ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR word_similarity(sqlc.arg(q)::text, v.name) >= 0.5)
ORDER BY v.active DESC, lower(v.name)
LIMIT sqlc.arg(lim)::int OFFSET sqlc.arg(off)::int;

-- name: GetVendor :one
SELECT v.id::text AS id, v.name, COALESCE(v.gstin, '')::text AS gstin, v.makes, v.phone, v.email, v.notes, v.active,
       COALESCE(v.lead_id::text, '')::text AS lead_id, COALESCE(l.name, '')::text AS lead_name, v.version,
       v.created_by_name, v.created_at, v.updated_by_name, v.updated_at
FROM finance.vendors v
LEFT JOIN ops.leads l ON l.id = v.lead_id
WHERE v.id = sqlc.arg(id)::uuid;

-- name: VendorSpend :one
-- What was spent with a vendor: every recorded expense that names it.
SELECT COALESCE(sum(total_paise), 0)::bigint AS total_paise, count(*)::int AS expenses
FROM finance.expenses WHERE vendor_id = sqlc.arg(id)::uuid AND status = 'recorded';

-- name: VendorRecentExpenses :many
SELECT e.id::text AS id, e.expense_date, e.total_paise, c.name AS category_name, e.description
FROM finance.expenses e
JOIN finance.expense_categories c ON c.id = e.category_id
WHERE e.vendor_id = sqlc.arg(id)::uuid AND e.status = 'recorded'
ORDER BY e.expense_date DESC, e.created_at DESC
LIMIT 5;

-- name: InsertVendor :one
INSERT INTO finance.vendors (name, gstin, makes, phone, email, notes, active, lead_id, created_by, created_by_name, updated_by_name)
VALUES (sqlc.arg(name), sqlc.narg(gstin), sqlc.arg(makes), sqlc.arg(phone), sqlc.arg(email), sqlc.arg(notes), sqlc.arg(active),
  sqlc.narg(lead_id)::uuid, sqlc.narg(created_by)::uuid, sqlc.arg(by_name), sqlc.arg(by_name))
RETURNING id::text AS id;

-- name: UpdateVendor :one
-- Saves over the version the editor read; no row means someone else saved first.
UPDATE finance.vendors
SET name = sqlc.arg(name), gstin = sqlc.narg(gstin), makes = sqlc.arg(makes), phone = sqlc.arg(phone), email = sqlc.arg(email),
    notes = sqlc.arg(notes), active = sqlc.arg(active), updated_by_name = sqlc.arg(by_name), version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)
RETURNING id::text AS id;

-- name: VendorByLead :one
SELECT id::text AS id FROM finance.vendors WHERE lead_id = sqlc.arg(lead_id)::uuid;

-- name: VendorClash :one
-- Another vendor with the same name or GSTIN, so the form can say which.
SELECT id::text AS id, name, (lower(name) = lower(sqlc.arg(name)::text))::boolean AS same_name
FROM finance.vendors
WHERE id <> sqlc.arg(self)::uuid
  AND (lower(name) = lower(sqlc.arg(name)::text) OR (sqlc.arg(gstin)::text <> '' AND gstin = sqlc.arg(gstin)::text))
LIMIT 1;

-- name: VendorPicks :many
-- The active vendors the expense form picks from, plus the one named (kept on an old expense after it was switched off).
SELECT id::text AS id, name, COALESCE(gstin, '')::text AS gstin, active
FROM finance.vendors
WHERE active OR id = sqlc.narg(keep)::uuid
ORDER BY lower(name)
LIMIT 1000;

-- name: ExpenseVendor :one
SELECT id::text AS id, name, active FROM finance.vendors WHERE id = sqlc.arg(id)::uuid;
