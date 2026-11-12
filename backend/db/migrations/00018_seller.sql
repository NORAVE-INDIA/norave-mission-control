-- +goose Up
-- Seller details for invoices (S6c): who NORAVE is on paper, its logo and signature, and the invoice series.
-- Every save is a new version and old versions are never changed, so an invoice can always be printed again
-- exactly as it was issued, even after the trade name or the address changes.

-- The signature image: a see-through PNG of the signatory's signature, trimmed. It is printed on every invoice a
-- customer receives, so it is not a secret, but only Mission Control serves it, behind login.
CREATE TABLE finance.seller_signatures (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  png             bytea NOT NULL CHECK (octet_length(png) BETWEEN 100 AND 400000),
  sha256          text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
  width           integer NOT NULL CHECK (width BETWEEN 1 AND 1200),
  height          integer NOT NULL CHECK (height BETWEEN 1 AND 600),
  method          text NOT NULL CHECK (method IN ('drawn', 'typed', 'uploaded')),
  created_by      uuid,
  created_by_name text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE finance.seller_profiles (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  version         integer NOT NULL UNIQUE CHECK (version >= 1),
  legal_name      text NOT NULL CHECK (length(legal_name) BETWEEN 1 AND 120),
  trade_name      text NOT NULL CHECK (length(trade_name) BETWEEN 1 AND 120),
  gstin           text NOT NULL CHECK (gstin ~ '^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$'),
  state_code      text GENERATED ALWAYS AS (substring(gstin FROM 1 FOR 2)) STORED,
  pan             text GENERATED ALWAYS AS (substring(gstin FROM 3 FOR 10)) STORED,
  address_line1   text NOT NULL CHECK (length(address_line1) BETWEEN 1 AND 120),
  address_line2   text NOT NULL DEFAULT '' CHECK (length(address_line2) <= 120),
  city            text NOT NULL CHECK (length(city) BETWEEN 1 AND 60),
  pincode         text NOT NULL CHECK (pincode ~ '^[1-9][0-9]{5}$'),
  email           text NOT NULL DEFAULT '' CHECK (length(email) <= 254),
  phone           text NOT NULL DEFAULT '' CHECK (phone ~ '^([0-9]{10})?$'),
  logo_asset_id   uuid REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  signature_id    uuid REFERENCES finance.seller_signatures (id) ON DELETE RESTRICT,
  signatory_name  text NOT NULL DEFAULT '' CHECK (length(signatory_name) <= 80),
  signatory_title text NOT NULL DEFAULT 'Authorised signatory' CHECK (length(signatory_title) <= 60),
  series_prefix   text NOT NULL DEFAULT 'NRV' CHECK (series_prefix ~ '^[A-Z]{2,4}$'),
  terms           text NOT NULL DEFAULT '' CHECK (length(terms) <= 600),
  footer          text NOT NULL DEFAULT '' CHECK (length(footer) <= 200),
  created_by      uuid,
  created_by_name text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now()
);

-- Versions and signatures are only ever added: no rights to change them, and a trigger as a second lock.
-- +goose StatementBegin
CREATE FUNCTION finance.refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'finance records cannot be changed or removed' USING ERRCODE = 'check_violation';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER seller_profiles_append_only BEFORE UPDATE OR DELETE ON finance.seller_profiles
  FOR EACH ROW EXECUTE FUNCTION finance.refuse_change();
CREATE TRIGGER seller_signatures_append_only BEFORE UPDATE OR DELETE ON finance.seller_signatures
  FOR EACH ROW EXECUTE FUNCTION finance.refuse_change();

-- The next number of each series in each financial year ("26-27"). Taken only inside the transaction that issues
-- an invoice (S6d), with the row locked, so the series has no gaps and no repeats.
CREATE TABLE finance.invoice_counters (
  prefix      text NOT NULL CHECK (prefix ~ '^[A-Z]{2,4}$'),
  fy          text NOT NULL CHECK (fy ~ '^[0-9]{2}-[0-9]{2}$'),
  next_number integer NOT NULL DEFAULT 1 CHECK (next_number BETWEEN 1 AND 99999),
  PRIMARY KEY (prefix, fy)
);

REVOKE ALL ON finance.seller_profiles, finance.seller_signatures, finance.invoice_counters FROM mc_api;
GRANT SELECT, INSERT ON finance.seller_profiles, finance.seller_signatures TO mc_api;
GRANT SELECT, INSERT, UPDATE ON finance.invoice_counters TO mc_api;
GRANT SELECT ON finance.seller_profiles, finance.seller_signatures, finance.invoice_counters TO backup_reader;

-- +goose Down
DROP TABLE finance.invoice_counters;
DROP TABLE finance.seller_profiles;
DROP TABLE finance.seller_signatures;
DROP FUNCTION finance.refuse_change();
