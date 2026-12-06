-- Receiving purchase orders (Phase 12, step 12b1, 6 Dec 2026). What came in against each line of an order: from
-- Receive on the order (into stock through Stock in, one row per size per save, with the save's request key so a retried
-- save adds nothing twice) or from the batch's Arrived (one row per size, its good pieces). Kept forever, never changed.
-- Plan: norave-workspace/08-strategy/tech/PHASE-12-SOURCING-PLAN.md.

-- +goose Up
CREATE TABLE finance.purchase_order_receipts (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  po_id            uuid NOT NULL,
  variant_id       uuid NOT NULL,
  quantity         integer NOT NULL CHECK (quantity BETWEEN 1 AND 10000),
  source           text NOT NULL CHECK (source IN ('stock', 'batch')),
  request_key      uuid,
  received_by      uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  received_by_name text NOT NULL,
  received_at      timestamptz NOT NULL DEFAULT now(),
  -- Only a size on the order is received against it.
  FOREIGN KEY (po_id, variant_id) REFERENCES finance.purchase_order_lines (po_id, variant_id),
  CONSTRAINT purchase_order_receipts_key CHECK ((source = 'stock') = (request_key IS NOT NULL))
);
-- A save retried with its key adds nothing twice; a batch arrives once.
CREATE UNIQUE INDEX purchase_order_receipts_save_key ON finance.purchase_order_receipts (po_id, variant_id, request_key) WHERE request_key IS NOT NULL;
CREATE UNIQUE INDEX purchase_order_receipts_batch_key ON finance.purchase_order_receipts (po_id, variant_id) WHERE source = 'batch';
CREATE INDEX purchase_order_receipts_po_idx ON finance.purchase_order_receipts (po_id);

-- What came in is never changed or removed.
REVOKE UPDATE, DELETE, TRUNCATE ON finance.purchase_order_receipts FROM mc_api;

-- +goose Down
DROP TABLE finance.purchase_order_receipts;
