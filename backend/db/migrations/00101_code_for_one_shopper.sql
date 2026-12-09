-- A redeem code kept for one shopper (Phase 7, 9 Dec 2026, owner: "Only they can use it"): the store takes it only
-- from that shopper's account, at checkout and at Pay, and lists it under Your codes. Not for a batch, which gives one
-- code to each person anyway. No foreign key: the shopper lives in the store's schema and may be forgotten (deleted)
-- from People; the code then works for nobody and Mission Control says the shopper is gone. Also lets a code give up
-- to 100 percent, which the screen and server already take (the store keeps ₹1 a piece).

-- +goose Up
ALTER TABLE catalog.discount_codes DROP CONSTRAINT discount_codes_value;
ALTER TABLE catalog.discount_codes ADD CONSTRAINT discount_codes_value CHECK (
  (kind = 'percent' AND value BETWEEN 100 AND 10000 AND value % 100 = 0)
  OR (kind = 'flat' AND value >= 100 AND value % 100 = 0));

ALTER TABLE catalog.discount_codes ADD COLUMN for_customer_id uuid,
  ADD CONSTRAINT discount_codes_for_one CHECK (for_customer_id IS NULL OR batch_size IS NULL);
CREATE INDEX discount_codes_for_customer_idx ON catalog.discount_codes (for_customer_id) WHERE for_customer_id IS NOT NULL;

-- The store's read, as before, with whom a code is kept for at the end (a batch's codes are for anyone).
CREATE OR REPLACE VIEW catalog_public.discount_codes_v1 AS
SELECT c.id, c.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only, c.for_customer_id
  FROM catalog.discount_codes c
 WHERE c.active AND c.batch_size IS NULL
UNION ALL
SELECT b.id, b.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only, NULL::uuid
  FROM catalog.discount_batch_codes b
  JOIN catalog.discount_codes c ON c.id = b.offer_id AND c.active;

-- +goose Down
DROP VIEW catalog_public.discount_codes_v1;
CREATE VIEW catalog_public.discount_codes_v1 AS
SELECT c.id, c.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only
  FROM catalog.discount_codes c
 WHERE c.active AND c.batch_size IS NULL
UNION ALL
SELECT b.id, b.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only
  FROM catalog.discount_batch_codes b
  JOIN catalog.discount_codes c ON c.id = b.offer_id AND c.active;
GRANT SELECT ON catalog_public.discount_codes_v1 TO store_api, mc_api, backup_reader;

DROP INDEX catalog.discount_codes_for_customer_idx;
ALTER TABLE catalog.discount_codes DROP CONSTRAINT discount_codes_for_one, DROP COLUMN for_customer_id;
ALTER TABLE catalog.discount_codes DROP CONSTRAINT discount_codes_value;
ALTER TABLE catalog.discount_codes ADD CONSTRAINT discount_codes_value CHECK (
  (kind = 'percent' AND value BETWEEN 100 AND 9000 AND value % 100 = 0)
  OR (kind = 'flat' AND value >= 100 AND value % 100 = 0));
