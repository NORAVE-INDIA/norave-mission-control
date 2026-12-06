-- BIS licences on a vendor (Phase 12, step 12d). Days are IST days; the caller passes today.

-- name: VendorLicences :many
-- A vendor's licences kept (not removed), the latest end first.
SELECT l.id::text AS id, l.number, l.standard, l.covers, l.valid_from, l.valid_until,
       COALESCE(l.file_type, '')::text AS file_type, COALESCE(l.file_name, '')::text AS file_name, l.version,
       l.created_by_name, l.created_at, l.updated_by_name, l.updated_at
FROM finance.vendor_licences l
WHERE l.vendor_id = sqlc.arg(vendor_id)::uuid AND l.removed_at IS NULL
ORDER BY l.valid_until DESC, l.created_at DESC;

-- name: LockVendorLicence :one
-- One licence of a vendor, kept, locked while it is changed or removed.
SELECT l.id::text AS id, l.number, l.standard, l.covers, l.valid_from, l.valid_until, COALESCE(l.file_key, '')::text AS file_key,
       COALESCE(l.file_type, '')::text AS file_type, COALESCE(l.file_name, '')::text AS file_name, l.version
FROM finance.vendor_licences l
WHERE l.id = sqlc.arg(id)::uuid AND l.vendor_id = sqlc.arg(vendor_id)::uuid AND l.removed_at IS NULL
FOR UPDATE;

-- name: InsertVendorLicence :one
INSERT INTO finance.vendor_licences (vendor_id, number, standard, covers, valid_from, valid_until, file_key, file_type, file_name,
                                     created_by, created_by_name, updated_by_name)
VALUES (sqlc.arg(vendor_id)::uuid, sqlc.arg(number), sqlc.arg(standard), sqlc.arg(covers), sqlc.arg(valid_from),
        sqlc.arg(valid_until), sqlc.narg(file_key), sqlc.narg(file_type), sqlc.narg(file_name), sqlc.narg(created_by)::uuid,
        sqlc.arg(by_name)::text, sqlc.arg(by_name)::text)
RETURNING id::text;

-- name: UpdateVendorLicence :execrows
UPDATE finance.vendor_licences
SET number = sqlc.arg(number), standard = sqlc.arg(standard), covers = sqlc.arg(covers), valid_from = sqlc.arg(valid_from),
    valid_until = sqlc.arg(valid_until), file_key = sqlc.narg(file_key), file_type = sqlc.narg(file_type), file_name = sqlc.narg(file_name),
    updated_by_name = sqlc.arg(by_name)::text, updated_at = now(), version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)::int AND removed_at IS NULL;

-- name: RemoveVendorLicence :execrows
UPDATE finance.vendor_licences
SET removed_at = now(), removed_by_name = sqlc.arg(by_name)::text, updated_by_name = sqlc.arg(by_name)::text, updated_at = now(), version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)::int AND removed_at IS NULL;

-- name: VendorLicenceNumberTaken :one
-- Another kept licence with this number, on any vendor, and that vendor's name.
SELECT v.name FROM finance.vendor_licences l JOIN finance.vendors v ON v.id = l.vendor_id
WHERE upper(l.number) = upper(sqlc.arg(number)::text) AND l.removed_at IS NULL AND l.id <> sqlc.arg(self)::uuid
LIMIT 1;

-- name: VendorLicenceFile :one
SELECT COALESCE(l.file_key, '')::text AS file_key, COALESCE(l.file_type, '')::text AS file_type
FROM finance.vendor_licences l
WHERE l.id = sqlc.arg(id)::uuid AND l.vendor_id = sqlc.arg(vendor_id)::uuid AND l.removed_at IS NULL;

-- name: VendorBIS :one
-- A vendor's BIS line: the last day a licence in force today runs to ('' when none), and whether one has ended.
SELECT v.name,
       COALESCE((SELECT to_char(max(l.valid_until), 'YYYY-MM-DD') FROM finance.vendor_licences l
                 WHERE l.vendor_id = v.id AND l.removed_at IS NULL AND l.valid_from <= sqlc.arg(today)::date AND l.valid_until >= sqlc.arg(today)::date), '')::text AS bis_until,
       EXISTS (SELECT 1 FROM finance.vendor_licences l
               WHERE l.vendor_id = v.id AND l.removed_at IS NULL AND l.valid_until < sqlc.arg(today)::date)::boolean AS bis_ended,
       EXISTS (SELECT 1 FROM finance.vendor_licences l WHERE l.vendor_id = v.id AND l.removed_at IS NULL)::boolean AS bis_any
FROM finance.vendors v WHERE v.id = sqlc.arg(vendor_id)::uuid;

-- name: PurchaseOrderBIS :one
-- Whether a PO orders footwear (a product whose HSN starts 64, or has none) and whether its vendor has a BIS licence in
-- force today, so ordering it asks first when it has none.
SELECT v.name AS vendor_name,
       EXISTS (SELECT 1 FROM finance.purchase_order_lines l JOIN catalog.variants vr ON vr.id = l.variant_id
               JOIN catalog.products p ON p.id = vr.product_id
               WHERE l.po_id = o.id AND (p.hsn_code IS NULL OR p.hsn_code LIKE '64%'))::boolean AS footwear,
       EXISTS (SELECT 1 FROM finance.vendor_licences l WHERE l.vendor_id = v.id AND l.removed_at IS NULL
               AND l.valid_from <= sqlc.arg(today)::date AND l.valid_until >= sqlc.arg(today)::date)::boolean AS in_force
FROM finance.purchase_orders o JOIN finance.vendors v ON v.id = o.vendor_id
WHERE o.id = sqlc.arg(po_id)::uuid;
