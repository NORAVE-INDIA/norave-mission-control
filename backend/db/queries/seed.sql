-- name: UpsertStaffUser :exec
-- Existing rows keep their status, so a seeded owner who has already signed in stays active.
INSERT INTO admin.staff_users (email, full_name, role)
VALUES ($1, $2, 'owner')
ON CONFLICT (email) DO UPDATE SET full_name = EXCLUDED.full_name, role = EXCLUDED.role;

-- name: UpsertSampleProduct :one
INSERT INTO catalog.products (slug, name, description, status)
VALUES ($1, $2, $3, 'active')
ON CONFLICT (slug) WHERE deleted_at IS NULL
DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description, status = 'active'
RETURNING id;

-- name: UpsertSampleVariant :exec
-- A new variant starts at zero stock (the app role cannot write stock), see SeedSampleStock.
INSERT INTO catalog.variants (product_id, sku, size, colour, price_paise, mrp_paise, position)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (sku) DO UPDATE
SET product_id = EXCLUDED.product_id, size = EXCLUDED.size, colour = EXCLUDED.colour,
    price_paise = EXCLUDED.price_paise, mrp_paise = EXCLUDED.mrp_paise, position = EXCLUDED.position;

-- name: SeedSampleStock :exec
-- Opening stock through adjust_stock. The request key comes from the SKU, so running the seed twice adds it once.
SELECT r.stock_on_hand::int AS stock_on_hand
FROM catalog.variants v,
     LATERAL catalog.adjust_stock(v.id, 'add', sqlc.arg(quantity)::int, 'restock', 'seed', 'Opening stock',
                                  md5('seed-opening:' || v.sku)::uuid) AS r(stock_on_hand, delta)
WHERE v.sku = sqlc.arg(sku)::text;
