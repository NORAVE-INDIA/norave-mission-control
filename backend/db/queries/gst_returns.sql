-- GST returns (13c-6): a month's papers as GSTR-1 and GSTR-3B ask for them. Invoices count by their invoice date,
-- vouchers by the day they were made; the month is [from, to). Read only. An invoice is read as it stood when the
-- month ended: one cancelled in a later month still counts here, so a filed month never changes afterwards.

-- name: GstReturnLines :many
-- Every line of the invoices issued in the month and not cancelled by its end, with its invoice, in series order.
SELECT i.number, i.invoice_date, i.buyer_name, i.buyer_gstin, i.place_of_supply, i.interstate, i.total_paise AS invoice_paise,
       l.hsn, l.description, l.unit, l.quantity, l.rate_bp, l.taxable_paise, l.cgst_paise, l.sgst_paise, l.igst_paise, l.total_paise
FROM finance.invoices i
JOIN finance.invoice_lines l ON l.invoice_id = i.id
WHERE (i.status = 'issued' OR (i.status = 'cancelled' AND i.cancelled_at >= (sqlc.arg(to_day)::date::timestamp AT TIME ZONE 'Asia/Kolkata')))
  AND i.invoice_date >= sqlc.arg(from_day)::date AND i.invoice_date < sqlc.arg(to_day)::date
ORDER BY i.prefix, i.fy, i.seq, l.position;

-- name: GstReturnInvoiceSeries :many
-- Table 13, invoices: each series used in the month, first and last number, how many and how many were cancelled.
SELECT (array_agg(i.number ORDER BY i.seq))[1]::text AS first_number,
       (array_agg(i.number ORDER BY i.seq DESC))[1]::text AS last_number,
       count(*)::int AS total,
       count(*) FILTER (WHERE i.status = 'cancelled' AND i.cancelled_at < (sqlc.arg(to_day)::date::timestamp AT TIME ZONE 'Asia/Kolkata'))::int AS cancelled
FROM finance.invoices i
WHERE i.status IN ('issued', 'cancelled') AND i.invoice_date >= sqlc.arg(from_day)::date AND i.invoice_date < sqlc.arg(to_day)::date
GROUP BY i.prefix, i.fy
ORDER BY i.prefix, i.fy;

-- name: GstReturnVoucherSeries :many
-- Table 13, receipt and refund vouchers the store numbered in the month (test orders never take one).
SELECT v.kind, (array_agg(v.number ORDER BY v.seq))[1]::text AS first_number,
       (array_agg(v.number ORDER BY v.seq DESC))[1]::text AS last_number, count(*)::int AS total
FROM commerce.vouchers v
JOIN commerce.orders o ON o.id = v.order_id
WHERE NOT o.is_test AND v.issued_on >= sqlc.arg(from_day)::date AND v.issued_on < sqlc.arg(to_day)::date
GROUP BY v.kind, v.fy
ORDER BY v.kind, v.fy;

-- name: GstReturnCreditLines :many
-- Credit notes dated in the month, each with the lines it credits, in series order: every line of its invoice for a
-- note crediting the whole invoice (13b-3d), only its own pieces for a settled return's note (5b5).
SELECT cn.number AS note_number, cn.note_date, cn.total_paise AS note_paise,
       i.number, i.invoice_date, i.buyer_name, i.buyer_gstin, i.place_of_supply, i.interstate, i.total_paise AS invoice_paise,
       l.hsn, l.description, l.unit, COALESCE(cl.quantity, l.quantity)::int AS quantity, l.rate_bp,
       COALESCE(cl.taxable_paise, l.taxable_paise)::bigint AS taxable_paise, COALESCE(cl.cgst_paise, l.cgst_paise)::bigint AS cgst_paise,
       COALESCE(cl.sgst_paise, l.sgst_paise)::bigint AS sgst_paise, COALESCE(cl.igst_paise, l.igst_paise)::bigint AS igst_paise,
       COALESCE(cl.total_paise, l.total_paise)::bigint AS total_paise
FROM finance.credit_notes cn
JOIN finance.invoices i ON i.id = cn.invoice_id
JOIN finance.invoice_lines l ON l.invoice_id = i.id
LEFT JOIN finance.credit_note_lines cl ON cl.credit_note_id = cn.id AND cl.invoice_line_id = l.id
WHERE cn.note_date >= sqlc.arg(from_day)::date AND cn.note_date < sqlc.arg(to_day)::date
  AND (cn.return_number IS NULL OR cl.id IS NOT NULL)
ORDER BY cn.prefix, cn.fy, cn.seq, l.position;

-- name: GstReturnCreditSeries :many
-- Table 13, credit notes: each series used in the month (never cancelled).
SELECT (array_agg(cn.number ORDER BY cn.seq))[1]::text AS first_number,
       (array_agg(cn.number ORDER BY cn.seq DESC))[1]::text AS last_number, count(*)::int AS total
FROM finance.credit_notes cn
WHERE cn.note_date >= sqlc.arg(from_day)::date AND cn.note_date < sqlc.arg(to_day)::date
GROUP BY cn.prefix, cn.fy
ORDER BY cn.prefix, cn.fy;
