-- +goose Up
-- Credit notes (13b-3d, CGST Act section 34, Rule 53(1A)): when an order is refunded after it left us (it came back,
-- or the courier lost it), the supply already invoiced is reduced by a credit note against that invoice. A whole
-- order comes back, so a credit note credits its invoice in full: it keeps the invoice's totals and prints the
-- invoice's lines, which never change once issued. Its own consecutive series per financial year (CN/26-27/00001)
-- comes from finance.invoice_counters inside the save that issues it. Never changed, cancelled or removed.
CREATE TABLE finance.credit_notes (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  invoice_id     uuid NOT NULL UNIQUE REFERENCES finance.invoices (id) ON DELETE RESTRICT,
  number         text NOT NULL UNIQUE CHECK (length(number) BETWEEN 1 AND 16),
  prefix         text NOT NULL CHECK (prefix ~ '^[A-Z]{2,4}$'),
  fy             text NOT NULL CHECK (fy ~ '^[0-9]{2}-[0-9]{2}$'),
  seq            integer NOT NULL CHECK (seq BETWEEN 1 AND 99999),
  note_date      date NOT NULL,
  reason         text NOT NULL CHECK (length(reason) BETWEEN 3 AND 300),
  taxable_paise  bigint NOT NULL CHECK (taxable_paise >= 0),
  cgst_paise     bigint NOT NULL CHECK (cgst_paise >= 0),
  sgst_paise     bigint NOT NULL CHECK (sgst_paise >= 0),
  igst_paise     bigint NOT NULL CHECK (igst_paise >= 0),
  total_paise    bigint NOT NULL CHECK (total_paise >= 0),
  amount_words   text NOT NULL,
  issued_by      uuid,
  issued_by_name text NOT NULL CHECK (length(issued_by_name) BETWEEN 1 AND 120),
  issued_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (prefix, fy, seq)
);
CREATE INDEX credit_notes_date_idx ON finance.credit_notes (note_date);
CREATE TRIGGER credit_notes_append_only BEFORE UPDATE OR DELETE ON finance.credit_notes
  FOR EACH ROW EXECUTE FUNCTION finance.refuse_change();
REVOKE ALL ON finance.credit_notes FROM mc_api;
GRANT SELECT, INSERT ON finance.credit_notes TO mc_api;
GRANT SELECT ON finance.credit_notes TO backup_reader;

-- +goose Down
DROP TABLE finance.credit_notes;
