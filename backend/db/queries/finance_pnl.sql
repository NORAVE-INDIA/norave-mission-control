-- Profit and loss by month (Phase 13, step 13c). Months are IST months, keyed YYYY-MM.

-- name: PnlSales :many
-- Sales before GST: every issued invoice by its day (store, Amazon, by hand).
SELECT to_char(i.invoice_date, 'YYYY-MM')::text AS month, sum(i.taxable_paise)::bigint AS sales_paise, count(*)::int AS invoices
FROM finance.invoices i
LEFT JOIN commerce.orders o ON i.source = 'order' AND o.number = i.reference
WHERE i.status = 'issued' AND i.invoice_date >= sqlc.arg(from_day)::date AND i.invoice_date <= sqlc.arg(to_day)::date
  AND (sqlc.arg(with_test)::bool OR o.id IS NULL OR NOT o.is_test)
GROUP BY 1;

-- name: PnlCredits :many
-- Credit notes by their own day: a sale given back in the month the note was issued.
SELECT to_char(cn.note_date, 'YYYY-MM')::text AS month, sum(cn.taxable_paise)::bigint AS credit_paise
FROM finance.credit_notes cn
JOIN finance.invoices i ON i.id = cn.invoice_id
LEFT JOIN commerce.orders o ON i.source = 'order' AND o.number = i.reference
WHERE cn.note_date >= sqlc.arg(from_day)::date AND cn.note_date <= sqlc.arg(to_day)::date
  AND (sqlc.arg(with_test)::bool OR o.id IS NULL OR NOT o.is_test)
GROUP BY 1;

-- name: PnlFees :many
-- Razorpay's fees before their GST (the GST is claimed back), on every live row it reported, refunded payments too:
-- Razorpay keeps its fee on a payment it refunds.
SELECT to_char(r.created_at AT TIME ZONE 'Asia/Kolkata', 'YYYY-MM')::text AS month, sum(r.fee_paise - r.tax_paise)::bigint AS fee_paise
FROM finance.razorpay_rows r
WHERE r.mode = 'live' AND r.created_at >= sqlc.arg(from_at)::timestamptz AND r.created_at < sqlc.arg(to_at)::timestamptz
GROUP BY 1;

-- name: PnlExpenses :many
-- Running costs by month (the bill's day, else the day it was paid) and category: before GST when the bill says the
-- GST may be claimed back (the same rule purchase orders use), else the whole bill. Left out, as they are already in
-- the cost of pieces: anything that names a purchase order (goods, freight, packing) and the Stock purchase category.
SELECT to_char(COALESCE(e.bill_date, e.expense_date), 'YYYY-MM')::text AS month, c.id::text AS category_id, c.name AS category,
       sum(CASE WHEN e.taxable_paise > 0 AND e.input_credit = 'eligible' AND e.vendor_gstin IS NOT NULL
                     AND NOT EXISTS (SELECT 1 FROM finance.expense_credit cr WHERE cr.expense_id = e.id AND cr.state = 'blocked')
                THEN e.taxable_paise ELSE e.total_paise END)::bigint AS cost_paise,
       count(*)::int AS bills,
       bool_or(c.name = 'Marketplace fees' AND lower(e.vendor_name) LIKE '%razorpay%')::bool AS razorpay_bill
FROM finance.expenses e
JOIN finance.expense_categories c ON c.id = e.category_id
WHERE e.status = 'recorded' AND e.purchase_order_id IS NULL AND c.name <> 'Stock purchase'
  AND COALESCE(e.bill_date, e.expense_date) >= sqlc.arg(from_day)::date AND COALESCE(e.bill_date, e.expense_date) <= sqlc.arg(to_day)::date
GROUP BY 1, 2, 3
ORDER BY 1, 5 DESC;

-- name: PnlCashOut :many
-- Money the company paid out by the day it paid (GST included: it left the bank): stock bought (purchase orders and
-- the Stock purchase category) apart from the rest. Expenses a partner paid are not the company's cash.
SELECT to_char(e.expense_date, 'YYYY-MM')::text AS month,
       (e.purchase_order_id IS NOT NULL OR c.name = 'Stock purchase')::bool AS stock,
       sum(e.total_paise)::bigint AS paid_paise
FROM finance.expenses e
JOIN finance.expense_categories c ON c.id = e.category_id
WHERE e.status = 'recorded' AND e.paid_by = 'company'
  AND e.expense_date >= sqlc.arg(from_day)::date AND e.expense_date <= sqlc.arg(to_day)::date
GROUP BY 1, 2;

-- name: PnlCashIn :many
-- Money Razorpay paid into the bank (live payouts it marked processed), by the payout's day.
SELECT to_char(p.created_at AT TIME ZONE 'Asia/Kolkata', 'YYYY-MM')::text AS month, sum(p.amount_paise)::bigint AS paid_paise
FROM finance.razorpay_payouts p
WHERE p.mode = 'live' AND p.status = 'processed'
  AND p.created_at >= sqlc.arg(from_at)::timestamptz AND p.created_at < sqlc.arg(to_at)::timestamptz
GROUP BY 1;
