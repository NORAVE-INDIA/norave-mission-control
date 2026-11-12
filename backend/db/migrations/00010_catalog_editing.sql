-- +goose Up
-- Catalog editing (S5a): sub brands, product details, options, variants rules, images,
-- effective dated prices, stock adjustment function and collections.
-- Touches schema catalog only. The two public views are not edited: they select
-- named columns, so the new columns below are invisible to the store.
-- The live columns variants.price_paise, variants.mrp_paise and variants.stock_on_hand
-- stay the values the store reads. Publishing (S5b) owns copying prices into them.

-- Sub brands: "Wallets" is shown as "Wallets by NORAVE".
CREATE TABLE catalog.sub_brands (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  name       text NOT NULL CHECK (length(name) BETWEEN 2 AND 40),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);
CREATE UNIQUE INDEX sub_brands_name_live_key ON catalog.sub_brands (lower(name)) WHERE deleted_at IS NULL;
CREATE TRIGGER sub_brands_touch_updated_at BEFORE UPDATE ON catalog.sub_brands
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

-- Products: every new column is nullable or defaulted, so older inserts keep working.
ALTER TABLE catalog.products
  ADD COLUMN sku_prefix text CHECK (sku_prefix ~ '^[A-Z0-9][A-Z0-9-]{1,19}$'),
  ADD COLUMN sub_brand_id uuid REFERENCES catalog.sub_brands (id),
  ADD COLUMN version integer NOT NULL DEFAULT 1,
  ADD COLUMN uses_size boolean NOT NULL DEFAULT false,
  ADD COLUMN uses_colour boolean NOT NULL DEFAULT false,
  ADD COLUMN first_published_at timestamptz,
  ADD COLUMN seo_title text CHECK (length(seo_title) <= 70),
  ADD COLUMN seo_description text CHECK (length(seo_description) <= 160),
  ADD COLUMN hsn_code text CHECK (hsn_code ~ '^[0-9]{4}([0-9]{2}([0-9]{2})?)?$'),
  ADD COLUMN gst_rate_bp integer CHECK (gst_rate_bp IN (0, 300, 500, 1200, 1800, 2800)),
  ADD COLUMN gst_over_rate_bp integer CHECK (gst_over_rate_bp IN (0, 300, 500, 1200, 1800, 2800)),
  ADD COLUMN gst_band_limit_paise bigint CHECK (gst_band_limit_paise > 0),
  ADD COLUMN amazon_asin text CHECK (amazon_asin ~ '^[A-Z0-9]{10}$'),
  ADD COLUMN country_of_origin text NOT NULL DEFAULT 'India' CHECK (length(country_of_origin) BETWEEN 2 AND 60),
  ADD COLUMN maker_kind text CHECK (maker_kind IN ('manufacturer', 'packer', 'importer')),
  ADD COLUMN maker_name text CHECK (length(maker_name) <= 150),
  ADD COLUMN maker_address text CHECK (length(maker_address) <= 400),
  ADD COLUMN net_quantity_count integer CHECK (net_quantity_count BETWEEN 1 AND 1000),
  ADD COLUMN net_quantity_unit text CHECK (net_quantity_unit IN ('unit', 'pair', 'set')),
  ADD COLUMN made_on date CHECK (extract(day FROM made_on) = 1),
  ADD COLUMN made_kind text CHECK (made_kind IN ('manufacture', 'import')),
  ADD COLUMN care_name text CHECK (length(care_name) <= 100),
  ADD COLUMN care_phone text CHECK (care_phone ~ '^\+?[0-9 ]{8,20}$'),
  ADD COLUMN care_email text CHECK (length(care_email) <= 254),
  ADD COLUMN deleted_by uuid,
  ADD CONSTRAINT products_gst_band_pair CHECK ((gst_over_rate_bp IS NULL) = (gst_band_limit_paise IS NULL)),
  ADD CONSTRAINT products_gst_band_needs_rate CHECK (gst_over_rate_bp IS NULL OR gst_rate_bp IS NOT NULL),
  ADD CONSTRAINT products_description_len CHECK (length(description) <= 5000);

CREATE INDEX products_deleted_updated_idx ON catalog.products (deleted_at, updated_at DESC);
CREATE INDEX products_sub_brand_idx ON catalog.products (sub_brand_id);
CREATE INDEX products_slug_trgm_idx ON catalog.products USING gin (slug public.gin_trgm_ops);

-- Nothing may hard delete a product or a variant: SKUs stay reserved forever.
REVOKE DELETE ON catalog.products, catalog.variants FROM mc_api;

-- Safety net for the store contract: a product cannot become active without an
-- active variant, and every active variant needs a live price. Publishing (S5b)
-- owns the real flow and its messages.
-- +goose StatementBegin
CREATE FUNCTION catalog.products_active_guard() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
  IF NEW.status = 'active' AND OLD.status IS DISTINCT FROM 'active' THEN
    IF NOT EXISTS (SELECT 1 FROM catalog.variants v WHERE v.product_id = NEW.id AND v.status = 'active')
       OR EXISTS (SELECT 1 FROM catalog.variants v WHERE v.product_id = NEW.id AND v.status = 'active' AND v.price_paise IS NULL) THEN
      RAISE EXCEPTION USING ERRCODE = 'NR020', MESSAGE = 'NOT_PUBLISHABLE',
        DETAIL = 'A product needs at least one active variant and every active variant needs a price.';
    END IF;
  END IF;
  RETURN NEW;
END
$fn$;
-- +goose StatementEnd
CREATE TRIGGER products_active_guard BEFORE UPDATE OF status ON catalog.products
  FOR EACH ROW EXECUTE FUNCTION catalog.products_active_guard();

-- Options are Size and Colour only: the store contract has exactly those two columns.
CREATE TABLE catalog.product_options (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  product_id uuid NOT NULL REFERENCES catalog.products (id),
  kind       text NOT NULL CHECK (kind IN ('size', 'colour')),
  value      text NOT NULL CHECK (length(value) BETWEEN 1 AND 30),
  position   integer NOT NULL
);
CREATE UNIQUE INDEX product_options_value_key ON catalog.product_options (product_id, kind, lower(value));

-- Variants. The SKU unique key from migration 2 covers archived variants and deleted
-- products, because variant rows are never deleted.
ALTER TABLE catalog.variants
  ALTER COLUMN price_paise DROP NOT NULL,
  ADD COLUMN low_stock_threshold integer NOT NULL DEFAULT 5 CHECK (low_stock_threshold BETWEEN 0 AND 10000);
CREATE UNIQUE INDEX variants_active_combo_key ON catalog.variants (product_id, lower(size), lower(colour)) WHERE status = 'active';
CREATE INDEX variants_sku_trgm_idx ON catalog.variants USING gin (sku public.gin_trgm_ops);

-- Column level rights: only the stock functions change stock_on_hand, and a new
-- variant always starts at zero stock.
REVOKE UPDATE ON catalog.variants FROM mc_api;
GRANT UPDATE (product_id, size, colour, position, status, low_stock_threshold, price_paise, mrp_paise, updated_at)
  ON catalog.variants TO mc_api;
REVOKE INSERT ON catalog.variants FROM mc_api;
GRANT INSERT (product_id, sku, size, colour, position, status, low_stock_threshold, price_paise, mrp_paise)
  ON catalog.variants TO mc_api;

-- +goose StatementBegin
CREATE FUNCTION catalog.variants_sku_immutable() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
  RAISE EXCEPTION USING ERRCODE = 'NR022', MESSAGE = 'SKU_IMMUTABLE', DETAIL = 'A SKU never changes.';
END
$fn$;
-- +goose StatementEnd
CREATE TRIGGER variants_sku_immutable BEFORE UPDATE OF sku ON catalog.variants
  FOR EACH ROW WHEN (OLD.sku IS DISTINCT FROM NEW.sku) EXECUTE FUNCTION catalog.variants_sku_immutable();

-- Product images: position 0 is the main image. Every row has a media_usages row,
-- written by the service in the same transaction.
CREATE TABLE catalog.product_images (
  product_id uuid NOT NULL REFERENCES catalog.products (id) ON DELETE RESTRICT,
  asset_id   uuid NOT NULL REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  position   integer NOT NULL CHECK (position BETWEEN 0 AND 9),
  PRIMARY KEY (product_id, asset_id),
  CONSTRAINT product_images_position_key UNIQUE (product_id, position) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX product_images_asset_idx ON catalog.product_images (asset_id);

-- Prices: append only history. One regular price is open at a time, sales sit on top.
CREATE TABLE catalog.variant_prices (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  variant_id   uuid NOT NULL REFERENCES catalog.variants (id) ON DELETE RESTRICT,
  kind         text NOT NULL CHECK (kind IN ('regular', 'sale')),
  price_paise  bigint NOT NULL CHECK (price_paise > 0),
  mrp_paise    bigint NOT NULL CHECK (mrp_paise >= price_paise),
  starts_at    timestamptz NOT NULL,
  ends_at      timestamptz,
  note         text CHECK (length(note) <= 200),
  created_by   uuid,
  created_at   timestamptz NOT NULL DEFAULT now(),
  cancelled_at timestamptz,
  cancelled_by uuid,
  request_key  uuid,
  CONSTRAINT variant_prices_sale_ends CHECK (kind = 'regular' OR ends_at IS NOT NULL),
  CONSTRAINT variant_prices_window CHECK (ends_at IS NULL OR ends_at > starts_at)
);
CREATE INDEX variant_prices_variant_idx ON catalog.variant_prices (variant_id, starts_at DESC);
CREATE UNIQUE INDEX variant_prices_request_key ON catalog.variant_prices (variant_id, request_key) WHERE request_key IS NOT NULL;
REVOKE DELETE, TRUNCATE ON catalog.variant_prices FROM mc_api;

-- +goose StatementBegin
CREATE FUNCTION catalog.variant_prices_guard() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
  IF (NEW.id, NEW.variant_id, NEW.kind, NEW.price_paise, NEW.mrp_paise, NEW.starts_at, NEW.note, NEW.created_by, NEW.created_at, NEW.request_key)
     IS DISTINCT FROM
     (OLD.id, OLD.variant_id, OLD.kind, OLD.price_paise, OLD.mrp_paise, OLD.starts_at, OLD.note, OLD.created_by, OLD.created_at, OLD.request_key) THEN
    RAISE EXCEPTION USING ERRCODE = 'NR021', MESSAGE = 'PRICE_ROW_LOCKED',
      DETAIL = 'Only ends_at, cancelled_at and cancelled_by of a price row can change.';
  END IF;
  RETURN NEW;
END
$fn$;
-- +goose StatementEnd
CREATE TRIGGER variant_prices_guard BEFORE UPDATE ON catalog.variant_prices
  FOR EACH ROW EXECUTE FUNCTION catalog.variant_prices_guard();

-- The price in force at a moment: a sale covering it wins, else the latest regular row.
-- Cancelled rows are ignored. Plain SQL, runs with the caller's rights.
-- +goose StatementBegin
CREATE FUNCTION catalog.effective_price(p_variant_id uuid, p_at timestamptz)
RETURNS TABLE (price_paise bigint, mrp_paise bigint, kind text, starts_at timestamptz, ends_at timestamptz)
LANGUAGE sql STABLE
AS $fn$
  SELECT vp.price_paise, vp.mrp_paise, vp.kind, vp.starts_at, vp.ends_at
    FROM catalog.variant_prices vp
   WHERE vp.variant_id = p_variant_id
     AND vp.cancelled_at IS NULL
     AND vp.starts_at <= p_at
     AND (vp.ends_at IS NULL OR p_at < vp.ends_at)
   ORDER BY (vp.kind = 'sale') DESC, vp.starts_at DESC
   LIMIT 1
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.effective_price(uuid, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.effective_price(uuid, timestamptz) TO mc_api, backup_reader;

-- One rule for the three stock states, used by the product list and its filter.
-- +goose StatementBegin
CREATE FUNCTION catalog.stock_state(p_available integer, p_threshold integer) RETURNS text
LANGUAGE sql IMMUTABLE
AS $fn$
  SELECT CASE WHEN p_available <= 0 THEN 'none' WHEN p_available <= p_threshold THEN 'low' ELSE 'ok' END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.stock_state(integer, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.stock_state(integer, integer) TO mc_api, backup_reader;

-- Stock movements: a retry key and a note limit.
ALTER TABLE catalog.stock_movements
  ADD COLUMN request_key uuid,
  ADD CONSTRAINT stock_movements_note_len CHECK (length(note) <= 200);
CREATE UNIQUE INDEX stock_movements_request_key ON catalog.stock_movements (variant_id, request_key) WHERE request_key IS NOT NULL;
-- adjust_stock reads the movement a retry key points at.
GRANT SELECT ON catalog.stock_movements TO stock_owner;

-- The one way staff change stock. Owned by stock_owner like the other stock functions.
-- +goose StatementBegin
CREATE FUNCTION catalog.adjust_stock(
  p_variant_id uuid, p_mode text, p_quantity integer, p_reason text, p_actor text, p_note text, p_request_key uuid
) RETURNS TABLE (stock_on_hand integer, delta integer)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_on_hand  integer;
  v_prev     integer;
  v_delta    integer;
  v_new      integer;
  v_reserved bigint;
BEGIN
  IF p_variant_id IS NULL OR p_mode IS NULL OR p_quantity IS NULL OR p_reason IS NULL OR p_actor IS NULL
     OR p_mode NOT IN ('add', 'remove', 'set')
     OR (p_mode = 'set' AND p_quantity NOT BETWEEN 0 AND 100000)
     OR (p_mode <> 'set' AND p_quantity NOT BETWEEN 1 AND 100000)
     OR p_reason NOT IN ('restock', 'adjustment')
     OR (p_reason = 'restock' AND p_mode <> 'add')
     OR pg_catalog.length(p_actor) NOT BETWEEN 1 AND 100
     OR (p_note IS NOT NULL AND pg_catalog.length(p_note) > 200)
     OR ((p_mode <> 'add' OR p_reason = 'adjustment') AND pg_catalog.length(pg_catalog.btrim(coalesce(p_note, ''))) < 3) THEN
    RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'INVALID_ARGUMENT',
      DETAIL = 'Check the mode, quantity, reason, actor and note.';
  END IF;

  SELECT v.stock_on_hand INTO v_on_hand FROM catalog.variants v WHERE v.id = p_variant_id FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR003', MESSAGE = 'VARIANT_UNAVAILABLE', DETAIL = 'The variant does not exist.';
  END IF;

  -- A retry with the same key changes nothing and answers with the first result.
  IF p_request_key IS NOT NULL THEN
    SELECT m.delta INTO v_prev FROM catalog.stock_movements m
     WHERE m.variant_id = p_variant_id AND m.request_key = p_request_key;
    IF FOUND THEN
      RETURN QUERY SELECT v_on_hand, v_prev;
      RETURN;
    END IF;
  END IF;

  v_delta := CASE p_mode WHEN 'add' THEN p_quantity WHEN 'remove' THEN -p_quantity ELSE p_quantity - v_on_hand END;
  IF v_delta = 0 THEN
    RAISE EXCEPTION USING ERRCODE = 'NR010', MESSAGE = 'NO_CHANGE', DETAIL = 'The stock already has that number.';
  END IF;
  v_new := v_on_hand + v_delta;
  IF v_new < 0 THEN
    RAISE EXCEPTION USING ERRCODE = 'NR011', MESSAGE = 'STOCK_BELOW_ZERO', DETAIL = 'The stock cannot go below zero.';
  END IF;
  IF v_new > 100000 THEN
    RAISE EXCEPTION USING ERRCODE = 'NR013', MESSAGE = 'STOCK_TOO_HIGH', DETAIL = 'The stock cannot go above 1,00,000 for one size.';
  END IF;
  IF v_delta < 0 THEN
    SELECT coalesce(pg_catalog.sum(r.quantity), 0) INTO v_reserved
      FROM catalog.stock_reservations r
     WHERE r.variant_id = p_variant_id AND r.status = 'active' AND r.expires_at > pg_catalog.now();
    IF v_new < v_reserved THEN
      RAISE EXCEPTION USING ERRCODE = 'NR012', MESSAGE = 'BELOW_RESERVED', DETAIL = v_reserved::text;
    END IF;
  END IF;

  UPDATE catalog.variants AS v SET stock_on_hand = v_new WHERE v.id = p_variant_id;
  INSERT INTO catalog.stock_movements (variant_id, delta, reason, actor, note, request_key)
  VALUES (p_variant_id, v_delta, p_reason, p_actor, NULLIF(pg_catalog.btrim(coalesce(p_note, '')), ''), p_request_key);
  RETURN QUERY SELECT v_new, v_delta;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.adjust_stock(uuid, text, integer, text, text, text, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.adjust_stock(uuid, text, integer, text, text, text, uuid) TO mc_api;
ALTER FUNCTION catalog.adjust_stock(uuid, text, integer, text, text, text, uuid) OWNER TO stock_owner;

-- Collections.
CREATE TABLE catalog.collections (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  slug               text NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(slug) <= 120),
  name               text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
  description        text NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
  cover_asset_id     uuid REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  status             text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'archived')),
  position           integer NOT NULL,
  seo_title          text CHECK (length(seo_title) <= 70),
  seo_description    text CHECK (length(seo_description) <= 160),
  version            integer NOT NULL DEFAULT 1,
  first_published_at timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  deleted_at         timestamptz,
  deleted_by         uuid
);
CREATE UNIQUE INDEX collections_slug_live_key ON catalog.collections (slug) WHERE deleted_at IS NULL;
CREATE INDEX collections_position_idx ON catalog.collections (position, id) WHERE deleted_at IS NULL;
CREATE TRIGGER collections_touch_updated_at BEFORE UPDATE ON catalog.collections
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

CREATE TABLE catalog.collection_products (
  collection_id uuid NOT NULL REFERENCES catalog.collections (id) ON DELETE RESTRICT,
  product_id    uuid NOT NULL REFERENCES catalog.products (id) ON DELETE RESTRICT,
  position      integer NOT NULL,
  PRIMARY KEY (collection_id, product_id),
  CONSTRAINT collection_products_position_key UNIQUE (collection_id, position) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX collection_products_product_idx ON catalog.collection_products (product_id);

-- Old web addresses stay reserved for the row that had them (the store redirects in S5c).
CREATE TABLE catalog.product_slug_history (
  old_slug   text PRIMARY KEY CHECK (old_slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(old_slug) <= 120),
  product_id uuid NOT NULL REFERENCES catalog.products (id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX product_slug_history_product_idx ON catalog.product_slug_history (product_id);
CREATE TABLE catalog.collection_slug_history (
  old_slug      text PRIMARY KEY CHECK (old_slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(old_slug) <= 120),
  collection_id uuid NOT NULL REFERENCES catalog.collections (id) ON DELETE RESTRICT,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX collection_slug_history_collection_idx ON catalog.collection_slug_history (collection_id);

-- +goose Down
DROP TABLE catalog.collection_slug_history;
DROP TABLE catalog.product_slug_history;
DROP TABLE catalog.collection_products;
DROP TABLE catalog.collections;

SET ROLE stock_owner;
DROP FUNCTION catalog.adjust_stock(uuid, text, integer, text, text, text, uuid);
RESET ROLE;
REVOKE SELECT ON catalog.stock_movements FROM stock_owner;
DROP INDEX catalog.stock_movements_request_key;
ALTER TABLE catalog.stock_movements DROP CONSTRAINT stock_movements_note_len, DROP COLUMN request_key;

DROP FUNCTION catalog.stock_state(integer, integer);
DROP FUNCTION catalog.effective_price(uuid, timestamptz);
DROP TABLE catalog.variant_prices;
DROP FUNCTION catalog.variant_prices_guard();
DROP TABLE catalog.product_images;

DROP TRIGGER variants_sku_immutable ON catalog.variants;
DROP FUNCTION catalog.variants_sku_immutable();
REVOKE UPDATE, INSERT ON catalog.variants FROM mc_api;
GRANT UPDATE, INSERT ON catalog.variants TO mc_api;
DROP INDEX catalog.variants_sku_trgm_idx;
DROP INDEX catalog.variants_active_combo_key;
-- A variant without a price cannot go back to NOT NULL, so give it the smallest legal price first.
UPDATE catalog.variants SET price_paise = 1 WHERE price_paise IS NULL;
ALTER TABLE catalog.variants DROP COLUMN low_stock_threshold, ALTER COLUMN price_paise SET NOT NULL;
DROP TABLE catalog.product_options;

DROP TRIGGER products_active_guard ON catalog.products;
DROP FUNCTION catalog.products_active_guard();
GRANT DELETE ON catalog.products, catalog.variants TO mc_api;
DROP INDEX catalog.products_slug_trgm_idx;
DROP INDEX catalog.products_sub_brand_idx;
DROP INDEX catalog.products_deleted_updated_idx;
ALTER TABLE catalog.products
  DROP CONSTRAINT products_description_len,
  DROP CONSTRAINT products_gst_band_needs_rate,
  DROP CONSTRAINT products_gst_band_pair,
  DROP COLUMN deleted_by, DROP COLUMN care_email, DROP COLUMN care_phone, DROP COLUMN care_name,
  DROP COLUMN made_kind, DROP COLUMN made_on, DROP COLUMN net_quantity_unit, DROP COLUMN net_quantity_count,
  DROP COLUMN maker_address, DROP COLUMN maker_name, DROP COLUMN maker_kind, DROP COLUMN country_of_origin,
  DROP COLUMN amazon_asin, DROP COLUMN gst_band_limit_paise, DROP COLUMN gst_over_rate_bp, DROP COLUMN gst_rate_bp,
  DROP COLUMN hsn_code, DROP COLUMN seo_description, DROP COLUMN seo_title, DROP COLUMN first_published_at,
  DROP COLUMN uses_colour, DROP COLUMN uses_size, DROP COLUMN version, DROP COLUMN sub_brand_id, DROP COLUMN sku_prefix;
DROP TABLE catalog.sub_brands;
