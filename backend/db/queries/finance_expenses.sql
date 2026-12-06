-- Expenses (Phase 9, step 9b): the company's costs, each split between the partners when saved.

-- name: ExpenseCategories :many
SELECT id::text AS id, name, input_credit FROM finance.expense_categories WHERE archived_at IS NULL ORDER BY position, name;

-- name: ExpenseCategory :one
SELECT id::text AS id, name, input_credit, (archived_at IS NOT NULL)::boolean AS archived FROM finance.expense_categories WHERE id = sqlc.arg(id)::uuid;

-- name: PartnerSetForSave :one
-- Read while an expense is saved, so the owner cannot change the partners under it (they lock the set FOR UPDATE).
SELECT revision, equal FROM finance.partner_set WHERE id = 1 FOR SHARE;

-- name: ActivePartners :many
SELECT id::text AS id, COALESCE(staff_user_id::text, '')::text AS staff_id, name, share_bp, position
FROM finance.partners WHERE active ORDER BY position, joined_at;

-- name: ExpensePartner :one
-- A partner by id, now or before (an old expense may name one who has left).
SELECT id::text AS id, COALESCE(staff_user_id::text, '')::text AS staff_id, name, active FROM finance.partners WHERE id = sqlc.arg(id)::uuid;

-- name: StaffPartner :one
-- The partner a team member is today, if any.
SELECT id::text AS id FROM finance.partners WHERE staff_user_id = sqlc.arg(staff_id)::uuid AND active;

-- name: InsertExpense :one
INSERT INTO finance.expenses (expense_date, bill_date, vendor_name, vendor_gstin, bill_number, category_id, description, payment_mode,
  paid_by, paid_by_partner, taxable_paise, cgst_paise, sgst_paise, igst_paise, cess_paise, total_paise, place_of_supply, reverse_charge,
  input_credit, split_mode, partner_revision, notes, created_by, created_by_name, updated_by_name, vendor_id, recurring_id, recurring_month,
  purchase_order_id, purchase_part)
VALUES (sqlc.arg(expense_date), sqlc.narg(bill_date), sqlc.arg(vendor_name), sqlc.narg(vendor_gstin), sqlc.narg(bill_number),
  sqlc.arg(category_id)::uuid, sqlc.arg(description), sqlc.arg(payment_mode), sqlc.arg(paid_by), sqlc.narg(paid_by_partner)::uuid,
  sqlc.arg(taxable_paise), sqlc.arg(cgst_paise), sqlc.arg(sgst_paise), sqlc.arg(igst_paise), sqlc.arg(cess_paise), sqlc.arg(total_paise),
  sqlc.narg(place_of_supply), sqlc.arg(reverse_charge), sqlc.arg(input_credit), sqlc.arg(split_mode), sqlc.arg(partner_revision),
  sqlc.arg(notes), sqlc.narg(created_by)::uuid, sqlc.arg(by_name), sqlc.arg(by_name), sqlc.narg(vendor_id)::uuid,
  sqlc.narg(recurring_id)::uuid, sqlc.narg(recurring_month)::date, sqlc.narg(purchase_order_id)::uuid, sqlc.narg(purchase_part)::text)
RETURNING id::text AS id;

-- name: UpdateExpense :one
-- Saves over the version the editor read; no row means someone else saved first, or it was deleted.
UPDATE finance.expenses
SET expense_date = sqlc.arg(expense_date), bill_date = sqlc.narg(bill_date), vendor_name = sqlc.arg(vendor_name),
    vendor_gstin = sqlc.narg(vendor_gstin), bill_number = sqlc.narg(bill_number), category_id = sqlc.arg(category_id)::uuid,
    description = sqlc.arg(description), payment_mode = sqlc.arg(payment_mode), paid_by = sqlc.arg(paid_by),
    paid_by_partner = sqlc.narg(paid_by_partner)::uuid, taxable_paise = sqlc.arg(taxable_paise), cgst_paise = sqlc.arg(cgst_paise),
    sgst_paise = sqlc.arg(sgst_paise), igst_paise = sqlc.arg(igst_paise), cess_paise = sqlc.arg(cess_paise),
    total_paise = sqlc.arg(total_paise), place_of_supply = sqlc.narg(place_of_supply), reverse_charge = sqlc.arg(reverse_charge),
    input_credit = sqlc.arg(input_credit), split_mode = sqlc.arg(split_mode), partner_revision = sqlc.arg(partner_revision),
    notes = sqlc.arg(notes), vendor_id = sqlc.narg(vendor_id)::uuid, purchase_order_id = sqlc.narg(purchase_order_id)::uuid,
    purchase_part = sqlc.narg(purchase_part)::text, updated_by_name = sqlc.arg(by_name), updated_at = now(),
    version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version) AND status = 'recorded'
RETURNING id::text AS id;

-- name: LockExpense :one
SELECT id::text AS id, status, version, COALESCE(created_by::text, '')::text AS created_by,
       COALESCE(paid_by_partner::text, '')::text AS paid_by_partner, vendor_name, total_paise
FROM finance.expenses WHERE id = sqlc.arg(id)::uuid FOR UPDATE;

-- name: DeleteExpense :exec
UPDATE finance.expenses
SET status = 'deleted', deleted_by_name = sqlc.arg(by_name), deleted_at = now(), delete_reason = sqlc.arg(reason),
    updated_by_name = sqlc.arg(by_name), updated_at = now(), version = version + 1
WHERE id = sqlc.arg(id)::uuid AND status = 'recorded';

-- name: ClearExpenseShares :exec
DELETE FROM finance.expense_shares WHERE expense_id = sqlc.arg(expense_id)::uuid;

-- name: AddExpenseShare :exec
INSERT INTO finance.expense_shares (expense_id, partner_id, position, weight, amount_paise)
VALUES (sqlc.arg(expense_id)::uuid, sqlc.arg(partner_id)::uuid, sqlc.arg(position), sqlc.arg(weight), sqlc.arg(amount_paise));

-- name: GetExpense :one
SELECT e.id::text AS id, e.status, e.expense_date, e.bill_date, e.vendor_name, COALESCE(e.vendor_gstin, '')::text AS vendor_gstin,
       COALESCE(e.bill_number, '')::text AS bill_number, e.category_id::text AS category_id, c.name AS category_name, e.description,
       e.payment_mode, e.paid_by, COALESCE(e.paid_by_partner::text, '')::text AS paid_by_partner,
       COALESCE(pp.name, '')::text AS paid_by_name, e.taxable_paise, e.cgst_paise, e.sgst_paise, e.igst_paise, e.cess_paise,
       e.total_paise, COALESCE(e.place_of_supply, '')::text AS place_of_supply, e.reverse_charge, e.input_credit, e.split_mode,
       e.partner_revision, e.notes, e.version, COALESCE(e.created_by::text, '')::text AS created_by, e.created_by_name, e.created_at,
       e.updated_by_name, e.updated_at, COALESCE(e.deleted_by_name, '')::text AS deleted_by_name, e.deleted_at,
       COALESCE(e.delete_reason, '')::text AS delete_reason, COALESCE(e.vendor_id::text, '')::text AS vendor_id,
       (e.recurring_id IS NOT NULL)::boolean AS recurring, COALESCE(cr.state, '')::text AS credit_state, cr.gstr2b_month,
       COALESCE(cr.set_by_name, '')::text AS credit_by,
       COALESCE(e.purchase_order_id::text, '')::text AS purchase_order_id, COALESCE(e.purchase_part, '')::text AS purchase_part,
       COALESCE(po.number, 0)::int AS purchase_order_number
FROM finance.expenses e
JOIN finance.expense_categories c ON c.id = e.category_id
LEFT JOIN finance.partners pp ON pp.id = e.paid_by_partner
LEFT JOIN finance.expense_credit cr ON cr.expense_id = e.id
LEFT JOIN finance.purchase_orders po ON po.id = e.purchase_order_id
WHERE e.id = sqlc.arg(id)::uuid;

-- name: ExpenseShares :many
-- The shares of some expenses, in each expense's order, with the partner's name.
SELECT s.expense_id::text AS expense_id, s.partner_id::text AS partner_id, p.name, s.weight, s.amount_paise
FROM finance.expense_shares s
JOIN finance.partners p ON p.id = s.partner_id
WHERE s.expense_id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY s.expense_id, s.position;

-- name: ListExpenses :many
-- Recorded expenses, newest first, by month, category, partner (who paid or who shares) and a search: the vendor (close
-- spellings too), the bill number, the description, or an amount in paise.
SELECT e.id::text AS id, e.expense_date, e.vendor_name, COALESCE(e.bill_number, '')::text AS bill_number, c.name AS category_name,
       e.description, e.paid_by, COALESCE(pp.name, '')::text AS paid_by_name, e.total_paise,
       (e.cgst_paise + e.sgst_paise + e.igst_paise + e.cess_paise)::bigint AS gst_paise, e.created_at
FROM finance.expenses e
JOIN finance.expense_categories c ON c.id = e.category_id
LEFT JOIN finance.partners pp ON pp.id = e.paid_by_partner
WHERE e.status = 'recorded'
  AND (sqlc.narg(from_date)::date IS NULL OR e.expense_date >= sqlc.narg(from_date)::date)
  AND (sqlc.narg(to_date)::date IS NULL OR e.expense_date <= sqlc.narg(to_date)::date)
  AND (sqlc.narg(category_id)::uuid IS NULL OR e.category_id = sqlc.narg(category_id)::uuid)
  AND (sqlc.narg(partner_id)::uuid IS NULL OR e.paid_by_partner = sqlc.narg(partner_id)::uuid
       OR EXISTS (SELECT 1 FROM finance.expense_shares s WHERE s.expense_id = e.id AND s.partner_id = sqlc.narg(partner_id)::uuid AND s.amount_paise > 0))
  AND (sqlc.arg(q)::text = '' OR e.vendor_name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR word_similarity(sqlc.arg(q)::text, e.vendor_name) >= 0.5
       OR COALESCE(e.bill_number, '') ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR e.description ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR (sqlc.arg(amount)::bigint > 0 AND e.total_paise = sqlc.arg(amount)::bigint))
ORDER BY e.expense_date DESC, e.created_at DESC
LIMIT sqlc.arg(lim)::int OFFSET sqlc.arg(off)::int;

-- name: CountExpenses :one
SELECT count(*)::int
FROM finance.expenses e
WHERE e.status = 'recorded'
  AND (sqlc.narg(from_date)::date IS NULL OR e.expense_date >= sqlc.narg(from_date)::date)
  AND (sqlc.narg(to_date)::date IS NULL OR e.expense_date <= sqlc.narg(to_date)::date)
  AND (sqlc.narg(category_id)::uuid IS NULL OR e.category_id = sqlc.narg(category_id)::uuid)
  AND (sqlc.narg(partner_id)::uuid IS NULL OR e.paid_by_partner = sqlc.narg(partner_id)::uuid
       OR EXISTS (SELECT 1 FROM finance.expense_shares s WHERE s.expense_id = e.id AND s.partner_id = sqlc.narg(partner_id)::uuid AND s.amount_paise > 0))
  AND (sqlc.arg(q)::text = '' OR e.vendor_name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR word_similarity(sqlc.arg(q)::text, e.vendor_name) >= 0.5
       OR COALESCE(e.bill_number, '') ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR e.description ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR (sqlc.arg(amount)::bigint > 0 AND e.total_paise = sqlc.arg(amount)::bigint));

-- name: ExpenseMonth :one
-- A month's figures for the tiles: everything spent, the GST in it, and one partner's share of it.
SELECT COALESCE(sum(e.total_paise), 0)::bigint AS total_paise,
       COALESCE(sum(e.cgst_paise + e.sgst_paise + e.igst_paise + e.cess_paise), 0)::bigint AS gst_paise,
       COALESCE((SELECT sum(s.amount_paise) FROM finance.expense_shares s JOIN finance.expenses x ON x.id = s.expense_id
                 WHERE x.status = 'recorded' AND x.expense_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
                   AND s.partner_id = sqlc.narg(partner_id)::uuid), 0)::bigint AS share_paise,
       count(*)::int AS expenses
FROM finance.expenses e
WHERE e.status = 'recorded' AND e.expense_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date;

-- name: SameBill :one
-- Another recorded expense with this vendor's GSTIN and bill number: the same bill entered twice.
SELECT id::text AS id FROM finance.expenses
WHERE status = 'recorded' AND vendor_gstin = sqlc.arg(gstin)::text AND upper(bill_number) = upper(sqlc.arg(bill_number)::text)
  AND id <> sqlc.arg(self)::uuid
LIMIT 1;

-- name: LockBill :exec
-- Holds one bill (GSTIN and bill number) until the transaction ends, so two saves of it at once cannot both pass SameBill.
SELECT pg_advisory_xact_lock(hashtext('expense-bill/' || sqlc.arg(bill)::text));

-- name: RecentPayees :many
-- Quick add (9e1): the last 40 payees, newest first, each with the category it had last time, so typing a name the
-- partners paid before picks its category.
SELECT vendor_name, vendor_id, category_id FROM (
  SELECT DISTINCT ON (lower(e.vendor_name)) e.vendor_name, COALESCE(e.vendor_id::text, '')::text AS vendor_id,
         e.category_id::text AS category_id, e.created_at
  FROM finance.expenses e
  WHERE e.status = 'recorded' AND e.created_at > now() - interval '400 days'
  ORDER BY lower(e.vendor_name), e.created_at DESC, e.id) r
ORDER BY created_at DESC
LIMIT 40;

-- name: MyLastPayMode :one
-- Quick add (9e1): how this person paid last time.
SELECT payment_mode FROM finance.expenses
WHERE created_by = sqlc.arg(staff_id)::uuid AND status = 'recorded'
ORDER BY created_at DESC
LIMIT 1;

-- name: ExpenseMonthByCategory :many
-- The month's spend by category for the chart (9e3), largest first; categories with nothing are left out.
SELECT c.id::text AS category_id, c.name, sum(e.total_paise)::bigint AS total_paise, count(*)::int AS expenses
FROM finance.expenses e
JOIN finance.expense_categories c ON c.id = e.category_id
WHERE e.status = 'recorded' AND e.expense_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
GROUP BY c.id, c.name, c.position
ORDER BY sum(e.total_paise) DESC, c.position;

-- name: ExpenseMonthExport :many
-- Every recorded expense of a month for the download (9e3), oldest first, with its split as one line of text.
SELECT e.expense_date, e.vendor_name, COALESCE(e.vendor_gstin, '')::text AS vendor_gstin, COALESCE(e.bill_number, '')::text AS bill_number,
       e.bill_date, c.name AS category_name, e.description, e.payment_mode, e.paid_by, COALESCE(pp.name, '')::text AS paid_by_name,
       e.taxable_paise, e.cgst_paise, e.sgst_paise, e.igst_paise, e.cess_paise, e.total_paise, e.input_credit, e.created_by_name,
       e.reverse_charge, (e.recurring_id IS NOT NULL)::boolean AS recurring, COALESCE(cr.state, '')::text AS credit_state, cr.gstr2b_month,
       COALESCE((SELECT string_agg(p.name || ' ' || to_char(s.amount_paise / 100.0, 'FM9999999999990.00'), '; ' ORDER BY s.position)
                 FROM finance.expense_shares s JOIN finance.partners p ON p.id = s.partner_id
                 WHERE s.expense_id = e.id AND s.amount_paise > 0), '')::text AS split
FROM finance.expenses e
JOIN finance.expense_categories c ON c.id = e.category_id
LEFT JOIN finance.partners pp ON pp.id = e.paid_by_partner
LEFT JOIN finance.expense_credit cr ON cr.expense_id = e.id
WHERE e.status = 'recorded' AND e.expense_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
ORDER BY e.expense_date, e.created_at;

-- name: ExpenseMonthShares :many
-- Each partner's share of a month's expenses for the printed report (9e3), in the partners' order.
SELECT p.name, sum(s.amount_paise)::bigint AS share_paise
FROM finance.expense_shares s
JOIN finance.expenses e ON e.id = s.expense_id
JOIN finance.partners p ON p.id = s.partner_id
WHERE e.status = 'recorded' AND e.expense_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date AND s.amount_paise > 0
GROUP BY p.id, p.name, p.position
ORDER BY p.position, p.name;
