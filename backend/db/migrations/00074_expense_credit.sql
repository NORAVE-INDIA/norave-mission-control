-- Input credit by hand (Phase 11, step 11d, 6 Dec 2026). Whether an expense's GST may be claimed back is worked out
-- from the bill (its category or the expense's own eligibility, the seller's GSTIN, reverse charge, a bill number); what
-- only a person can know is kept here, set by owners, admins and finance: the bill was seen in the GSTR-2B of a month,
-- or its credit is blocked by hand (gifts, free samples, food, cab rides). No row: worked out from the bill alone.
-- Clearing a mark removes its row; who set and cleared it stays in the audit log. 11e (GSTR-2B upload) sets "seen" from
-- the real file. Plan: norave-workspace/08-strategy/tech/PHASE-11-COSTS-PLAN.md.

-- +goose Up
CREATE TABLE finance.expense_credit (
  expense_id   uuid PRIMARY KEY REFERENCES finance.expenses (id),
  state        text NOT NULL CHECK (state IN ('seen', 'blocked')),
  -- The GSTR-2B month the bill was seen in (its first day); only for seen.
  gstr2b_month date CHECK (gstr2b_month IS NULL OR extract(day FROM gstr2b_month) = 1),
  set_by       uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  set_by_name  text NOT NULL,
  set_at       timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT expense_credit_month CHECK ((state = 'seen') = (gstr2b_month IS NOT NULL))
);

-- +goose Down
DROP TABLE finance.expense_credit;
