-- Redeem codes (Phase 7, step 7a, 4 Dec 2026). A code gives a percent or a flat amount off the pieces it covers (all
-- products, or chosen products and inside each every size or chosen ones). It is pricing, not content: live when
-- saved, switched off at once, never deleted (orders keep the code they used). Owners and admins change codes
-- (price.change); every role sees them. The store reads only active codes through the two views, and counts a code's
-- uses from its own orders (7b1). Plan: norave-workspace/08-strategy/tech/PHASE-7-CODES-PLAN.md.

-- +goose Up
CREATE TABLE catalog.discount_codes (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  -- Upper case letters, digits and inner dashes, 4 to 24 long: typed by shoppers, read aloud by creators.
  code             text NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9-]{2,22}[A-Z0-9]$'),
  kind             text NOT NULL CHECK (kind IN ('percent', 'flat')),
  -- Percent in basis points (1 to 90 percent, in whole percents); flat in paise, whole rupees.
  value            integer NOT NULL,
  applies_to       text NOT NULL DEFAULT 'all' CHECK (applies_to IN ('all', 'chosen')),
  -- On the whole bag at its sale prices, whole rupees.
  min_order_paise  bigint NOT NULL DEFAULT 0 CHECK (min_order_paise >= 0 AND min_order_paise % 100 = 0),
  max_uses         integer CHECK (max_uses IS NULL OR max_uses >= 1),
  max_per_person   integer NOT NULL DEFAULT 1 CHECK (max_per_person >= 1),
  starts_at        timestamptz,
  ends_at          timestamptz,
  first_order_only boolean NOT NULL DEFAULT false,
  active           boolean NOT NULL DEFAULT true,
  creator          text CHECK (creator IS NULL OR char_length(creator) BETWEEN 1 AND 60),
  note             text NOT NULL DEFAULT '' CHECK (char_length(note) <= 400),
  version          integer NOT NULL DEFAULT 1,
  created_by_name  text NOT NULL,
  updated_by_name  text NOT NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT discount_codes_value CHECK (
    (kind = 'percent' AND value BETWEEN 100 AND 9000 AND value % 100 = 0)
    OR (kind = 'flat' AND value >= 100 AND value % 100 = 0)),
  CONSTRAINT discount_codes_dates CHECK (starts_at IS NULL OR ends_at IS NULL OR ends_at > starts_at)
);
CREATE UNIQUE INDEX discount_codes_code_key ON catalog.discount_codes (code);
CREATE INDEX discount_codes_creator_idx ON catalog.discount_codes (lower(creator)) WHERE creator IS NOT NULL;

CREATE TRIGGER discount_codes_touch_updated_at BEFORE UPDATE ON catalog.discount_codes
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

-- What a chosen code covers: a product, and inside it every size and colour (variant_id null) or one of them.
CREATE TABLE catalog.discount_code_targets (
  code_id    uuid NOT NULL REFERENCES catalog.discount_codes (id) ON DELETE CASCADE,
  product_id uuid NOT NULL REFERENCES catalog.products (id) ON DELETE CASCADE,
  variant_id uuid REFERENCES catalog.variants (id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX discount_code_targets_key ON catalog.discount_code_targets (code_id, product_id, variant_id) NULLS NOT DISTINCT;
CREATE INDEX discount_code_targets_product_idx ON catalog.discount_code_targets (product_id);

-- The store's read: active codes only, without the team's note. Dates are checked by the store at the moment of use.
CREATE VIEW catalog_public.discount_codes_v1 AS
SELECT c.id, c.code, c.kind, c.value, c.applies_to, c.min_order_paise, c.max_uses, c.max_per_person,
       c.starts_at, c.ends_at, c.first_order_only
  FROM catalog.discount_codes c
 WHERE c.active;

CREATE VIEW catalog_public.discount_code_targets_v1 AS
SELECT t.code_id, t.product_id, t.variant_id
  FROM catalog.discount_code_targets t
  JOIN catalog.discount_codes c ON c.id = t.code_id AND c.active;

GRANT SELECT ON catalog_public.discount_codes_v1, catalog_public.discount_code_targets_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.discount_code_targets_v1;
DROP VIEW catalog_public.discount_codes_v1;
DROP TABLE catalog.discount_code_targets;
DROP TABLE catalog.discount_codes;
