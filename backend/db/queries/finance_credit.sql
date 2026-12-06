-- Input credit by hand (11d): the month's bills with GST and their credit facts, and the marks people set.

-- name: CreditMonthLines :many
-- The month's recorded expenses with GST, by the bill's date (the day paid when there is none), oldest first. Every one:
-- the month's sums are worked out from them. shortcut: no index on the bill date; a few dozen bills a month today.
SELECT e.id::text AS id, COALESCE(e.bill_date, e.expense_date)::date AS day, e.vendor_name, COALESCE(e.vendor_gstin, '')::text AS vendor_gstin,
       COALESCE(e.bill_number, '')::text AS bill_number, c.name AS category_name,
       (e.cgst_paise + e.sgst_paise + e.igst_paise + e.cess_paise)::bigint AS gst_paise, e.input_credit, e.reverse_charge,
       (e.recurring_id IS NOT NULL)::boolean AS recurring, COALESCE(cr.state, '')::text AS credit_state, cr.gstr2b_month,
       COALESCE(cr.set_by_name, '')::text AS credit_by
FROM finance.expenses e
JOIN finance.expense_categories c ON c.id = e.category_id
LEFT JOIN finance.expense_credit cr ON cr.expense_id = e.id
WHERE e.status = 'recorded'
  AND COALESCE(e.bill_date, e.expense_date) BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
  AND e.cgst_paise + e.sgst_paise + e.igst_paise + e.cess_paise > 0
ORDER BY 2, e.created_at;

-- name: ExpenseCreditFacts :one
-- One expense's credit facts, read after its row is locked (LockExpense), so this statement sees a mark set meanwhile.
SELECT e.status, COALESCE(e.bill_date, e.expense_date)::date AS day, e.vendor_name, COALESCE(e.vendor_gstin, '')::text AS vendor_gstin,
       COALESCE(e.bill_number, '')::text AS bill_number, (e.cgst_paise + e.sgst_paise + e.igst_paise + e.cess_paise)::bigint AS gst_paise,
       e.input_credit, e.reverse_charge, (e.recurring_id IS NOT NULL)::boolean AS recurring,
       COALESCE(cr.state, '')::text AS credit_state, cr.gstr2b_month, COALESCE(cr.set_by_name, '')::text AS credit_by
FROM finance.expenses e
LEFT JOIN finance.expense_credit cr ON cr.expense_id = e.id
WHERE e.id = sqlc.arg(id)::uuid;

-- name: SetExpenseCredit :exec
INSERT INTO finance.expense_credit (expense_id, state, gstr2b_month, set_by, set_by_name)
VALUES (sqlc.arg(expense_id)::uuid, sqlc.arg(state)::text, sqlc.narg(gstr2b_month)::date, sqlc.narg(set_by)::uuid, sqlc.arg(set_by_name)::text)
ON CONFLICT (expense_id) DO UPDATE
SET state = EXCLUDED.state, gstr2b_month = EXCLUDED.gstr2b_month, set_by = EXCLUDED.set_by, set_by_name = EXCLUDED.set_by_name, set_at = now();

-- name: ClearExpenseCredit :exec
DELETE FROM finance.expense_credit WHERE expense_id = sqlc.arg(expense_id)::uuid;
