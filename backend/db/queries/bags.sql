-- Bags left behind (S8a). Read only: the store keeps a bag per browser, or per account once the shopper signs in
-- (S8b-3); Mission Control sees what is in the ones nobody has touched for a day, never the key that opens them. A
-- guest bag has no person; an account's bag says whose it is (shown only to roles that may see People).

-- name: BagsLeftBehind :many
-- One page of bags with something in them, last changed at least a day ago and not yet expired, newest first, with where their
-- last visit came from and their pieces at today's price. A piece no longer on the store has no price.
SELECT b.id::text AS id, b.updated_at, COALESCE(b.customer_id::text, '')::text AS person_id,
       COALESCE(v.source, '')::text AS source, COALESCE(v.campaign, '')::text AS campaign,
       COALESCE(v.city, '')::text AS city, COALESCE(v.device, '')::text AS device,
       json_agg(json_build_object(
         'name', COALESCE(p.name, 'A piece no longer on the store'),
         'size', COALESCE(cv.size, ''),
         'colour', COALESCE(cv.colour, ''),
         'quantity', l.quantity,
         'price_paise', pv.price_paise
       ) ORDER BY l.added_at)::jsonb AS lines
FROM commerce.bags b
JOIN commerce.bag_lines l ON l.bag_id = b.id
LEFT JOIN analytics.visits v ON v.id = b.visit_id
LEFT JOIN catalog.variants cv ON cv.id = l.variant_id
LEFT JOIN catalog.products p ON p.id = cv.product_id
LEFT JOIN catalog_public.variants_v2 pv ON pv.id = l.variant_id
WHERE b.updated_at < now() - interval '24 hours' AND b.expires_at > now()
GROUP BY b.id, b.updated_at, b.customer_id, v.source, v.campaign, v.city, v.device
ORDER BY b.updated_at DESC, b.id
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: BagsLeftTotals :one
-- The totals over every bag left behind, not just the page the list shows: bags, pieces and their value today.
SELECT count(DISTINCT b.id)::int AS bags, COALESCE(sum(l.quantity), 0)::int AS pieces,
       COALESCE(sum(l.quantity::bigint * pv.price_paise), 0)::bigint AS value_paise
FROM commerce.bags b
JOIN commerce.bag_lines l ON l.bag_id = b.id
LEFT JOIN catalog_public.variants_v2 pv ON pv.id = l.variant_id
WHERE b.updated_at < now() - interval '24 hours' AND b.expires_at > now();
