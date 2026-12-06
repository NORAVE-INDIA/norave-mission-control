-- Purchase orders (Phase 12a): orders to vendors, their lines, and what the form picks from.

-- name: ListPurchaseOrders :many
-- POs newest first, by state ("" every one), a vendor ("" every one) and a search on the number, the vendor or a product.
SELECT p.id::text AS id, p.number, p.state, v.name AS vendor_name, COALESCE(to_char(p.expected_on, 'YYYY-MM-DD'), '')::text AS expected_on,
       COALESCE(pr.name, '')::text AS batch_product, COALESCE(b.number, 0)::int AS batch_number,
       (SELECT count(*) FROM finance.purchase_order_lines l WHERE l.po_id = p.id)::int AS lines,
       (SELECT COALESCE(sum(l.quantity), 0) FROM finance.purchase_order_lines l WHERE l.po_id = p.id)::int AS pieces,
       (SELECT COALESCE(sum(l.quantity::bigint * l.price_paise), 0) FROM finance.purchase_order_lines l WHERE l.po_id = p.id)::bigint AS value_paise,
       p.created_at
FROM finance.purchase_orders p
JOIN finance.vendors v ON v.id = p.vendor_id
LEFT JOIN catalog.batches b ON b.id = p.batch_id
LEFT JOIN catalog.products pr ON pr.id = b.product_id
WHERE (sqlc.arg(state)::text = '' OR p.state = sqlc.arg(state)::text)
  AND (sqlc.arg(vendor_id)::text = '' OR p.vendor_id::text = sqlc.arg(vendor_id)::text)
  AND (sqlc.arg(q)::text = '' OR p.number = sqlc.arg(number)::int
       OR v.name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR EXISTS (SELECT 1 FROM finance.purchase_order_lines l JOIN catalog.variants vr ON vr.id = l.variant_id
                  JOIN catalog.products lp ON lp.id = vr.product_id
                  WHERE l.po_id = p.id AND lp.name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'))
ORDER BY p.created_at DESC, p.id DESC
LIMIT sqlc.arg(lim)::int OFFSET sqlc.arg(off)::int;

-- name: CountPurchaseOrders :one
SELECT count(*)::int
FROM finance.purchase_orders p
JOIN finance.vendors v ON v.id = p.vendor_id
WHERE (sqlc.arg(state)::text = '' OR p.state = sqlc.arg(state)::text)
  AND (sqlc.arg(vendor_id)::text = '' OR p.vendor_id::text = sqlc.arg(vendor_id)::text)
  AND (sqlc.arg(q)::text = '' OR p.number = sqlc.arg(number)::int
       OR v.name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR EXISTS (SELECT 1 FROM finance.purchase_order_lines l JOIN catalog.variants vr ON vr.id = l.variant_id
                  JOIN catalog.products lp ON lp.id = vr.product_id
                  WHERE l.po_id = p.id AND lp.name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'));

-- name: GetPurchaseOrder :one
SELECT p.id::text AS id, p.number, p.state, p.vendor_id::text AS vendor_id, v.name AS vendor_name, v.active AS vendor_active,
       (v.gstin IS NOT NULL AND v.gstin <> '')::bool AS vendor_registered,
       COALESCE(p.batch_id::text, '')::text AS batch_id, COALESCE(b.product_id::text, '')::text AS batch_product_id,
       COALESCE(pr.name, '')::text AS batch_product, COALESCE(b.number, 0)::int AS batch_number, COALESCE(b.state, '')::text AS batch_state,
       COALESCE(to_char(p.expected_on, 'YYYY-MM-DD'), '')::text AS expected_on, p.note,
       p.ordered_at, COALESCE(p.ordered_by_name, '')::text AS ordered_by_name, COALESCE(p.end_reason, '')::text AS end_reason,
       p.ended_at, COALESCE(p.ended_by_name, '')::text AS ended_by_name, p.version, p.created_by_name, p.created_at,
       p.updated_by_name, p.updated_at
FROM finance.purchase_orders p
JOIN finance.vendors v ON v.id = p.vendor_id
LEFT JOIN catalog.batches b ON b.id = p.batch_id
LEFT JOIN catalog.products pr ON pr.id = b.product_id
WHERE p.id = sqlc.arg(id)::uuid;

-- name: PurchaseOrderLines :many
SELECT l.variant_id::text AS variant_id, vr.product_id::text AS product_id, pr.name AS product_name, vr.sku, vr.size, vr.colour,
       l.quantity, l.price_paise,
       (SELECT COALESCE(sum(r.quantity), 0) FROM finance.purchase_order_receipts r WHERE r.po_id = l.po_id AND r.variant_id = l.variant_id)::int AS received
FROM finance.purchase_order_lines l
JOIN catalog.variants vr ON vr.id = l.variant_id
JOIN catalog.products pr ON pr.id = vr.product_id
WHERE l.po_id = sqlc.arg(po_id)::uuid
ORDER BY l.position;

-- name: LockPurchaseOrder :one
SELECT id::text AS id, number, state, vendor_id::text AS vendor_id, COALESCE(batch_id::text, '')::text AS batch_id,
       COALESCE(to_char(expected_on, 'YYYY-MM-DD'), '')::text AS expected_on, version
FROM finance.purchase_orders
WHERE id = sqlc.arg(id)::uuid
FOR UPDATE;

-- name: InsertPurchaseOrder :one
INSERT INTO finance.purchase_orders (vendor_id, batch_id, expected_on, note, created_by, created_by_name, updated_by_name)
VALUES (sqlc.arg(vendor_id)::uuid, sqlc.narg(batch_id)::uuid, sqlc.narg(expected_on)::date, sqlc.arg(note)::text,
        sqlc.narg(created_by)::uuid, sqlc.arg(by_name)::text, sqlc.arg(by_name)::text)
RETURNING id::text AS id, number;

-- name: UpdatePurchaseOrderDraft :execrows
UPDATE finance.purchase_orders
SET vendor_id = sqlc.arg(vendor_id)::uuid, batch_id = sqlc.narg(batch_id)::uuid, expected_on = sqlc.narg(expected_on)::date,
    note = sqlc.arg(note)::text, updated_by_name = sqlc.arg(by_name)::text, version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)::int AND state = 'draft';

-- name: ClearPurchaseOrderLines :exec
DELETE FROM finance.purchase_order_lines WHERE po_id = sqlc.arg(po_id)::uuid;

-- name: AddPurchaseOrderLine :exec
INSERT INTO finance.purchase_order_lines (po_id, variant_id, position, quantity, price_paise)
VALUES (sqlc.arg(po_id)::uuid, sqlc.arg(variant_id)::uuid, sqlc.arg(position)::int, sqlc.arg(quantity)::int, sqlc.arg(price_paise)::bigint);

-- name: OrderPurchaseOrder :execrows
UPDATE finance.purchase_orders
SET state = 'ordered', ordered_at = now(), ordered_by_name = sqlc.arg(by_name)::text, updated_by_name = sqlc.arg(by_name)::text, version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)::int AND state = 'draft';

-- name: CancelPurchaseOrder :execrows
UPDATE finance.purchase_orders
SET state = 'cancelled', end_reason = sqlc.arg(reason)::text, ended_at = now(), ended_by_name = sqlc.arg(by_name)::text,
    updated_by_name = sqlc.arg(by_name)::text, version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)::int AND state IN ('draft', 'ordered');

-- name: PurchaseSizes :many
-- Every size a PO may order (active sizes of products not deleted or archived, plus the ones asked for by id, such as a
-- draft's own lines since archived), with the price a new line starts at: the size's last price on an order sent to a maker, else its purchase
-- cost now (11b), else -1; and the vendor of that cost.
SELECT vr.id::text AS variant_id, vr.product_id::text AS product_id, pr.name AS product_name, vr.sku, vr.size, vr.colour,
       (vr.status = 'active' AND pr.status <> 'archived')::boolean AS orderable,
       COALESCE((SELECT l.price_paise FROM finance.purchase_order_lines l JOIN finance.purchase_orders p ON p.id = l.po_id
                 WHERE l.variant_id = vr.id AND p.state IN ('ordered', 'received', 'closed_short') ORDER BY p.created_at DESC LIMIT 1),
                (SELECT c.cost_paise FROM finance.variant_costs c WHERE c.variant_id = vr.id AND c.ends_on IS NULL AND c.replaced_at IS NULL),
                -1)::bigint AS start_price,
       COALESCE((SELECT c.vendor_id::text FROM finance.variant_costs c WHERE c.variant_id = vr.id AND c.ends_on IS NULL AND c.replaced_at IS NULL), '')::text AS cost_vendor_id
FROM catalog.variants vr
JOIN catalog.products pr ON pr.id = vr.product_id
WHERE pr.deleted_at IS NULL
  AND ((vr.status = 'active' AND pr.status <> 'archived') OR vr.id = ANY(sqlc.arg(also)::uuid[]))
-- The sizes asked for come first, so the limit never drops a draft's own line. shortcut: at most 2000 sizes offered;
-- a few hundred today, search the sizes instead when the catalogue passes that.
ORDER BY (vr.id = ANY(sqlc.arg(also)::uuid[])) DESC, pr.name, vr.position, vr.sku
LIMIT 2000;

-- name: PurchaseBatches :many
-- Batches a PO may fill: not dispatched or called off, with no live PO but this one.
SELECT b.id::text AS id, b.product_id::text AS product_id, pr.name AS product_name, b.number, b.state
FROM catalog.batches b
JOIN catalog.products pr ON pr.id = b.product_id
WHERE b.state NOT IN ('dispatched', 'called_off')
  AND NOT EXISTS (SELECT 1 FROM finance.purchase_orders p WHERE p.batch_id = b.id AND p.state <> 'cancelled' AND p.id::text <> sqlc.arg(self)::text)
ORDER BY pr.name, b.number DESC
LIMIT 500;

-- name: PurchaseBatch :one
-- The batch a PO names, read again when saving it.
SELECT b.id::text AS id, b.product_id::text AS product_id, b.state
FROM catalog.batches b
WHERE b.id = sqlc.arg(id)::uuid;

-- name: PurchaseVendor :one
SELECT id::text AS id, name, active FROM finance.vendors WHERE id = sqlc.arg(id)::uuid;

-- name: PurchaseOrdersOfVendor :many
-- A vendor's POs for its page, newest first.
SELECT p.id::text AS id, p.number, p.state, COALESCE(to_char(p.expected_on, 'YYYY-MM-DD'), '')::text AS expected_on,
       (SELECT COALESCE(sum(l.quantity), 0) FROM finance.purchase_order_lines l WHERE l.po_id = p.id)::int AS pieces
FROM finance.purchase_orders p
WHERE p.vendor_id = sqlc.arg(vendor_id)::uuid
ORDER BY p.created_at DESC
LIMIT 50;

-- name: PurchaseOrderOfBatch :one
-- The live PO a batch names on its page, with its vendor (Go ahead takes the maker from it).
SELECT p.id::text AS id, p.number, p.state, v.name AS vendor_name, v.id::text AS vendor_id,
       (SELECT COALESCE(sum(l.quantity::bigint * l.price_paise), 0) FROM finance.purchase_order_lines l WHERE l.po_id = p.id)::bigint AS value_paise
FROM finance.purchase_orders p
JOIN finance.vendors v ON v.id = p.vendor_id
WHERE p.batch_id = sqlc.arg(batch_id)::uuid AND p.state <> 'cancelled';

-- name: LockPurchaseOrderOfBatch :one
-- The batch's live PO, locked (after the batch row: the lock order is the batch, then its PO).
SELECT p.id::text AS id, p.number, p.state FROM finance.purchase_orders p
WHERE p.batch_id = sqlc.arg(batch_id)::uuid AND p.state <> 'cancelled'
FOR UPDATE;

-- name: OrderBatchPurchaseOrder :exec
-- Go ahead on a batch sends its draft PO to the maker, ready by the batch's dispatch day when it had no day of its own
-- (or one already gone by).
UPDATE finance.purchase_orders
SET state = 'ordered', ordered_at = now(), ordered_by_name = sqlc.arg(by_name)::text, updated_by_name = sqlc.arg(by_name)::text,
    expected_on = CASE WHEN expected_on IS NULL OR expected_on < (now() AT TIME ZONE 'Asia/Kolkata')::date
                       THEN sqlc.arg(dispatch_by)::date ELSE expected_on END,
    version = version + 1
WHERE id = sqlc.arg(id)::uuid AND state = 'draft';

-- name: InsertPurchaseReceipt :execrows
-- One size received; a save retried with the same key, or a batch arriving twice, adds nothing.
INSERT INTO finance.purchase_order_receipts (po_id, variant_id, quantity, source, request_key, received_by, received_by_name)
VALUES (sqlc.arg(po_id)::uuid, sqlc.arg(variant_id)::uuid, sqlc.arg(quantity)::int, sqlc.arg(source)::text, sqlc.narg(request_key)::uuid,
        sqlc.narg(received_by)::uuid, sqlc.arg(received_by_name)::text)
ON CONFLICT DO NOTHING;

-- name: PurchaseReceiptsOfKey :many
-- What a save with this key already received (a retried save answers the same).
SELECT variant_id::text AS variant_id, quantity FROM finance.purchase_order_receipts
WHERE po_id = sqlc.arg(po_id)::uuid AND request_key = sqlc.arg(request_key)::uuid;

-- name: MarkPurchaseReceived :exec
-- Every piece in (or the batch arrived): the PO is received.
UPDATE finance.purchase_orders
SET state = 'received', updated_by_name = sqlc.arg(by_name)::text, version = version + 1
WHERE id = sqlc.arg(id)::uuid AND state = 'ordered';

-- name: ClosePurchaseOrderShort :execrows
UPDATE finance.purchase_orders
SET state = 'closed_short', end_reason = sqlc.arg(reason)::text, ended_at = now(), ended_by_name = sqlc.arg(by_name)::text,
    updated_by_name = sqlc.arg(by_name)::text, version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)::int AND state = 'ordered';

-- name: ExpensePurchasePicks :many
-- The orders an expense may name (12b2), newest first: every one but the cancelled.
SELECT p.id::text AS id, p.number, p.state, v.name AS vendor_name
FROM finance.purchase_orders p
JOIN finance.vendors v ON v.id = p.vendor_id
WHERE p.state <> 'cancelled'
ORDER BY p.created_at DESC
LIMIT 200;

-- name: PurchaseOrderState :one
SELECT state FROM finance.purchase_orders WHERE id = sqlc.arg(id)::uuid;

-- name: PurchaseOrderExpenses :many
-- The recorded expenses that name an order (12b2): the goods and the freight and packing. Freight and packing count
-- before GST only when that GST can be claimed back (the bill shows it, the seller's GSTIN, credit not blocked by its
-- category or by hand); otherwise the GST is a real cost and the whole bill counts.
SELECT e.id::text AS id, e.expense_date, e.vendor_name, e.purchase_part::text AS part, e.total_paise,
       (CASE WHEN e.taxable_paise > 0 AND e.input_credit = 'eligible' AND e.vendor_gstin IS NOT NULL
                  AND NOT EXISTS (SELECT 1 FROM finance.expense_credit cr WHERE cr.expense_id = e.id AND cr.state = 'blocked')
             THEN e.taxable_paise ELSE e.total_paise END)::bigint AS cost_paise
FROM finance.expenses e
WHERE e.purchase_order_id = sqlc.arg(po_id)::uuid AND e.status = 'recorded'
ORDER BY e.expense_date, e.created_at;

-- name: RunningLow :many
-- Ready to ship sizes of live products at or under their low stock line (12c): what is free to sell now (on hand less live holds), the
-- line, pieces sold in the last 30 days (less those put back by a cancelled or returned order), pieces still to come on
-- ordered POs, the maker of the size's last PO sent to a maker (else of its purchase cost, 11b), each only when that
-- vendor is on, and the price of that last sent order, else the purchase cost (-1 when none).
WITH low AS (
  SELECT v.id, v.product_id, v.sku, v.size, v.colour, v.position, v.low_stock_threshold AS line,
         greatest(v.stock_on_hand - COALESCE((SELECT sum(sr.quantity) FROM catalog.stock_reservations sr
                                              WHERE sr.variant_id = v.id AND sr.status = 'active' AND sr.expires_at > now()), 0), 0)::int AS available
  FROM catalog.variants v
  JOIN catalog.products p ON p.id = v.product_id
  WHERE v.status = 'active' AND p.deleted_at IS NULL AND p.status = 'active' AND p.sell_state = 'ready'
), maker AS (
  SELECT low.*,
         -- A draft left lying about never picks the maker; a switched off one falls back to the cost's maker.
         COALESCE((SELECT CASE WHEN ov.active THEN o.vendor_id END
                   FROM finance.purchase_order_lines l JOIN finance.purchase_orders o ON o.id = l.po_id JOIN finance.vendors ov ON ov.id = o.vendor_id
                   WHERE l.variant_id = low.id AND o.state IN ('ordered', 'received', 'closed_short') ORDER BY o.created_at DESC LIMIT 1),
                  (SELECT c.vendor_id FROM finance.variant_costs c JOIN finance.vendors cv ON cv.id = c.vendor_id AND cv.active
                   WHERE c.variant_id = low.id AND c.ends_on IS NULL AND c.replaced_at IS NULL)) AS vendor_id
  FROM low WHERE low.available <= low.line
)
SELECT m.id::text AS variant_id, m.product_id::text AS product_id, p.name AS product_name, m.sku, m.size, m.colour,
       m.line::int AS line, m.available,
       greatest(COALESCE((SELECT -sum(sm.delta) FROM catalog.stock_movements sm
                          WHERE sm.variant_id = m.id AND sm.created_at >= now() - interval '30 days'
                            AND (sm.reason = 'sale' OR (sm.reason IN ('restock', 'return') AND EXISTS (
                              -- only what undoes a sale inside the same 30 days
                              SELECT 1 FROM catalog.stock_movements s2 WHERE s2.reservation_id = sm.reservation_id AND s2.reason = 'sale'
                                AND s2.created_at >= now() - interval '30 days')))), 0), 0)::int AS sold_30,
       COALESCE((SELECT sum(greatest(l.quantity - COALESCE((SELECT sum(r.quantity) FROM finance.purchase_order_receipts r
                                                            WHERE r.po_id = l.po_id AND r.variant_id = l.variant_id), 0), 0))
                 FROM finance.purchase_order_lines l JOIN finance.purchase_orders o ON o.id = l.po_id
                 WHERE l.variant_id = m.id AND o.state = 'ordered'), 0)::int AS on_order,
       COALESCE(vd.id::text, '')::text AS vendor_id, COALESCE(vd.name, '')::text AS vendor_name,
       COALESCE((SELECT l.price_paise FROM finance.purchase_order_lines l JOIN finance.purchase_orders o ON o.id = l.po_id
                 WHERE l.variant_id = m.id AND o.state IN ('ordered', 'received', 'closed_short') ORDER BY o.created_at DESC LIMIT 1),
                (SELECT c.cost_paise FROM finance.variant_costs c WHERE c.variant_id = m.id AND c.ends_on IS NULL AND c.replaced_at IS NULL),
                -1)::bigint AS start_price
FROM maker m
JOIN catalog.products p ON p.id = m.product_id
LEFT JOIN finance.vendors vd ON vd.id = m.vendor_id AND vd.active
-- One maker's sizes together, the sizes without one last. shortcut: at most 500 sizes; a few dozen are ever low.
ORDER BY (vd.id IS NULL), vd.name, vd.id, p.name, m.position, m.sku
LIMIT 500;
