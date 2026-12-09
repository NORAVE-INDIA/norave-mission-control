-- A code with its own saving on each product (Phase 7, owner 9 Dec 2026: "create discount codes for each product on
-- one screen"): applies_to 'each', and every target carries its own percent (basis points) or flat amount (paise, off
-- each piece). The code's own kind and value stay filled (the first product's) so every older reader still sees a
-- valid code; the store reads the targets' savings for an 'each' code. Other codes keep their targets without one.

-- +goose Up
ALTER TABLE catalog.discount_codes DROP CONSTRAINT discount_codes_applies_to_check;
ALTER TABLE catalog.discount_codes ADD CONSTRAINT discount_codes_applies_to_check CHECK (applies_to IN ('all', 'chosen', 'each'));

ALTER TABLE catalog.discount_code_targets ADD COLUMN kind text, ADD COLUMN value integer,
  ADD CONSTRAINT discount_code_targets_saving CHECK (
    (kind IS NULL AND value IS NULL)
    OR (kind = 'percent' AND value BETWEEN 100 AND 10000 AND value % 100 = 0)
    OR (kind = 'flat' AND value >= 100 AND value % 100 = 0));

-- The store's read, as before, with each target's own saving at the end (empty for a code with one saving).
CREATE OR REPLACE VIEW catalog_public.discount_code_targets_v1 AS
SELECT t.code_id, t.product_id, t.variant_id, t.kind, t.value
  FROM catalog.discount_code_targets t
  JOIN catalog.discount_codes c ON c.id = t.code_id AND c.active AND c.batch_size IS NULL
UNION ALL
SELECT b.id, t.product_id, t.variant_id, t.kind, t.value
  FROM catalog.discount_batch_codes b
  JOIN catalog.discount_codes c ON c.id = b.offer_id AND c.active
  JOIN catalog.discount_code_targets t ON t.code_id = c.id;

-- +goose Down
DROP VIEW catalog_public.discount_code_targets_v1;
CREATE VIEW catalog_public.discount_code_targets_v1 AS
SELECT t.code_id, t.product_id, t.variant_id
  FROM catalog.discount_code_targets t
  JOIN catalog.discount_codes c ON c.id = t.code_id AND c.active AND c.batch_size IS NULL
UNION ALL
SELECT b.id, t.product_id, t.variant_id
  FROM catalog.discount_batch_codes b
  JOIN catalog.discount_codes c ON c.id = b.offer_id AND c.active
  JOIN catalog.discount_code_targets t ON t.code_id = c.id;
GRANT SELECT ON catalog_public.discount_code_targets_v1 TO store_api, mc_api, backup_reader;

-- A code with a saving on each product goes back to covering its chosen products with its own (the first) saving.
UPDATE catalog.discount_codes SET applies_to = 'chosen' WHERE applies_to = 'each';
ALTER TABLE catalog.discount_code_targets DROP CONSTRAINT discount_code_targets_saving, DROP COLUMN value, DROP COLUMN kind;
ALTER TABLE catalog.discount_codes DROP CONSTRAINT discount_codes_applies_to_check;
ALTER TABLE catalog.discount_codes ADD CONSTRAINT discount_codes_applies_to_check CHECK (applies_to IN ('all', 'chosen'));
