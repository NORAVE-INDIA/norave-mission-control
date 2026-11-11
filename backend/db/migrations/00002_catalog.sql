-- +goose Up
-- Catalog tables: products, variants (with stock on hand), stock reservations
-- and the append only stock movement ledger. Prices are bigint paise.

CREATE TABLE catalog.products (
  id          uuid PRIMARY KEY DEFAULT uuidv7(),
  slug        text NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(slug) <= 120),
  name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  description text NOT NULL DEFAULT '',
  status      text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'archived')),
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  deleted_at  timestamptz
);
CREATE UNIQUE INDEX products_slug_live_key ON catalog.products (slug) WHERE deleted_at IS NULL;
CREATE INDEX products_status_idx ON catalog.products (status) WHERE deleted_at IS NULL;
CREATE INDEX products_name_trgm_idx ON catalog.products USING gin (name public.gin_trgm_ops);

CREATE TABLE catalog.variants (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  product_id     uuid NOT NULL REFERENCES catalog.products (id) ON DELETE RESTRICT,
  sku            text NOT NULL CHECK (sku ~ '^[A-Z0-9][A-Z0-9-]{1,39}$'),
  size           text NOT NULL DEFAULT '',
  colour         text NOT NULL DEFAULT '',
  price_paise    bigint NOT NULL CHECK (price_paise > 0),
  mrp_paise      bigint CHECK (mrp_paise IS NULL OR mrp_paise >= price_paise),
  stock_on_hand  integer NOT NULL DEFAULT 0 CHECK (stock_on_hand >= 0),
  status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
  position       integer NOT NULL DEFAULT 0,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT variants_sku_key UNIQUE (sku)
);
CREATE INDEX variants_product_id_idx ON catalog.variants (product_id);

CREATE TABLE catalog.stock_reservations (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  variant_id   uuid NOT NULL REFERENCES catalog.variants (id) ON DELETE RESTRICT,
  -- A commerce order. No foreign key, because the store owns that table.
  order_id     uuid NOT NULL,
  session_key  text NOT NULL CHECK (length(session_key) BETWEEN 1 AND 128),
  quantity     integer NOT NULL CHECK (quantity BETWEEN 1 AND 10),
  status       text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'committed', 'released', 'restocked')),
  expires_at   timestamptz NOT NULL,
  committed_at timestamptz,
  released_at  timestamptz,
  restocked_at timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX stock_reservations_order_variant_live_key
  ON catalog.stock_reservations (order_id, variant_id) WHERE status IN ('active', 'committed');
CREATE INDEX stock_reservations_variant_active_idx ON catalog.stock_reservations (variant_id) WHERE status = 'active';
CREATE INDEX stock_reservations_session_active_idx ON catalog.stock_reservations (session_key) WHERE status = 'active';
CREATE INDEX stock_reservations_order_id_idx ON catalog.stock_reservations (order_id);

CREATE TABLE catalog.stock_movements (
  id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  variant_id     uuid NOT NULL REFERENCES catalog.variants (id),
  delta          integer NOT NULL CHECK (delta <> 0),
  reason         text NOT NULL CHECK (reason IN ('sale', 'restock', 'return', 'adjustment')),
  reservation_id uuid REFERENCES catalog.stock_reservations (id),
  order_id       uuid,
  actor          text NOT NULL,
  note           text,
  created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX stock_movements_variant_created_idx ON catalog.stock_movements (variant_id, created_at DESC);
-- The ledger is append only for the API.
REVOKE UPDATE, DELETE ON catalog.stock_movements FROM mc_api;

CREATE TRIGGER products_touch_updated_at BEFORE UPDATE ON catalog.products
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();
CREATE TRIGGER variants_touch_updated_at BEFORE UPDATE ON catalog.variants
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();
CREATE TRIGGER stock_reservations_touch_updated_at BEFORE UPDATE ON catalog.stock_reservations
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

-- What the stock functions (owned by stock_owner) need. Inserting into an
-- identity column needs no sequence privilege.
GRANT SELECT ON catalog.products TO stock_owner;
GRANT SELECT, UPDATE ON catalog.variants TO stock_owner;
GRANT SELECT, INSERT, UPDATE ON catalog.stock_reservations TO stock_owner;
GRANT INSERT ON catalog.stock_movements TO stock_owner;

-- +goose Down
DROP TABLE catalog.stock_movements;
DROP TABLE catalog.stock_reservations;
DROP TABLE catalog.variants;
DROP TABLE catalog.products;
