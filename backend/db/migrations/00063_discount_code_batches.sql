-- Batches of one-off redeem codes (Phase 7, step 7e2, 5 Dec 2026). An offer (a discount_codes row with batch_size)
-- holds the rules; its codes are the offer's start, a dash and 8 random letters and numbers, each one a code of its
-- own with the offer's rules (so its uses, its limit and its uses for each person are counted per code). Editing or
-- switching off the offer changes every code at once. The store reads them through the same two views, as ordinary
-- codes; the offer's own text is never a code a shopper can type. Plan: norave-workspace/08-strategy/tech/PHASE-7-CODES-PLAN.md.

-- +goose Up
ALTER TABLE catalog.discount_codes ADD COLUMN batch_size integer CHECK (batch_size IS NULL OR batch_size BETWEEN 1 AND 500);

CREATE TABLE catalog.discount_batch_codes (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  offer_id   uuid NOT NULL REFERENCES catalog.discount_codes (id) ON DELETE CASCADE,
  code       text NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9-]{2,22}[A-Z0-9]$'),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX discount_batch_codes_code_key ON catalog.discount_batch_codes (code);
CREATE INDEX discount_batch_codes_offer_idx ON catalog.discount_batch_codes (offer_id);

-- The store's read, same columns as before: single codes that are on, and every code of an offer that is on.
CREATE OR REPLACE VIEW catalog_public.discount_codes_v1 AS
SELECT c.id, c.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only
  FROM catalog.discount_codes c
 WHERE c.active AND c.batch_size IS NULL
UNION ALL
SELECT b.id, b.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only
  FROM catalog.discount_batch_codes b
  JOIN catalog.discount_codes c ON c.id = b.offer_id AND c.active;

CREATE OR REPLACE VIEW catalog_public.discount_code_targets_v1 AS
SELECT t.code_id, t.product_id, t.variant_id
  FROM catalog.discount_code_targets t
  JOIN catalog.discount_codes c ON c.id = t.code_id AND c.active AND c.batch_size IS NULL
UNION ALL
SELECT b.id, t.product_id, t.variant_id
  FROM catalog.discount_batch_codes b
  JOIN catalog.discount_codes c ON c.id = b.offer_id AND c.active
  JOIN catalog.discount_code_targets t ON t.code_id = c.id;

-- +goose Down
CREATE OR REPLACE VIEW catalog_public.discount_code_targets_v1 AS
SELECT t.code_id, t.product_id, t.variant_id
  FROM catalog.discount_code_targets t
  JOIN catalog.discount_codes c ON c.id = t.code_id AND c.active;

CREATE OR REPLACE VIEW catalog_public.discount_codes_v1 AS
SELECT c.id, c.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only
  FROM catalog.discount_codes c
 WHERE c.active;

DROP TABLE catalog.discount_batch_codes;
ALTER TABLE catalog.discount_codes DROP COLUMN batch_size;
