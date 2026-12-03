-- Barcodes (S17a): one active barcode per size, locked once saved. See migration 00054.

-- name: InsertBarcode :one
INSERT INTO catalog.barcodes (variant_id, code, kind, set_by, set_by_label)
VALUES (sqlc.arg(variant_id), sqlc.arg(code), sqlc.arg(kind), sqlc.narg(set_by), sqlc.arg(set_by_label))
RETURNING code, kind, set_at;

-- name: InsertInhouseBarcode :many
-- An in-house code; a number someone already typed is skipped (no row), so the caller takes the next one. Still one
-- active barcode per size: that clash is an error, as for any code.
INSERT INTO catalog.barcodes (variant_id, code, kind, set_by, set_by_label)
VALUES (sqlc.arg(variant_id), sqlc.arg(code), 'inhouse', sqlc.narg(set_by), sqlc.arg(set_by_label))
ON CONFLICT (code) DO NOTHING
RETURNING code, kind, set_at;

-- name: NextInhouseBarcode :one
-- The next in-house number. A sequence never hands the same number out twice, even to people saving at once.
SELECT nextval('catalog.inhouse_barcode_seq')::bigint;

-- name: VariantsWithoutBarcode :many
-- A product's active sizes with no active barcode, in their display order.
SELECT v.id, v.sku FROM catalog.variants v
WHERE v.product_id = $1 AND v.status = 'active'
  AND NOT EXISTS (SELECT 1 FROM catalog.barcodes b WHERE b.variant_id = v.id AND b.status = 'active')
ORDER BY v.position, v.created_at, v.id;

-- name: BarcodeOwner :one
-- Which size holds a code, active or retired, with the code that replaced it.
SELECT b.code, b.kind, b.status, b.retired_at, b.set_at, v.id AS variant_id, v.sku, v.size, v.colour, v.status AS variant_status,
       p.id AS product_id, p.name AS product_name, p.deleted_at AS product_deleted_at,
       coalesce((SELECT r.code FROM catalog.barcodes r WHERE r.id = b.replaced_by), '')::text AS replaced_by_code
FROM catalog.barcodes b
JOIN catalog.variants v ON v.id = b.variant_id
JOIN catalog.products p ON p.id = v.product_id
WHERE b.code = $1;

-- name: LabelSizes :many
-- The sizes of one product a label print asks for (S17c): what each sticker shows, its MRP today and its active
-- barcode. A size of another product never comes back, so the print refuses it.
SELECT v.id, v.sku, v.size, v.colour, v.status, v.mrp_paise, b.code AS barcode
FROM catalog.variants v
LEFT JOIN catalog.barcodes b ON b.variant_id = v.id AND b.status = 'active'
WHERE v.product_id = sqlc.arg(product_id)::uuid AND v.id = ANY(sqlc.arg(variant_ids)::uuid[])
ORDER BY v.position, v.created_at, v.id;

-- name: InsertLabelPrint :exec
-- One size's stickers in a print, written down so the Sizes table shows how many labels it has had.
INSERT INTO catalog.label_prints (variant_id, copies, sheet, printed_by, printed_by_label)
VALUES (sqlc.arg(variant_id)::uuid, sqlc.arg(copies)::int, sqlc.arg(sheet)::text, sqlc.narg(printed_by)::uuid, sqlc.arg(printed_by_label)::text);

-- name: ListBarcodeSizes :many
-- The Barcodes page (Phase 1): every active size of a product that is neither archived nor in the trash (the ones a code
-- can be given to), with its active code. kind narrows to
-- 'none' (no code yet), 'inhouse' or 'gs1'; empty is every size. q matches the product, the SKU or the code.
SELECT v.id::text AS variant_id, p.id::text AS product_id, p.name AS product_name, v.sku, COALESCE(v.size, '')::text AS size,
       COALESCE(v.colour, '')::text AS colour, COALESCE(b.code, '')::text AS code, COALESCE(b.kind, '')::text AS kind,
       b.set_at, COALESCE(b.set_by_label, '')::text AS set_by, count(*) OVER () AS total
FROM catalog.variants v
JOIN catalog.products p ON p.id = v.product_id AND p.deleted_at IS NULL AND p.status <> 'archived'
LEFT JOIN catalog.barcodes b ON b.variant_id = v.id AND b.status = 'active'
WHERE v.status = 'active'
  AND (sqlc.arg(kind)::text = '' OR (sqlc.arg(kind)::text = 'none' AND b.id IS NULL) OR b.kind = sqlc.arg(kind)::text)
  AND (sqlc.arg(pattern)::text = '' OR p.name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR v.sku ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\' OR b.code LIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\')
ORDER BY p.name, v.position, v.created_at, v.id
LIMIT sqlc.arg(lim)::int OFFSET sqlc.arg(off)::int;

-- name: ListRetiredBarcodes :many
-- Codes that were replaced or retired, newest first, with the code that took their place.
SELECT b.code, b.kind, b.retired_at, COALESCE(b.retired_reason, '')::text AS reason,
       COALESCE((SELECT r.code FROM catalog.barcodes r WHERE r.id = b.replaced_by), '')::text AS replaced_by,
       v.id::text AS variant_id, p.id::text AS product_id, p.name AS product_name, v.sku,
       COALESCE(v.size, '')::text AS size, COALESCE(v.colour, '')::text AS colour, count(*) OVER () AS total
FROM catalog.barcodes b
JOIN catalog.variants v ON v.id = b.variant_id
JOIN catalog.products p ON p.id = v.product_id AND p.deleted_at IS NULL
WHERE b.status = 'retired'
  AND (sqlc.arg(pattern)::text = '' OR p.name ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\'
       OR v.sku ILIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\' OR b.code LIKE '%' || sqlc.arg(pattern)::text || '%' ESCAPE '\')
ORDER BY b.retired_at DESC, b.code
LIMIT sqlc.arg(lim)::int OFFSET sqlc.arg(off)::int;

-- name: BarcodeCounts :one
-- The tab numbers, by the same rules as the lists: active sizes of products neither archived nor in the trash, and
-- retired codes of products not in the trash.
SELECT count(*) FILTER (WHERE b.id IS NULL)::int AS none, count(*) FILTER (WHERE b.kind = 'inhouse')::int AS inhouse,
       count(*) FILTER (WHERE b.kind = 'gs1')::int AS gs1,
       (SELECT count(*) FROM catalog.barcodes r JOIN catalog.variants rv ON rv.id = r.variant_id
        JOIN catalog.products rp ON rp.id = rv.product_id AND rp.deleted_at IS NULL WHERE r.status = 'retired')::int AS retired
FROM catalog.variants v
JOIN catalog.products p ON p.id = v.product_id AND p.deleted_at IS NULL AND p.status <> 'archived'
LEFT JOIN catalog.barcodes b ON b.variant_id = v.id AND b.status = 'active'
WHERE v.status = 'active';

-- name: ProductsMissingBarcodes :many
-- Products (not archived, not in the trash) with at least one active size that has no code, for Give in-house to all.
SELECT DISTINCT p.id::text AS id FROM catalog.products p
JOIN catalog.variants v ON v.product_id = p.id AND v.status = 'active'
WHERE p.deleted_at IS NULL AND p.status <> 'archived'
  AND NOT EXISTS (SELECT 1 FROM catalog.barcodes b WHERE b.variant_id = v.id AND b.status = 'active');

-- name: VariantsBySKU :many
-- The sizes a GS1 sheet names, in one look up, with the code each holds now.
SELECT upper(v.sku)::text AS sku_key, v.id::text AS id, v.status, p.id::text AS product_id, p.name AS product_name,
       p.status AS product_status, p.deleted_at IS NOT NULL AS product_deleted, COALESCE(v.size, '')::text AS size,
       COALESCE(v.colour, '')::text AS colour,
       COALESCE((SELECT b.code FROM catalog.barcodes b WHERE b.variant_id = v.id AND b.status = 'active'), '')::text AS code
FROM catalog.variants v JOIN catalog.products p ON p.id = v.product_id
WHERE upper(v.sku) = ANY(sqlc.arg(skus)::text[]);

-- name: BarcodeCodesUsed :many
-- Which of these codes were ever given, to any size.
SELECT code FROM catalog.barcodes WHERE code = ANY(sqlc.arg(codes)::text[]);

-- name: BarcodeCodeUsed :one
-- Whether a code was ever given, to any size, active or retired.
SELECT EXISTS (SELECT 1 FROM catalog.barcodes WHERE code = $1);

-- name: LockActiveBarcode :one
-- A size's active code, locked for a confirmed change.
SELECT id::text AS id, code, kind FROM catalog.barcodes WHERE variant_id = $1 AND status = 'active' FOR UPDATE;

-- name: NewBarcodeID :one
SELECT uuidv7()::text;

-- name: AllowBarcodeChange :exec
-- The guard trigger lets a code retire only inside a transaction that set this; it lasts until the transaction ends.
SELECT set_config('norave.barcode_change', 'confirmed', true);

-- name: RetireBarcode :exec
UPDATE catalog.barcodes SET status = 'retired', retired_by = sqlc.narg(retired_by), retired_at = now(),
       retired_reason = sqlc.arg(reason)::text, replaced_by = sqlc.narg(replaced_by)::uuid
WHERE id = sqlc.arg(id)::uuid;

-- name: InsertBarcodeWithID :one
INSERT INTO catalog.barcodes (id, variant_id, code, kind, set_by, set_by_label)
VALUES (sqlc.arg(id)::uuid, sqlc.arg(variant_id), sqlc.arg(code), sqlc.arg(kind), sqlc.narg(set_by), sqlc.arg(set_by_label))
RETURNING code, kind, set_at;

-- name: BarcodeHistory :many
-- Every code a size has had, newest first.
SELECT code, kind, status, set_at, set_by_label, retired_at, COALESCE(retired_reason, '')::text AS reason
FROM catalog.barcodes WHERE variant_id = $1 ORDER BY set_at DESC, code;
