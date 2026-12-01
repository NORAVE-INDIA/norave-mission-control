-- GST returns (13c-6): a month's papers as GSTR-1 and GSTR-3B ask for them. Invoices count by their invoice date,
-- vouchers by the day they were made; the month is [from, to). Read only.

-- name: GstReturnLines :many
-- Every line of the invoices issued in the month, with its invoice, in series order.
SELECT i.number, i.invoice_date, i.buyer_name, i.buyer_gstin, i.place_of_supply, i.interstate, i.total_paise AS invoice_paise,
       l.hsn, l.description, l.unit, l.quantity, l.rate_bp, l.taxable_paise, l.cgst_paise, l.sgst_paise, l.igst_paise, l.total_paise
FROM finance.invoices i
JOIN finance.invoice_lines l ON l.invoice_id = i.id
WHERE i.status = 'issued' AND i.invoice_date >= sqlc.arg(from_day)::date AND i.invoice_date < sqlc.arg(to_day)::date
ORDER BY i.prefix, i.fy, i.seq, l.position;

-- name: GstReturnInvoiceSeries :many
-- Table 13, invoices: each series used in the month, first and last number, how many and how many were cancelled.
SELECT (array_agg(i.number ORDER BY i.seq))[1]::text AS first_number,
       (array_agg(i.number ORDER BY i.seq DESC))[1]::text AS last_number,
       count(*)::int AS total, count(*) FILTER (WHERE i.status = 'cancelled')::int AS cancelled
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
