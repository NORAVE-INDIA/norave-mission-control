-- +goose Up
-- Amazon vs store check (S5d): an optional Amazon SKU per size, and every check with its per size results.
-- Schema catalog only. No view is changed, so the store contract stays the same.

-- The Amazon SKU of a size when it is not the same as ours. Matching uses coalesce(amazon_sku, sku).
ALTER TABLE catalog.variants
  ADD COLUMN amazon_sku text CHECK (amazon_sku ~ '^[A-Za-z0-9._/-]{1,40}$');
CREATE UNIQUE INDEX variants_amazon_sku_key ON catalog.variants (amazon_sku) WHERE amazon_sku IS NOT NULL;
-- The app may update only listed columns of variants (00010); this one joins the list.
GRANT UPDATE (amazon_sku) ON catalog.variants TO mc_api;

-- One row per check: an uploaded Seller Central report or a read through the Selling Partner API.
CREATE TABLE catalog.amazon_checks (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  source          text NOT NULL CHECK (source IN ('report', 'api')),
  file_name       text CHECK (length(file_name) <= 200),
  status          text NOT NULL CHECK (status IN ('done', 'failed')),
  listings        integer NOT NULL DEFAULT 0 CHECK (listings >= 0),
  products        integer NOT NULL DEFAULT 0 CHECK (products >= 0),
  differing       integer NOT NULL DEFAULT 0 CHECK (differing >= 0),
  error           text CHECK (length(error) <= 300),
  created_by      uuid,
  created_by_name text NOT NULL DEFAULT '',
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX amazon_checks_created_idx ON catalog.amazon_checks (created_at DESC);

-- What each size looked like on both sides at the moment of the check. Kept as it was, like a commit.
CREATE TABLE catalog.amazon_check_items (
  check_id     uuid NOT NULL REFERENCES catalog.amazon_checks (id) ON DELETE CASCADE,
  product_id   uuid NOT NULL,
  variant_id   uuid,
  sku          text NOT NULL,
  size_label   text NOT NULL DEFAULT '',
  state        text NOT NULL CHECK (state IN ('match', 'differs', 'not_on_amazon')),
  store        jsonb NOT NULL,
  amazon       jsonb,
  differences  text[] NOT NULL DEFAULT '{}',
  PRIMARY KEY (check_id, sku)
);
CREATE INDEX amazon_check_items_product_idx ON catalog.amazon_check_items (product_id, check_id);

-- Checks are a record: never edited, only removed when older than 90 days.
REVOKE UPDATE ON catalog.amazon_checks, catalog.amazon_check_items FROM mc_api;

-- +goose Down
DROP TABLE catalog.amazon_check_items;
DROP TABLE catalog.amazon_checks;
REVOKE UPDATE (amazon_sku) ON catalog.variants FROM mc_api;
DROP INDEX catalog.variants_amazon_sku_key;
ALTER TABLE catalog.variants DROP COLUMN amazon_sku;
