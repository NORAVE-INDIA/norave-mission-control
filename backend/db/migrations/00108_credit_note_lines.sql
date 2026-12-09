-- +goose Up
-- Credit notes for some lines of an invoice (Phase 5b5, CGST Act section 34). A return settles some pieces of a
-- delivered order: each refunded piece, and each piece exchanged for another size, reduces the supply invoiced at
-- packing, so the invoice gets a credit note for just those pieces. An invoice may now have several credit notes,
-- one per return (return_number keeps a retry from making a second); a note for some lines keeps them in
-- finance.credit_note_lines, each line's share of its invoice line. A note without lines (13b-3d, a whole order
-- refunded after it left us) still credits its invoice in full. Never changed or removed, like the notes.
ALTER TABLE finance.credit_notes DROP CONSTRAINT credit_notes_invoice_id_key;
CREATE INDEX credit_notes_invoice_idx ON finance.credit_notes (invoice_id);
ALTER TABLE finance.credit_notes ADD COLUMN return_number text UNIQUE CHECK (return_number ~ '^R-[0-9]{1,9}$');

CREATE TABLE finance.credit_note_lines (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  credit_note_id  uuid NOT NULL REFERENCES finance.credit_notes (id) ON DELETE RESTRICT,
  invoice_line_id uuid NOT NULL REFERENCES finance.invoice_lines (id) ON DELETE RESTRICT,
  quantity        integer NOT NULL CHECK (quantity BETWEEN 1 AND 10000),
  taxable_paise   bigint NOT NULL CHECK (taxable_paise >= 0),
  cgst_paise      bigint NOT NULL CHECK (cgst_paise >= 0),
  sgst_paise      bigint NOT NULL CHECK (sgst_paise >= 0),
  igst_paise      bigint NOT NULL CHECK (igst_paise >= 0),
  total_paise     bigint NOT NULL CHECK (total_paise >= 0),
  UNIQUE (credit_note_id, invoice_line_id)
);
-- What a line was credited before is read when the next note credits it.
CREATE INDEX credit_note_lines_invoice_line_idx ON finance.credit_note_lines (invoice_line_id);
CREATE TRIGGER credit_note_lines_append_only BEFORE UPDATE OR DELETE ON finance.credit_note_lines
  FOR EACH ROW EXECUTE FUNCTION finance.refuse_change();
REVOKE ALL ON finance.credit_note_lines FROM mc_api;
GRANT SELECT, INSERT ON finance.credit_note_lines TO mc_api;
GRANT SELECT ON finance.credit_note_lines TO backup_reader;

-- +goose Down
DROP TABLE finance.credit_note_lines;
ALTER TABLE finance.credit_notes DROP COLUMN return_number;
DROP INDEX finance.credit_notes_invoice_idx;
ALTER TABLE finance.credit_notes ADD CONSTRAINT credit_notes_invoice_id_key UNIQUE (invoice_id);
