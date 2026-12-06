-- Purchase cost per size (Phase 11, step 11b). Read only by money roles; never joined into catalog reads.

-- name: ProductCosts :many
-- shortcut: every row of the product's sizes in one answer, fine for a few dozen sizes with a few changes each; page it if a product ever has hundreds.
-- Every purchase cost of a product's sizes, archived sizes included, the newest first per size.
SELECT c.id::text AS id, c.variant_id::text AS variant_id, c.cost_paise, COALESCE(c.vendor_id::text, '')::text AS vendor_id,
       COALESCE(v.name, '')::text AS vendor_name, to_char(c.starts_on, 'YYYY-MM-DD')::text AS starts_on,
       COALESCE(to_char(c.ends_on, 'YYYY-MM-DD'), '')::text AS ends_on, c.note, c.created_by_name, c.created_at, c.replaced_at
FROM finance.variant_costs c
JOIN catalog.variants s ON s.id = c.variant_id
LEFT JOIN finance.vendors v ON v.id = c.vendor_id
WHERE s.product_id = sqlc.arg(product_id)::uuid
ORDER BY c.variant_id, c.starts_on DESC, c.created_at DESC;

-- name: CostVariants :many
-- The sizes asked for that belong to the product, for the audit's names.
SELECT id::text AS id, sku, size, colour, status
FROM catalog.variants
WHERE product_id = sqlc.arg(product_id)::uuid AND id = ANY(sqlc.arg(ids)::uuid[]);

-- name: LockCurrentCost :one
-- The cost in force for a size, locked until the save ends.
SELECT id::text AS id, cost_paise, COALESCE(vendor_id::text, '')::text AS vendor_id, to_char(starts_on, 'YYYY-MM-DD')::text AS starts_on, note
FROM finance.variant_costs
WHERE variant_id = sqlc.arg(variant_id)::uuid AND ends_on IS NULL AND replaced_at IS NULL
FOR UPDATE;

-- name: EndCost :exec
UPDATE finance.variant_costs SET ends_on = sqlc.arg(ends_on)::date WHERE id = sqlc.arg(id)::uuid;

-- name: ReplaceCost :exec
UPDATE finance.variant_costs SET replaced_at = now() WHERE id = sqlc.arg(id)::uuid;

-- name: InsertCost :exec
INSERT INTO finance.variant_costs (variant_id, cost_paise, vendor_id, starts_on, note, created_by, created_by_name)
VALUES (sqlc.arg(variant_id)::uuid, sqlc.arg(cost_paise), sqlc.narg(vendor_id)::uuid, sqlc.arg(starts_on)::date, sqlc.arg(note),
        sqlc.narg(created_by)::uuid, sqlc.arg(by_name));
