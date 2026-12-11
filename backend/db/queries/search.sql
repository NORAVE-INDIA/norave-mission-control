-- The search bar (Phase 1): one short list per kind, close spellings included. word_similarity (pg_trgm, already in
-- every database) forgives a typo or half a word; ILIKE keeps exact parts of codes and emails. pattern is q with LIKE's
-- wildcards escaped. Each list is capped by lim and ordered by how close it matched.
-- shortcut: no trigram indexes, every list scans its table; fine for thousands of rows, add GIN trigram indexes when a
-- table passes about 50,000.

-- name: SearchProducts :many
SELECT p.id::text AS id, p.name, p.status, p.sell_state,
       greatest(word_similarity(sqlc.arg(q)::text, p.name), word_similarity(sqlc.arg(q)::text, p.slug))::float8 AS score
FROM catalog.products p
WHERE p.deleted_at IS NULL
  AND (p.name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR p.slug ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR word_similarity(sqlc.arg(q)::text, p.name) >= 0.45)
ORDER BY score DESC, p.updated_at DESC
LIMIT sqlc.arg(lim)::int;

-- name: SearchSizes :many
-- Sizes found by SKU or barcode, shown under their product.
SELECT v.id::text AS id, p.id::text AS product_id, p.name AS product_name, COALESCE(v.size, '')::text AS size,
       COALESCE(v.colour, '')::text AS colour, v.sku, v.stock_on_hand, COALESCE(b.code, '')::text AS barcode
FROM catalog.variants v
JOIN catalog.products p ON p.id = v.product_id AND p.deleted_at IS NULL
LEFT JOIN catalog.barcodes b ON b.variant_id = v.id AND b.status = 'active'
WHERE v.status = 'active'
  AND (v.sku ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\' OR b.code = sqlc.arg(q)::text)
ORDER BY (b.code = sqlc.arg(q)::text) DESC NULLS LAST, v.sku
LIMIT sqlc.arg(lim)::int;

-- name: SearchOrders :many
-- By number or tracking number (5a5) for everyone who sees orders; by the shopper's name or email only with contact
-- (orders.view_contact).
SELECT o.id::text AS id, o.number, o.status, o.total_paise, o.created_at,
       CASE WHEN sqlc.arg(contact)::bool THEN COALESCE(o.ship_name, '') ELSE '' END::text AS shopper,
       greatest(word_similarity(sqlc.arg(q)::text, o.number), word_similarity(sqlc.arg(q)::text, COALESCE(o.awb, '')),
                CASE WHEN sqlc.arg(contact)::bool THEN word_similarity(sqlc.arg(q)::text, COALESCE(o.ship_name, '')) ELSE 0 END)::float8 AS score
FROM commerce.orders o
WHERE o.status <> 'pending_payment'
  AND (o.number ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR o.awb ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR (sqlc.arg(contact)::bool AND (o.email::text ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
                                        OR word_similarity(sqlc.arg(q)::text, COALESCE(o.ship_name, '')) >= 0.5)))
ORDER BY score DESC, o.created_at DESC
LIMIT sqlc.arg(lim)::int;

-- name: SearchPeople :many
SELECT c.id::text AS id, COALESCE(c.full_name, '')::text AS name, COALESCE(c.email::text, '')::text AS email,
       word_similarity(sqlc.arg(q)::text, COALESCE(c.full_name, ''))::float8 AS score
FROM commerce.customers c
WHERE c.anonymised_at IS NULL
  AND (c.email::text ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR c.full_name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR word_similarity(sqlc.arg(q)::text, COALESCE(c.full_name, '')) >= 0.5
       OR (sqlc.arg(digits)::text <> '' AND c.phone LIKE '%' || sqlc.arg(digits)::text || '%'))
ORDER BY score DESC, c.created_at DESC
LIMIT sqlc.arg(lim)::int;

-- name: SearchInvoices :many
-- Invoices by number (a scanned invoice, or part of one), reference or buyer (Phase 3, step 3c1). Issued ones first.
SELECT i.id::text AS id, COALESCE(i.number, '')::text AS number, i.status, i.buyer_name, COALESCE(i.reference, '')::text AS reference,
       i.total_paise, i.invoice_date
FROM finance.invoices i
WHERE i.status <> 'discarded'
  AND (i.number ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
    OR i.reference ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
    OR i.buyer_name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
    OR word_similarity(sqlc.arg(q)::text, i.buyer_name) >= 0.5)
ORDER BY COALESCE(i.number = sqlc.arg(q)::text, false) DESC, (i.status = 'issued') DESC, i.created_at DESC
LIMIT sqlc.arg(lim)::int;

-- name: SearchSizeCharts :many
-- Size charts by name (Phase 4, step 4a), with how many products use each.
SELECT c.id::text AS id, c.name, c.kind,
       (SELECT count(*) FROM catalog.products p WHERE p.size_chart_id = c.id AND p.deleted_at IS NULL)::int AS products
FROM catalog.size_charts c
WHERE c.name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
   OR word_similarity(sqlc.arg(q)::text, c.name) >= 0.5
ORDER BY (lower(c.name) = lower(sqlc.arg(q)::text)) DESC, lower(c.name)
LIMIT sqlc.arg(lim)::int;

-- name: SearchShareLinks :many
-- Share links by name (Phase 17a), on first, with what each shares.
SELECT s.id::text AS id, s.name, s.kind, COALESCE(c.name, '')::text AS collection_name, s.active,
       (s.active AND (s.ends_at IS NULL OR s.ends_at > now()))::bool AS live
FROM catalog.share_links s
LEFT JOIN catalog.collections c ON c.id = s.collection_id
WHERE s.name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
   OR word_similarity(sqlc.arg(q)::text, s.name) >= 0.5
ORDER BY s.active DESC, (lower(s.name) = lower(sqlc.arg(q)::text)) DESC, s.created_at DESC
LIMIT sqlc.arg(lim)::int;

-- name: SearchDiscountCodes :many
-- Redeem codes by the code (Phase 7e), on first, with what each gives (applies_to 'each': a saving per product) and its creator.
-- A code of a batch (7e2) finds its offer, named by the code that was typed, so "my code does not work" is one search.
SELECT x.id, x.code, x.kind, x.value, x.applies_to, x.active, x.creator, x.batch_size FROM (
  SELECT c.id::text AS id, c.code, c.kind, c.value, c.applies_to, c.active, COALESCE(c.creator, '')::text AS creator, COALESCE(c.batch_size, 0)::int AS batch_size
  FROM catalog.discount_codes c
  WHERE c.code ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
     OR word_similarity(upper(sqlc.arg(q)::text), c.code) >= 0.5
  UNION ALL
  SELECT c.id::text, b.code, c.kind, c.value, c.applies_to, c.active, COALESCE(c.creator, '')::text, 0
  FROM catalog.discount_batch_codes b JOIN catalog.discount_codes c ON c.id = b.offer_id
  WHERE b.code = upper(sqlc.arg(q)::text)
) x
ORDER BY (x.code = upper(sqlc.arg(q)::text)) DESC, x.active DESC, x.code
LIMIT sqlc.arg(lim)::int;

-- name: SearchCreators :many
-- Creators by name (Phase 7e): each name once, however it was typed, with how many codes carry it.
SELECT min(c.creator)::text AS name, count(*)::int AS codes
FROM catalog.discount_codes c
WHERE c.creator IS NOT NULL
  AND (c.creator ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\' OR word_similarity(sqlc.arg(q)::text, c.creator) >= 0.45)
GROUP BY lower(c.creator)
ORDER BY (lower(min(c.creator)) = lower(sqlc.arg(q)::text)) DESC, lower(min(c.creator))
LIMIT sqlc.arg(lim)::int;

-- name: SearchExpenses :many
-- Expenses (Phase 9b) by vendor (close spellings too), bill number or exact amount, newest first; deleted ones never.
SELECT e.id::text AS id, e.vendor_name, e.expense_date, e.total_paise, c.name AS category_name
FROM finance.expenses e
JOIN finance.expense_categories c ON c.id = e.category_id
WHERE e.status = 'recorded'
  AND (e.vendor_name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR word_similarity(sqlc.arg(q)::text, e.vendor_name) >= 0.5
       OR COALESCE(e.bill_number, '') ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR (sqlc.arg(amount)::bigint > 0 AND e.total_paise = sqlc.arg(amount)::bigint))
ORDER BY e.expense_date DESC, e.created_at DESC
LIMIT sqlc.arg(lim)::int;

-- name: SearchVendors :many
-- Vendors (Phase 11a) by name (close spellings too), GSTIN or what they make, active first.
SELECT v.id::text AS id, v.name, COALESCE(v.gstin, '')::text AS gstin, v.makes, v.active
FROM finance.vendors v
WHERE (v.name || ' ' || COALESCE(v.gstin, '') || ' ' || v.makes) ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
   OR word_similarity(sqlc.arg(q)::text, v.name) >= 0.5
ORDER BY v.active DESC, lower(v.name)
LIMIT sqlc.arg(lim)::int;

-- name: SearchPurchaseOrders :many
-- Purchase orders (Phase 12a) by number (PO-0007, 7), vendor (close spellings too) or the batch's product, newest first.
-- No amounts: operations find them too.
SELECT p.id::text AS id, p.number, p.state, v.name AS vendor_name, COALESCE(pr.name, '')::text AS batch_product,
       COALESCE(b.number, 0)::int AS batch_number,
       (SELECT COALESCE(sum(l.quantity), 0) FROM finance.purchase_order_lines l WHERE l.po_id = p.id)::int AS pieces
FROM finance.purchase_orders p
JOIN finance.vendors v ON v.id = p.vendor_id
LEFT JOIN catalog.batches b ON b.id = p.batch_id
LEFT JOIN catalog.products pr ON pr.id = b.product_id
WHERE (sqlc.arg(digits)::text <> '' AND p.number::text = ltrim(sqlc.arg(digits)::text, '0'))
   OR (upper(sqlc.arg(q)::text) LIKE 'PO%' AND regexp_replace(upper(sqlc.arg(q)::text), '^PO[- ]*0*', '') = p.number::text)
   OR v.name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
   OR word_similarity(sqlc.arg(q)::text, v.name) >= 0.5
   OR COALESCE(pr.name, '') ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
ORDER BY p.created_at DESC
LIMIT sqlc.arg(lim)::int;

-- name: SearchBoardCards :many
-- Board cards (Phase 12e) by what or the note (close spellings too), To do and Doing first.
SELECT c.id::text AS id, c.title, c.lane, COALESCE(f.full_name, '')::text AS for_name
FROM admin.board_cards c
LEFT JOIN admin.staff_users f ON f.id = c.for_staff_id
WHERE c.title ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
   OR c.note ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
   OR word_similarity(sqlc.arg(q)::text, c.title) >= 0.45
ORDER BY (c.lane = 'done'), c.moved_at DESC
LIMIT sqlc.arg(lim)::int;

-- name: SearchCampaigns :many
-- Campaigns (Phase 15h) by title (close spellings too) or code, with their days and whether an email waits.
SELECT c.id::text AS id, c.title, c.code, c.starts_on, c.ends_on,
       EXISTS (SELECT 1 FROM content.campaign_emails e WHERE e.campaign_id = c.id AND e.state = 'scheduled')::boolean AS has_scheduled
FROM content.campaigns c
WHERE c.deleted_at IS NULL
  AND (c.title ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR c.code ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR word_similarity(sqlc.arg(q)::text, c.title) >= 0.45)
ORDER BY (lower(c.title) = lower(sqlc.arg(q)::text)) DESC, word_similarity(sqlc.arg(q)::text, c.title) DESC, c.updated_at DESC
LIMIT sqlc.arg(lim)::int;

-- name: SearchReturns :many
-- Returns and exchanges (5b6) by their number (R-1026), the order's number or a piece's name (close spellings too); by
-- the shopper's name or email only with contact (orders.view_contact). The number typed exactly first, then open ones, then newest.
SELECT rr.id::text AS id, rr.number, rr.state, o.id::text AS order_id, COALESCE(o.number, '')::text AS order_number,
       EXISTS (SELECT 1 FROM commerce.return_lines x WHERE x.request_id = rr.id AND x.reason = 'size')::bool AS exchange,
       CASE WHEN sqlc.arg(contact)::bool THEN COALESCE(o.ship_name, '') ELSE '' END::text AS shopper,
       COALESCE((SELECT string_agg(DISTINCT ol.product_name, ', ') FROM commerce.return_lines rl
                 JOIN commerce.order_lines ol ON ol.id = rl.order_line_id WHERE rl.request_id = rr.id), '')::text AS pieces
FROM commerce.return_requests rr
JOIN commerce.orders o ON o.id = rr.order_id
WHERE rr.number ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
   OR o.number ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
   OR EXISTS (SELECT 1 FROM commerce.return_lines rl JOIN commerce.order_lines ol ON ol.id = rl.order_line_id
              WHERE rl.request_id = rr.id
                AND (ol.product_name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
                     OR word_similarity(sqlc.arg(q)::text, ol.product_name) >= 0.45))
   OR (sqlc.arg(contact)::bool AND (o.email::text ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
                                    OR word_similarity(sqlc.arg(q)::text, COALESCE(o.ship_name, '')) >= 0.5))
ORDER BY (lower(rr.number) = lower(sqlc.arg(q)::text)) DESC, (rr.closed_at IS NULL) DESC, rr.asked_at DESC
LIMIT sqlc.arg(lim)::int;

-- name: SearchReviews :many
-- Reviews (8e) by the piece's name (close spellings too), the buyer's first name, the words or the order's number,
-- each opening the Reviews page on its order (on its piece when written without one). Only the first name, as the Reviews page shows it to every role.
-- The words are matched but never returned: every role that searches reads them on Reviews and through get_reviews
-- anyway, where an app gets them as outside_words. went_back as on Reviews. Waiting ones first (the queue), then newest.
-- shortcut: no trigram index on the store's order_lines or reviews (it owns them); add one there past a few thousand reviews.
SELECT r.id::text AS id, r.stars::int AS stars, r.state,
       COALESCE(o.id::text, '')::text AS order_id, COALESCE(o.number, '')::text AS order_number,
       COALESCE(r.product_id::text, '')::text AS product_id, coalesce(l.product_name, pr.name, '')::text AS product_name,
       split_part(btrim(coalesce(c.full_name, '')), ' ', 1)::text AS first_name,
       (r.order_line_id IS NOT NULL AND (o.status <> 'delivered' OR commerce.line_went_back(r.order_line_id)))::boolean AS went_back
FROM commerce.reviews r
LEFT JOIN commerce.orders o ON o.id = r.order_id
LEFT JOIN commerce.order_lines l ON l.id = r.order_line_id
LEFT JOIN catalog.products pr ON pr.id = r.product_id
LEFT JOIN commerce.customers c ON c.id = r.customer_id
WHERE coalesce(l.product_name, pr.name) ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
   OR word_similarity(sqlc.arg(q)::text, coalesce(l.product_name, pr.name)) >= 0.45
   OR o.number ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
   OR r.body ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
   OR split_part(btrim(coalesce(c.full_name, '')), ' ', 1) ILIKE sqlc.arg(pattern)::text || '%' ESCAPE '\'
ORDER BY (r.state = 'waiting') DESC, r.updated_at DESC
LIMIT sqlc.arg(lim)::int;
