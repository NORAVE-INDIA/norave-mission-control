-- +goose Up
-- The shopper's copy of an order's invoice (13c-3). The store has no way to ask Mission Control for a file (calls go
-- one way, Mission Control to the store), so the PDF printed when an order is packed is also kept here, and the
-- store reads it through a view to offer Download invoice and to attach it to the On its way email. A copy is
-- written once and never changed: it is the same bytes as the original kept with the invoice.
CREATE TABLE finance.invoice_copies (
  invoice_id uuid PRIMARY KEY REFERENCES finance.invoices (id) ON DELETE RESTRICT,
  pdf        bytea NOT NULL CHECK (octet_length(pdf) BETWEEN 5 AND 2097152),
  created_at timestamptz NOT NULL DEFAULT now()
);
REVOKE ALL ON finance.invoice_copies FROM mc_api;
GRANT SELECT, INSERT ON finance.invoice_copies TO mc_api;
GRANT SELECT ON finance.invoice_copies TO backup_reader;

-- What the store sees: the issued invoice of an order, by order number. A cancelled invoice drops out at once.
-- In content_public because the store's role already reads that schema (a new schema needs the owner's setup).
CREATE VIEW content_public.order_invoices_v1 AS
SELECT i.reference AS order_number, i.number, c.pdf
  FROM finance.invoices i
  JOIN finance.invoice_copies c ON c.invoice_id = i.id
 WHERE i.status = 'issued' AND i.source = 'order';
GRANT SELECT ON content_public.order_invoices_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW content_public.order_invoices_v1;
DROP TABLE finance.invoice_copies;
