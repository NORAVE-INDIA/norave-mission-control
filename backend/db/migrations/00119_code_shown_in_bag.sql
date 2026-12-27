-- A code the store's bag shows to every shopper who can use it (G2, 27 Dec 2026). Before, a code worked only for
-- someone already told of it. Off for every code made until now, so private codes stay private. Never for a batch
-- (one code for each person) or a code kept for one shopper, which waits in their account.

-- +goose Up
ALTER TABLE catalog.discount_codes ADD COLUMN offered boolean NOT NULL DEFAULT false,
  ADD CONSTRAINT discount_codes_offered CHECK (NOT offered OR (batch_size IS NULL AND for_customer_id IS NULL));

-- The store's read, as before, with whether the bag shows the code at the end.
CREATE OR REPLACE VIEW catalog_public.discount_codes_v1 AS
SELECT c.id, c.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only, c.for_customer_id, c.offered
  FROM catalog.discount_codes c
 WHERE c.active AND c.batch_size IS NULL
UNION ALL
SELECT b.id, b.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only, NULL::uuid, false
  FROM catalog.discount_batch_codes b
  JOIN catalog.discount_codes c ON c.id = b.offer_id AND c.active;

-- +goose Down
DROP VIEW catalog_public.discount_codes_v1;
CREATE VIEW catalog_public.discount_codes_v1 AS
SELECT c.id, c.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only, c.for_customer_id
  FROM catalog.discount_codes c
 WHERE c.active AND c.batch_size IS NULL
UNION ALL
SELECT b.id, b.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only, NULL::uuid
  FROM catalog.discount_batch_codes b
  JOIN catalog.discount_codes c ON c.id = b.offer_id AND c.active;
GRANT SELECT ON catalog_public.discount_codes_v1 TO store_api, mc_api, backup_reader;
ALTER TABLE catalog.discount_codes DROP CONSTRAINT discount_codes_offered, DROP COLUMN offered;
