-- Barcodes (S17a, 3 Dec 2026). One barcode per size (variant), never per product. A code is EAN-13 text, its last
-- digit checked here as well as in Go and on the screen. Kinds: gs1 (a real worldwide number, or one printed by a
-- supplier) and inhouse (made by Mission Control, starting with 200, from a sequence that never repeats; GS1 keeps
-- 20 to 29 for use inside a business, so these never clash with a real product).
-- Locked once saved: the guard trigger refuses any change to a code, its size or its kind, and any delete. Retiring
-- one (replacing it, S17a-2) needs the change confirmed in the same transaction. A code is never given again, even
-- after it is retired. The store has no rights here; it will see only a GS1 code through its public view (S17d).

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION catalog.ean13_ok(p_code text) RETURNS boolean
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog
AS $$
  SELECT p_code ~ '^[0-9]{13}$'
     AND (10 - (SELECT sum(substr(p_code, i, 1)::int * CASE WHEN i % 2 = 0 THEN 3 ELSE 1 END)
                FROM generate_series(1, 12) AS i) % 10) % 10 = substr(p_code, 13, 1)::int
$$;
-- +goose StatementEnd
GRANT EXECUTE ON FUNCTION catalog.ean13_ok(text) TO mc_api;

CREATE SEQUENCE catalog.inhouse_barcode_seq AS bigint MINVALUE 1 MAXVALUE 999999999 NO CYCLE;

CREATE TABLE catalog.barcodes (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  variant_id     uuid NOT NULL REFERENCES catalog.variants (id) ON DELETE RESTRICT,
  code           text NOT NULL CHECK (catalog.ean13_ok(code)),
  kind           text NOT NULL CHECK (kind IN ('gs1', 'inhouse')),
  status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'retired')),
  set_by         uuid,
  set_by_label   text NOT NULL CHECK (length(set_by_label) BETWEEN 1 AND 120),
  set_at         timestamptz NOT NULL DEFAULT now(),
  retired_by     uuid,
  retired_at     timestamptz,
  retired_reason text CHECK (length(retired_reason) <= 300),
  replaced_by    uuid REFERENCES catalog.barcodes (id) ON DELETE RESTRICT,
  CONSTRAINT barcodes_inhouse_prefix CHECK (kind <> 'inhouse' OR code LIKE '2%'),
  CONSTRAINT barcodes_retired CHECK ((status = 'retired') = (retired_at IS NOT NULL)),
  CONSTRAINT barcodes_retired_reason CHECK (status = 'active' OR retired_reason IS NOT NULL)
);
-- A code belongs to one size forever, so it is never given again, even after it is retired.
CREATE UNIQUE INDEX barcodes_code_key ON catalog.barcodes (code);
-- One active barcode per size.
CREATE UNIQUE INDEX barcodes_one_active ON catalog.barcodes (variant_id) WHERE status = 'active';

-- +goose StatementBegin
CREATE FUNCTION catalog.barcodes_guard() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    -- Only the database tests' clean up may remove rows: it turns on norave.barcode_cleanup in its own session, and only
    -- rows of test products (web address test-...) go. The app's own login has no delete right on this table at all.
    IF coalesce(current_setting('norave.barcode_cleanup', true), '') = 'test-data'
       AND EXISTS (SELECT 1 FROM catalog.variants v JOIN catalog.products p ON p.id = v.product_id
                   WHERE v.id = OLD.variant_id AND p.slug LIKE 'test-%') THEN
      RETURN OLD;
    END IF;
    RAISE EXCEPTION USING ERRCODE = 'NR030', MESSAGE = 'BARCODE_LOCKED', DETAIL = 'A barcode is never deleted.';
  END IF;
  IF NEW.code IS DISTINCT FROM OLD.code OR NEW.variant_id IS DISTINCT FROM OLD.variant_id OR NEW.kind IS DISTINCT FROM OLD.kind
     OR NEW.set_by IS DISTINCT FROM OLD.set_by OR NEW.set_at IS DISTINCT FROM OLD.set_at OR NEW.set_by_label IS DISTINCT FROM OLD.set_by_label THEN
    RAISE EXCEPTION USING ERRCODE = 'NR030', MESSAGE = 'BARCODE_LOCKED', DETAIL = 'A barcode, its size and its kind never change.';
  END IF;
  IF OLD.status = 'retired' THEN
    RAISE EXCEPTION USING ERRCODE = 'NR030', MESSAGE = 'BARCODE_LOCKED', DETAIL = 'A retired barcode stays retired.';
  END IF;
  -- Retiring is the guarded change (S17a-2): the service sets this flag inside the transaction that also writes the
  -- confirmed change to the audit log, so a script or a bug cannot retire a barcode on its own.
  IF NEW.status = 'retired' AND coalesce(current_setting('norave.barcode_change', true), '') <> 'confirmed' THEN
    RAISE EXCEPTION USING ERRCODE = 'NR030', MESSAGE = 'BARCODE_LOCKED', DETAIL = 'Retiring a barcode needs a confirmed change.';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER barcodes_guard BEFORE UPDATE OR DELETE ON catalog.barcodes
  FOR EACH ROW EXECUTE FUNCTION catalog.barcodes_guard();
-- A barcode is never removed by the app, whatever the trigger allows.
REVOKE DELETE, TRUNCATE ON catalog.barcodes FROM mc_api;

-- +goose Down
DROP TABLE catalog.barcodes;
DROP FUNCTION catalog.barcodes_guard();
DROP SEQUENCE catalog.inhouse_barcode_seq;
DROP FUNCTION catalog.ean13_ok(text);
