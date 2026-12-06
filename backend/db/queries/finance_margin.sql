-- Contribution margin (Phase 13, step 13b): what each sold line earned once the piece's cost, Razorpay's fee and any
-- refund are taken off. Sales are invoiced sales: an invoice is issued at packing.

-- name: MarginLines :many
-- Every line of the issued invoices dated in the range, with its order and the order line's batch (pre-orders), the
-- invoice's credit note (one per invoice, for the whole of it) and whether its parcel came back (a refunded return).
SELECT i.id::text AS invoice_id, COALESCE(i.number, '')::text AS invoice_number, i.invoice_date::text AS day, i.source,
       i.taxable_paise AS invoice_taxable, i.total_paise AS invoice_total,
       l.id::text AS line_id, COALESCE(l.variant_id::text, '')::text AS variant_id, COALESCE(l.product_id::text, '')::text AS product_id,
       COALESCE(pr.name, '')::text AS product_name, l.description, l.sku, l.quantity,
       l.taxable_paise,
       COALESCE(o.id::text, '')::text AS order_id, COALESCE(o.number, '')::text AS order_number,
       COALESCE(ol.batch_id::text, '')::text AS batch_id,
       COALESCE(cn.taxable_paise, 0)::bigint AS credit_taxable,
       (o.id IS NOT NULL AND EXISTS (SELECT 1 FROM ops.parcel_returns pr WHERE pr.order_id = o.id AND pr.settled_how = 'refunded'))::bool AS came_back
FROM finance.invoices i
JOIN finance.invoice_lines l ON l.invoice_id = i.id
LEFT JOIN commerce.orders o ON i.source = 'order' AND o.number = i.reference
LEFT JOIN commerce.order_lines ol ON ol.order_id = o.id AND ol.variant_id = l.variant_id
LEFT JOIN finance.credit_notes cn ON cn.invoice_id = i.id
LEFT JOIN catalog.products pr ON pr.id = l.product_id
WHERE i.status = 'issued' AND i.invoice_date >= sqlc.arg(from_day)::date AND i.invoice_date <= sqlc.arg(to_day)::date
  AND (sqlc.arg(with_test)::bool OR o.id IS NULL OR NOT o.is_test)
ORDER BY i.invoice_date, i.number, l.position;

-- name: MarginFees :many
-- Razorpay's fee before its GST (the GST may be claimed back) on each order's payments, from Razorpay's own rows (live).
SELECT p.order_id::text AS order_id, sum(r.fee_paise - r.tax_paise)::bigint AS fee_paise
FROM commerce.payments p
JOIN finance.razorpay_rows r ON r.mode = 'live' AND r.type = 'payment' AND r.entity_id = p.provider_payment_id
WHERE p.order_id = ANY(sqlc.arg(order_ids)::uuid[])
GROUP BY p.order_id;

-- name: MarginRefunds :many
-- Money given back on each order (processed refunds, GST included).
SELECT f.order_id::text AS order_id, sum(f.amount_paise)::bigint AS refund_paise
FROM commerce.refunds f
WHERE f.status = 'processed' AND f.order_id = ANY(sqlc.arg(order_ids)::uuid[])
GROUP BY f.order_id;

-- name: MarginBatchOrders :many
-- Each batch's purchase order (at most one that is not cancelled), its cost typed at Go ahead and its pieces, for
-- pre-order lines.
SELECT b.id::text AS batch_id, COALESCE(pr.name, '')::text AS product, b.number,
       COALESCE((SELECT po.id::text FROM finance.purchase_orders po WHERE po.batch_id = b.id AND po.state <> 'cancelled'), '')::text AS po_id,
       COALESCE(b.cost_paise, 0)::bigint AS cost_paise,
       COALESCE((SELECT sum(ol.quantity) FROM commerce.order_lines ol WHERE ol.batch_id = b.id), 0)::int AS pieces
FROM catalog.batches b
LEFT JOIN catalog.products pr ON pr.id = b.product_id
WHERE b.id = ANY(sqlc.arg(batch_ids)::uuid[]);

-- name: MarginSentOrders :many
-- The purchase orders sent to a maker that hold these sizes, oldest first, for the last one sent before a sale.
SELECT po.id::text AS po_id, pl.variant_id::text AS variant_id, po.ordered_at::timestamptz AS ordered_at
FROM finance.purchase_orders po
JOIN finance.purchase_order_lines pl ON pl.po_id = po.id
WHERE pl.variant_id = ANY(sqlc.arg(variant_ids)::uuid[]) AND po.state IN ('ordered', 'received', 'closed_short')
ORDER BY po.ordered_at;

-- name: MarginVariantCosts :many
-- The purchase costs of these sizes with their days (11b), for the cost in force on a sale's day.
SELECT c.variant_id::text AS variant_id, c.cost_paise, c.starts_on::text AS starts_on, COALESCE(c.ends_on::text, '')::text AS ends_on
FROM finance.variant_costs c
WHERE c.variant_id = ANY(sqlc.arg(variant_ids)::uuid[]) AND c.replaced_at IS NULL
ORDER BY c.variant_id, c.starts_on;
