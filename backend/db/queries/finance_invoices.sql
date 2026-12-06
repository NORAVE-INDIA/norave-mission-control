-- GST invoices (S6d).

-- name: InsertInvoice :one
INSERT INTO finance.invoices (
  source, reference, invoice_date, buyer_name, buyer_gstin, buyer_phone, buyer_email,
  bill_line1, bill_line2, bill_city, bill_pincode, bill_state,
  ship_same, ship_name, ship_line1, ship_line2, ship_city, ship_pincode, ship_state, place_of_supply, notes,
  interstate, taxable_paise, cgst_paise, sgst_paise, igst_paise, total_paise, amount_words,
  created_by, created_by_name, updated_by_name)
VALUES (
  sqlc.arg(source), sqlc.arg(reference), sqlc.narg(invoice_date), sqlc.arg(buyer_name), sqlc.arg(buyer_gstin), sqlc.arg(buyer_phone), sqlc.arg(buyer_email),
  sqlc.arg(bill_line1), sqlc.arg(bill_line2), sqlc.arg(bill_city), sqlc.arg(bill_pincode), sqlc.arg(bill_state),
  sqlc.arg(ship_same), sqlc.arg(ship_name), sqlc.arg(ship_line1), sqlc.arg(ship_line2), sqlc.arg(ship_city), sqlc.arg(ship_pincode), sqlc.arg(ship_state),
  sqlc.arg(place_of_supply), sqlc.arg(notes),
  sqlc.arg(interstate), sqlc.arg(taxable_paise), sqlc.arg(cgst_paise), sqlc.arg(sgst_paise), sqlc.arg(igst_paise), sqlc.arg(total_paise), sqlc.arg(amount_words),
  sqlc.narg(created_by), sqlc.arg(created_by_name), sqlc.arg(created_by_name))
RETURNING id;

-- name: UpdateInvoiceDraft :execrows
UPDATE finance.invoices SET
  source = sqlc.arg(source), reference = sqlc.arg(reference), invoice_date = sqlc.narg(invoice_date),
  buyer_name = sqlc.arg(buyer_name), buyer_gstin = sqlc.arg(buyer_gstin), buyer_phone = sqlc.arg(buyer_phone), buyer_email = sqlc.arg(buyer_email),
  bill_line1 = sqlc.arg(bill_line1), bill_line2 = sqlc.arg(bill_line2), bill_city = sqlc.arg(bill_city), bill_pincode = sqlc.arg(bill_pincode), bill_state = sqlc.arg(bill_state),
  ship_same = sqlc.arg(ship_same), ship_name = sqlc.arg(ship_name), ship_line1 = sqlc.arg(ship_line1), ship_line2 = sqlc.arg(ship_line2),
  ship_city = sqlc.arg(ship_city), ship_pincode = sqlc.arg(ship_pincode), ship_state = sqlc.arg(ship_state),
  place_of_supply = sqlc.arg(place_of_supply), notes = sqlc.arg(notes),
  interstate = sqlc.arg(interstate), taxable_paise = sqlc.arg(taxable_paise), cgst_paise = sqlc.arg(cgst_paise), sgst_paise = sqlc.arg(sgst_paise),
  igst_paise = sqlc.arg(igst_paise), total_paise = sqlc.arg(total_paise), amount_words = sqlc.arg(amount_words),
  updated_by_name = sqlc.arg(updated_by_name), updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'draft';

-- name: LockInvoice :one
SELECT * FROM finance.invoices WHERE id = $1 FOR UPDATE;

-- name: GetInvoice :one
SELECT * FROM finance.invoices WHERE id = $1;

-- name: ListInvoiceLines :many
SELECT * FROM finance.invoice_lines WHERE invoice_id = $1 ORDER BY position;

-- name: DeleteInvoiceLines :exec
DELETE FROM finance.invoice_lines WHERE invoice_id = $1;

-- name: InsertInvoiceLine :exec
INSERT INTO finance.invoice_lines (
  invoice_id, position, product_id, variant_id, sku, description, hsn, quantity, unit, price_paise, discount_paise,
  base_rate_bp, over_rate_bp, band_limit_paise, rate_bp, taxable_paise, cgst_paise, sgst_paise, igst_paise, total_paise)
VALUES (
  sqlc.arg(invoice_id), sqlc.arg(position), sqlc.narg(product_id), sqlc.narg(variant_id), sqlc.arg(sku), sqlc.arg(description), sqlc.arg(hsn),
  sqlc.arg(quantity), sqlc.arg(unit), sqlc.arg(price_paise), sqlc.arg(discount_paise),
  sqlc.arg(base_rate_bp), sqlc.narg(over_rate_bp), sqlc.narg(band_limit_paise), sqlc.arg(rate_bp),
  sqlc.arg(taxable_paise), sqlc.arg(cgst_paise), sqlc.arg(sgst_paise), sqlc.arg(igst_paise), sqlc.arg(total_paise));

-- name: EnsureInvoiceCounter :exec
INSERT INTO finance.invoice_counters (prefix, fy) VALUES ($1, $2) ON CONFLICT (prefix, fy) DO NOTHING;

-- name: TakeInvoiceNumber :one
-- Locks the series row until the transaction ends, so two issues in parallel get consecutive numbers and a
-- failed issue gives its number back.
UPDATE finance.invoice_counters SET next_number = next_number + 1
WHERE prefix = $1 AND fy = $2
RETURNING (next_number - 1)::int AS taken;

-- name: LastIssuedInvoiceDate :one
-- The newest date in the series this year, so a back dated invoice never jumps ahead of one already issued.
SELECT COALESCE(max(invoice_date), '0001-01-01'::date)::date AS last_date FROM finance.invoices
WHERE prefix = $1 AND fy = $2 AND status IN ('issued', 'cancelled');

-- name: IssuedForReference :one
SELECT id, number, total_paise FROM finance.invoices
WHERE lower(reference) = lower(sqlc.arg(reference)::text) AND status = 'issued' AND id <> sqlc.arg(id)
LIMIT 1;

-- name: IssueInvoice :execrows
UPDATE finance.invoices SET
  status = 'issued', number = sqlc.arg(number), prefix = sqlc.arg(prefix), fy = sqlc.arg(fy), seq = sqlc.arg(seq),
  invoice_date = sqlc.arg(invoice_date), seller_profile_id = sqlc.arg(seller_profile_id), seller = sqlc.arg(seller),
  interstate = sqlc.arg(interstate), taxable_paise = sqlc.arg(taxable_paise), cgst_paise = sqlc.arg(cgst_paise),
  sgst_paise = sqlc.arg(sgst_paise), igst_paise = sqlc.arg(igst_paise), total_paise = sqlc.arg(total_paise),
  amount_words = sqlc.arg(amount_words), issued_by = sqlc.narg(issued_by), issued_by_name = sqlc.arg(issued_by_name),
  issued_at = now(), updated_by_name = sqlc.arg(issued_by_name), updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'draft';

-- name: CancelInvoice :execrows
UPDATE finance.invoices SET
  status = 'cancelled', cancel_reason = sqlc.arg(reason), cancelled_by = sqlc.narg(cancelled_by),
  cancelled_by_name = sqlc.arg(cancelled_by_name), cancelled_at = now()
WHERE id = sqlc.arg(id) AND status = 'issued';

-- name: DiscardInvoice :execrows
UPDATE finance.invoices SET status = 'discarded', updated_by_name = sqlc.arg(updated_by_name), updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'draft';

-- name: InsertInvoiceEvent :exec
INSERT INTO finance.invoice_events (invoice_id, kind, detail, actor_id, actor_name)
VALUES (sqlc.arg(invoice_id), sqlc.arg(kind), sqlc.arg(detail), sqlc.narg(actor_id), sqlc.arg(actor_name));

-- name: ListInvoiceEvents :many
SELECT id, kind, detail, actor_name, created_at FROM finance.invoice_events
WHERE invoice_id = $1 ORDER BY created_at DESC, id DESC LIMIT 100;

-- name: ListInvoices :many
-- One search box: q matches the number, the order or Amazon order number, the buyer's name or email, a SKU on
-- a line, the phone (last 10 digits, worked out by the caller) or the amount (worked out by the caller). Discarded
-- drafts only show when asked for. pattern is q with %, _ and \ escaped.
SELECT i.id, i.status, i.source, i.reference, i.number, i.invoice_date, i.buyer_name, i.total_paise,
       i.created_at, i.updated_at, i.issued_at, i.interstate,
       count(*) OVER ()::bigint AS total
FROM finance.invoices i
WHERE ((sqlc.arg(status)::text = '' AND i.status <> 'discarded') OR i.status = sqlc.arg(status)::text)
  AND (sqlc.narg(date_from)::date IS NULL OR i.invoice_date >= sqlc.narg(date_from)::date)
  AND (sqlc.narg(date_to)::date IS NULL OR i.invoice_date <= sqlc.narg(date_to)::date)
  AND (sqlc.arg(q)::text = ''
    OR i.number ILIKE '%' || sqlc.arg(pattern)::text || '%'
    OR (i.reference <> '' AND i.reference ILIKE '%' || sqlc.arg(pattern)::text || '%')
    OR i.buyer_name ILIKE '%' || sqlc.arg(pattern)::text || '%'
    OR (i.buyer_email <> '' AND lower(i.buyer_email) = lower(sqlc.arg(q)::text))
    OR (sqlc.arg(phone)::text <> '' AND i.buyer_phone = sqlc.arg(phone)::text)
    OR (sqlc.narg(amount)::bigint IS NOT NULL AND i.total_paise = sqlc.narg(amount)::bigint)
    OR EXISTS (SELECT 1 FROM finance.invoice_lines l WHERE l.invoice_id = i.id AND l.sku <> '' AND lower(l.sku) = lower(sqlc.arg(q)::text)))
ORDER BY COALESCE(i.issued_at, i.updated_at) DESC, i.id DESC
LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(page_offset);

-- name: InvoiceProducts :many
-- Sizes to put on an invoice: name, size, SKU, today's price (0 when it has none yet), HSN, unit and GST rule. Draft products
-- are included (an invoice can be for anything sold), archived sizes and deleted products are not.
SELECT p.id AS product_id, p.name AS product_name, p.status AS product_status, p.hsn_code,
       p.gst_rate_bp, p.gst_over_rate_bp, p.gst_band_limit_paise, p.net_quantity_unit,
       v.id AS variant_id, v.sku, v.size, v.colour,
       COALESCE(ep.price_paise, v.price_paise, 0)::bigint AS price_paise
FROM catalog.products p
JOIN catalog.variants v ON v.product_id = p.id AND v.status = 'active'
LEFT JOIN LATERAL catalog.effective_price(v.id, now()) AS ep(price_paise, mrp_paise, kind, starts_at, ends_at) ON true
WHERE p.deleted_at IS NULL AND p.status <> 'archived'
  AND (sqlc.arg(pattern)::text = '' OR p.name ILIKE '%' || sqlc.arg(pattern)::text || '%' OR v.sku ILIKE '%' || sqlc.arg(pattern)::text || '%')
ORDER BY p.name, p.id, v.position
LIMIT 40;

-- name: SetInvoicePDF :execrows
-- The printed copy is kept once, while the invoice is issued; the guard refuses any later change to it.
UPDATE finance.invoices SET pdf_key = sqlc.arg(pdf_key), pdf_sha256 = sqlc.arg(pdf_sha256)
WHERE id = sqlc.arg(id) AND status = 'issued' AND pdf_key IS NULL;

-- name: CountInvoiceEventsSince :one
SELECT count(*) FROM finance.invoice_events
WHERE invoice_id = sqlc.arg(invoice_id) AND kind = sqlc.arg(kind) AND created_at > sqlc.arg(since);

-- name: InvoiceForOrder :one
-- An order's invoice (13c-1): the issued one, else the one cancelled last. Drafts are not the order's invoice.
SELECT id, number, status, total_paise, interstate FROM finance.invoices
WHERE lower(reference) = lower(sqlc.arg(reference)::text) AND status IN ('issued', 'cancelled')
ORDER BY (status = 'issued') DESC, created_at DESC
LIMIT 1;

-- name: SaveInvoiceCopy :exec
-- The shopper's copy of an order's invoice (13c-3), kept once while it is issued; the store reads it.
INSERT INTO finance.invoice_copies (invoice_id, pdf)
SELECT i.id, sqlc.arg(pdf)::bytea FROM finance.invoices i
WHERE i.id = sqlc.arg(id) AND i.status = 'issued' AND i.source = 'order'
ON CONFLICT (invoice_id) DO NOTHING;

-- name: OrderInvoiceWithoutCopy :one
-- The order's issued invoice when the shopper's copy is still missing (no row when there is nothing to do).
SELECT i.id FROM finance.invoices i
WHERE lower(i.reference) = lower(sqlc.arg(reference)::text) AND i.status = 'issued' AND i.source = 'order'
  AND NOT EXISTS (SELECT 1 FROM finance.invoice_copies c WHERE c.invoice_id = i.id);

-- name: CopyLineBarcodes :exec
-- Copies each line's size barcode onto the line, just before the invoice is issued (Phase 3).
UPDATE finance.invoice_lines l SET barcode = b.code
  FROM catalog.barcodes b
 WHERE l.invoice_id = sqlc.arg(invoice_id) AND b.variant_id = l.variant_id AND b.status = 'active';
