-- Purchase orders (Phase 12, step 12a, 6 Dec 2026): an order to a vendor for pieces of some sizes, at a price a piece
-- before GST, by an expected day, optionally filling one pre-order batch. Numbered PO-0001 up from one sequence, never
-- reused (a cancelled PO keeps its number). Draft lines change freely; once ordered they are fixed (a trigger keeps it
-- so whatever the caller). Never removed: cancelled or closed instead. Receiving comes in 12b.
-- Plan: norave-workspace/08-strategy/tech/PHASE-12-SOURCING-PLAN.md.

-- +goose Up
CREATE SEQUENCE finance.purchase_order_number;

CREATE TABLE finance.purchase_orders (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  number          integer NOT NULL DEFAULT nextval('finance.purchase_order_number') UNIQUE,
  vendor_id       uuid NOT NULL REFERENCES finance.vendors (id),
  batch_id        uuid REFERENCES catalog.batches (id),
  state           text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'ordered', 'received', 'closed_short', 'cancelled')),
  -- The day the maker said it will be ready; needed to order.
  expected_on     date,
  note            text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
  ordered_at      timestamptz,
  ordered_by_name text,
  -- Why it was cancelled or closed short.
  end_reason      text CHECK (end_reason IS NULL OR char_length(end_reason) BETWEEN 1 AND 300),
  ended_at        timestamptz,
  ended_by_name   text,
  version         integer NOT NULL DEFAULT 1,
  created_by      uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  created_by_name text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_by_name text NOT NULL,
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT purchase_orders_ordered CHECK (state IN ('draft', 'cancelled') OR (ordered_at IS NOT NULL AND expected_on IS NOT NULL)),
  CONSTRAINT purchase_orders_ended CHECK ((state IN ('cancelled', 'closed_short')) = (end_reason IS NOT NULL AND ended_at IS NOT NULL))
);
-- One live PO per batch.
CREATE UNIQUE INDEX purchase_orders_batch_key ON finance.purchase_orders (batch_id) WHERE batch_id IS NOT NULL AND state <> 'cancelled';
CREATE INDEX purchase_orders_vendor_idx ON finance.purchase_orders (vendor_id, created_at DESC);
CREATE INDEX purchase_orders_recent_idx ON finance.purchase_orders (created_at DESC);
-- The late dot's question: ordered, and the expected day gone by.
CREATE INDEX purchase_orders_due_idx ON finance.purchase_orders (expected_on) WHERE state = 'ordered';
CREATE TRIGGER purchase_orders_touch_updated_at BEFORE UPDATE ON finance.purchase_orders
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

CREATE TABLE finance.purchase_order_lines (
  po_id       uuid NOT NULL REFERENCES finance.purchase_orders (id),
  variant_id  uuid NOT NULL REFERENCES catalog.variants (id),
  position    integer NOT NULL CHECK (position BETWEEN 0 AND 199),
  quantity    integer NOT NULL CHECK (quantity BETWEEN 1 AND 10000),
  -- The price a piece before GST.
  price_paise bigint NOT NULL CHECK (price_paise BETWEEN 0 AND 100000000),
  PRIMARY KEY (po_id, variant_id)
);
CREATE INDEX purchase_order_lines_variant_idx ON finance.purchase_order_lines (variant_id);

-- Lines change only while their PO is a draft.
-- +goose StatementBegin
CREATE FUNCTION finance.purchase_order_lines_draft_only() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
BEGIN
  IF (SELECT state FROM finance.purchase_orders WHERE id = COALESCE(NEW.po_id, OLD.po_id)) IS DISTINCT FROM 'draft' THEN
    RAISE EXCEPTION USING ERRCODE = 'NR024', MESSAGE = 'PO_LINES_FIXED',
      DETAIL = 'A purchase order''s lines change only while it is a draft.';
  END IF;
  RETURN COALESCE(NEW, OLD);
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER purchase_order_lines_draft_only BEFORE INSERT OR UPDATE OR DELETE ON finance.purchase_order_lines
  FOR EACH ROW EXECUTE FUNCTION finance.purchase_order_lines_draft_only();

-- A PO is never removed; its lines go only while it is a draft (the trigger above).
REVOKE DELETE, TRUNCATE ON finance.purchase_orders FROM mc_api;

-- +goose Down
DROP TABLE finance.purchase_order_lines;
DROP FUNCTION finance.purchase_order_lines_draft_only();
DROP TABLE finance.purchase_orders;
DROP SEQUENCE finance.purchase_order_number;
