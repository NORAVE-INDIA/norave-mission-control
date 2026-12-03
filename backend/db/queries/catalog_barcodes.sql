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
