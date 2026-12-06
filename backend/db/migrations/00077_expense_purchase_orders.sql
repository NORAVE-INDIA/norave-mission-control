-- Money on a purchase order (Phase 12, step 12b2, 6 Dec 2026). An expense may name the purchase order it pays, and
-- whether it is for the goods (any number: an advance and the balance) or freight and packing (any number: the courier,
-- the boxes). The order shows what was paid against its value, and its landed cost a piece takes the freight and
-- packing in. Expenses stay the one record of money paid; nothing is typed twice.
-- Plan: norave-workspace/08-strategy/tech/PHASE-12-SOURCING-PLAN.md.

-- +goose Up
ALTER TABLE finance.expenses
  ADD COLUMN purchase_order_id uuid REFERENCES finance.purchase_orders (id),
  ADD COLUMN purchase_part text CHECK (purchase_part IN ('goods', 'extra')),
  ADD CONSTRAINT expenses_purchase_part CHECK ((purchase_order_id IS NULL) = (purchase_part IS NULL));
CREATE INDEX expenses_purchase_order_idx ON finance.expenses (purchase_order_id) WHERE purchase_order_id IS NOT NULL AND status = 'recorded';

-- +goose Down
DROP INDEX finance.expenses_purchase_order_idx;
ALTER TABLE finance.expenses DROP CONSTRAINT expenses_purchase_part, DROP COLUMN purchase_part, DROP COLUMN purchase_order_id;
