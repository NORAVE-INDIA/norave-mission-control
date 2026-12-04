-- Barcodes on invoices (Phase 3, step 3-3, 4 Dec 2026). Each line keeps the barcode its size had when the invoice was
-- issued, copied in the same transaction that issues it (while the lines may still change), so an issued invoice
-- never changes afterwards. Invoices issued before this keep an empty barcode.

-- +goose Up
ALTER TABLE finance.invoice_lines ADD COLUMN barcode text NOT NULL DEFAULT ''
  CONSTRAINT invoice_lines_barcode_shape CHECK (barcode = '' OR barcode ~ '^[0-9]{13}$');

-- +goose Down
ALTER TABLE finance.invoice_lines DROP COLUMN barcode;
