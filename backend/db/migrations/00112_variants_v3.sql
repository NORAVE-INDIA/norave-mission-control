-- +goose Up
-- variants_v2 with the price in force at the moment it is read, and the end of a live sale (store issue #2, owner
-- 18 Dec 2026). The live columns only move on the price switch tick (every 30 minutes), so a sale could outlive
-- its end by that much in the bag and at checkout; reading the price rows here ends it on the second. Same rule as
-- catalog.effective_price (a sale covering the moment wins, else the regular row that started last), written
-- inline because a view reads tables with its owner's rights but calls functions with the caller's. A variant with
-- no price row keeps its live columns. offer_ends_at is set only while a sale below the MRP runs, so the store
-- never says an offer is ending when none is.
CREATE VIEW catalog_public.variants_v3 AS
SELECT v1.id, v1.product_id, v1.sku, v1.size, v1.colour,
       coalesce(ep.price_paise, v1.price_paise) AS price_paise,
       coalesce(ep.mrp_paise, v1.mrp_paise) AS mrp_paise,
       v1.position, v1.available, v.low_stock_threshold,
       CASE WHEN ep.kind = 'sale' AND ep.price_paise < ep.mrp_paise THEN ep.ends_at END AS offer_ends_at
  FROM catalog_public.variants_v1 v1
  JOIN catalog.variants v ON v.id = v1.id
  LEFT JOIN LATERAL (
    SELECT vp.price_paise, vp.mrp_paise, vp.kind, vp.ends_at
      FROM catalog.variant_prices vp
     WHERE vp.variant_id = v1.id
       AND vp.cancelled_at IS NULL
       AND vp.starts_at <= now()
       AND (vp.ends_at IS NULL OR now() < vp.ends_at)
     ORDER BY (vp.kind = 'sale') DESC, vp.starts_at DESC
     LIMIT 1
  ) ep ON true;

GRANT SELECT ON catalog_public.variants_v3 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.variants_v3;
