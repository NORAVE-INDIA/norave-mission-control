-- +goose Up
-- GST invoices (S6d). A draft can change freely and has no number. Issuing takes the next number of the series
-- from finance.invoice_counters inside the same transaction, copies the seller details in force and works out the
-- tax, and from then on the invoice is a legal record: only cancelling (with a reason) is allowed, and its lines
-- never change. Invoices are never deleted; a draft that is not wanted is set aside as discarded.

CREATE TABLE finance.invoices (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  status            text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'issued', 'cancelled', 'discarded')),
  source            text NOT NULL DEFAULT 'blank' CHECK (source IN ('blank', 'product', 'order', 'amazon_order')),
  reference         text NOT NULL DEFAULT '' CHECK (length(reference) <= 40),
  -- The number, its series and place in it: set only when issued.
  number            text UNIQUE CHECK (length(number) <= 16),
  prefix            text CHECK (prefix ~ '^[A-Z]{2,4}$'),
  fy                text CHECK (fy ~ '^[0-9]{2}-[0-9]{2}$'),
  seq               integer CHECK (seq BETWEEN 1 AND 99999),
  invoice_date      date,
  -- Buyer. A business buyer adds its GSTIN.
  buyer_name        text NOT NULL DEFAULT '' CHECK (length(buyer_name) <= 120),
  buyer_gstin       text NOT NULL DEFAULT '' CHECK (buyer_gstin = '' OR buyer_gstin ~ '^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$'),
  buyer_phone       text NOT NULL DEFAULT '' CHECK (buyer_phone ~ '^([0-9]{10})?$'),
  buyer_email       text NOT NULL DEFAULT '' CHECK (length(buyer_email) <= 254),
  bill_line1        text NOT NULL DEFAULT '' CHECK (length(bill_line1) <= 120),
  bill_line2        text NOT NULL DEFAULT '' CHECK (length(bill_line2) <= 120),
  bill_city         text NOT NULL DEFAULT '' CHECK (length(bill_city) <= 60),
  bill_pincode      text NOT NULL DEFAULT '' CHECK (bill_pincode ~ '^([1-9][0-9]{5})?$'),
  bill_state        text NOT NULL DEFAULT '' CHECK (bill_state ~ '^([0-9]{2})?$'),
  ship_same         boolean NOT NULL DEFAULT true,
  ship_name         text NOT NULL DEFAULT '' CHECK (length(ship_name) <= 120),
  ship_line1        text NOT NULL DEFAULT '' CHECK (length(ship_line1) <= 120),
  ship_line2        text NOT NULL DEFAULT '' CHECK (length(ship_line2) <= 120),
  ship_city         text NOT NULL DEFAULT '' CHECK (length(ship_city) <= 60),
  ship_pincode      text NOT NULL DEFAULT '' CHECK (ship_pincode ~ '^([1-9][0-9]{5})?$'),
  ship_state        text NOT NULL DEFAULT '' CHECK (ship_state ~ '^([0-9]{2})?$'),
  place_of_supply   text NOT NULL DEFAULT '' CHECK (place_of_supply ~ '^([0-9]{2})?$'),
  notes             text NOT NULL DEFAULT '' CHECK (length(notes) <= 300),
  -- The seller as it was when issued, copied so a later change never alters this invoice.
  seller_profile_id uuid REFERENCES finance.seller_profiles (id) ON DELETE RESTRICT,
  seller            jsonb,
  interstate        boolean NOT NULL DEFAULT false,
  taxable_paise     bigint NOT NULL DEFAULT 0 CHECK (taxable_paise >= 0),
  cgst_paise        bigint NOT NULL DEFAULT 0 CHECK (cgst_paise >= 0),
  sgst_paise        bigint NOT NULL DEFAULT 0 CHECK (sgst_paise >= 0),
  igst_paise        bigint NOT NULL DEFAULT 0 CHECK (igst_paise >= 0),
  total_paise       bigint NOT NULL DEFAULT 0 CHECK (total_paise >= 0),
  amount_words      text NOT NULL DEFAULT '',
  -- The printed copy (S6e), set once after issue.
  pdf_key           text,
  pdf_sha256        text CHECK (pdf_sha256 ~ '^[0-9a-f]{64}$'),
  cancel_reason     text CHECK (length(cancel_reason) BETWEEN 1 AND 300),
  created_by        uuid,
  created_by_name   text NOT NULL,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_by_name   text NOT NULL,
  updated_at        timestamptz NOT NULL DEFAULT now(),
  issued_by         uuid,
  issued_by_name    text,
  issued_at         timestamptz,
  cancelled_by      uuid,
  cancelled_by_name text,
  cancelled_at      timestamptz,
  CONSTRAINT invoices_issued_complete CHECK (status IN ('draft', 'discarded') OR (
    number IS NOT NULL AND prefix IS NOT NULL AND fy IS NOT NULL AND seq IS NOT NULL AND invoice_date IS NOT NULL
    AND seller IS NOT NULL AND seller_profile_id IS NOT NULL AND issued_at IS NOT NULL AND buyer_name <> ''
    AND place_of_supply <> '' AND bill_state <> '')),
  CONSTRAINT invoices_draft_unnumbered CHECK (status NOT IN ('draft', 'discarded') OR number IS NULL),
  CONSTRAINT invoices_cancel_complete CHECK ((status = 'cancelled') = (cancel_reason IS NOT NULL AND cancelled_at IS NOT NULL)),
  CONSTRAINT invoices_reference_needed CHECK (source IN ('blank', 'product') OR reference <> '')
);

-- One issued invoice per order or Amazon order: a second one would count the same sale twice in GST.
CREATE UNIQUE INDEX invoices_reference_issued_key ON finance.invoices (lower(reference)) WHERE status = 'issued' AND reference <> '';
-- The one search box: number, reference, phone, email, name, amount, date; and the list order.
CREATE INDEX invoices_reference_idx ON finance.invoices (lower(reference)) WHERE reference <> '';
CREATE INDEX invoices_phone_idx ON finance.invoices (buyer_phone) WHERE buyer_phone <> '';
CREATE INDEX invoices_email_idx ON finance.invoices (lower(buyer_email)) WHERE buyer_email <> '';
CREATE INDEX invoices_name_trgm_idx ON finance.invoices USING gin (buyer_name public.gin_trgm_ops);
CREATE INDEX invoices_number_trgm_idx ON finance.invoices USING gin (number public.gin_trgm_ops);
CREATE INDEX invoices_total_idx ON finance.invoices (total_paise);
CREATE INDEX invoices_date_idx ON finance.invoices (invoice_date);
CREATE INDEX invoices_list_idx ON finance.invoices (status, updated_at DESC, id DESC);

CREATE TABLE finance.invoice_lines (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  invoice_id       uuid NOT NULL REFERENCES finance.invoices (id) ON DELETE RESTRICT,
  position         integer NOT NULL CHECK (position BETWEEN 0 AND 99),
  product_id       uuid REFERENCES catalog.products (id) ON DELETE RESTRICT,
  variant_id       uuid REFERENCES catalog.variants (id) ON DELETE RESTRICT,
  sku              text NOT NULL DEFAULT '' CHECK (length(sku) <= 40),
  description      text NOT NULL CHECK (length(description) BETWEEN 1 AND 200),
  hsn              text NOT NULL CHECK (hsn ~ '^[0-9]{4}([0-9]{2}([0-9]{2})?)?$'),
  quantity         integer NOT NULL CHECK (quantity BETWEEN 1 AND 10000),
  unit             text NOT NULL CHECK (unit IN ('NOS', 'PRS', 'SET')),
  price_paise      bigint NOT NULL CHECK (price_paise BETWEEN 1 AND 100000000),
  discount_paise   bigint NOT NULL DEFAULT 0 CHECK (discount_paise >= 0),
  -- The product's rate rule as it was, and what it gave.
  base_rate_bp     integer NOT NULL CHECK (base_rate_bp IN (0, 300, 500, 1200, 1800, 2800)),
  over_rate_bp     integer CHECK (over_rate_bp IN (0, 300, 500, 1200, 1800, 2800)),
  band_limit_paise bigint CHECK (band_limit_paise > 0),
  rate_bp          integer NOT NULL CHECK (rate_bp IN (0, 300, 500, 1200, 1800, 2800)),
  taxable_paise    bigint NOT NULL CHECK (taxable_paise >= 0),
  cgst_paise       bigint NOT NULL CHECK (cgst_paise >= 0),
  sgst_paise       bigint NOT NULL CHECK (sgst_paise >= 0),
  igst_paise       bigint NOT NULL CHECK (igst_paise >= 0),
  total_paise      bigint NOT NULL CHECK (total_paise >= 0),
  CONSTRAINT invoice_lines_position_key UNIQUE (invoice_id, position),
  CONSTRAINT invoice_lines_band_pair CHECK ((over_rate_bp IS NULL) = (band_limit_paise IS NULL)),
  CONSTRAINT invoice_lines_adds_up CHECK (taxable_paise + cgst_paise + sgst_paise + igst_paise = total_paise),
  CONSTRAINT invoice_lines_discount_fits CHECK (discount_paise <= price_paise * quantity)
);
CREATE INDEX invoice_lines_invoice_idx ON finance.invoice_lines (invoice_id, position);
CREATE INDEX invoice_lines_sku_idx ON finance.invoice_lines (lower(sku)) WHERE sku <> '';

-- What happened to each invoice, shown on its page next to the audit log. Emails are masked before they get here.
CREATE TABLE finance.invoice_events (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  invoice_id uuid NOT NULL REFERENCES finance.invoices (id) ON DELETE RESTRICT,
  kind       text NOT NULL CHECK (kind IN ('created', 'edited', 'issued', 'downloaded', 'emailed', 'printed', 'cancelled', 'discarded')),
  detail     text NOT NULL DEFAULT '' CHECK (length(detail) <= 300),
  actor_id   uuid,
  actor_name text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX invoice_events_invoice_idx ON finance.invoice_events (invoice_id, created_at DESC, id DESC);

-- +goose StatementBegin
-- An issued invoice may only be cancelled (status, reason, who and when) or get its printed copy once. A cancelled
-- or discarded one is final. A draft may change, but cannot be numbered except by becoming issued.
CREATE FUNCTION finance.guard_invoice() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  allowed text[] := ARRAY['status', 'cancel_reason', 'cancelled_by', 'cancelled_by_name', 'cancelled_at', 'pdf_key', 'pdf_sha256'];
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'invoices are never deleted' USING ERRCODE = 'check_violation';
  END IF;
  IF OLD.status = 'draft' THEN
    RETURN NEW;
  END IF;
  IF OLD.status IN ('cancelled', 'discarded') THEN
    RAISE EXCEPTION 'a cancelled or discarded invoice cannot change' USING ERRCODE = 'check_violation';
  END IF;
  -- Issued: everything but the allowed columns stays exactly as it was.
  IF (to_jsonb(NEW) - allowed) IS DISTINCT FROM (to_jsonb(OLD) - allowed) THEN
    RAISE EXCEPTION 'an issued invoice cannot change' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status NOT IN ('issued', 'cancelled') THEN
    RAISE EXCEPTION 'an issued invoice can only be cancelled' USING ERRCODE = 'check_violation';
  END IF;
  IF OLD.pdf_key IS NOT NULL AND (NEW.pdf_key IS DISTINCT FROM OLD.pdf_key OR NEW.pdf_sha256 IS DISTINCT FROM OLD.pdf_sha256) THEN
    RAISE EXCEPTION 'the printed copy of an invoice is kept as it is' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER invoices_guard BEFORE UPDATE OR DELETE ON finance.invoices
  FOR EACH ROW EXECUTE FUNCTION finance.guard_invoice();

-- +goose StatementBegin
-- Lines change only while their invoice is a draft.
CREATE FUNCTION finance.guard_invoice_line() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  st text;
BEGIN
  SELECT status INTO st FROM finance.invoices WHERE id = CASE WHEN TG_OP = 'DELETE' THEN OLD.invoice_id ELSE NEW.invoice_id END;
  IF st IS DISTINCT FROM 'draft' THEN
    RAISE EXCEPTION 'the lines of an issued invoice cannot change' USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'UPDATE' AND NEW.invoice_id <> OLD.invoice_id THEN
    RAISE EXCEPTION 'a line cannot move to another invoice' USING ERRCODE = 'check_violation';
  END IF;
  RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER invoice_lines_guard BEFORE INSERT OR UPDATE OR DELETE ON finance.invoice_lines
  FOR EACH ROW EXECUTE FUNCTION finance.guard_invoice_line();

CREATE TRIGGER invoice_events_append_only BEFORE UPDATE OR DELETE ON finance.invoice_events
  FOR EACH ROW EXECUTE FUNCTION finance.refuse_change();

REVOKE ALL ON finance.invoices, finance.invoice_lines, finance.invoice_events FROM mc_api;
GRANT SELECT, INSERT, UPDATE ON finance.invoices TO mc_api;
GRANT SELECT, INSERT, UPDATE, DELETE ON finance.invoice_lines TO mc_api;
GRANT SELECT, INSERT ON finance.invoice_events TO mc_api;
GRANT SELECT ON finance.invoices, finance.invoice_lines, finance.invoice_events TO backup_reader;

-- +goose Down
DROP TABLE finance.invoice_events;
DROP TABLE finance.invoice_lines;
DROP TABLE finance.invoices;
DROP FUNCTION finance.guard_invoice_line();
DROP FUNCTION finance.guard_invoice();
