-- Recurring costs (Phase 11, step 11c, 6 Dec 2026): a cost that comes every month (the domain, a tool, a subscription).
-- On its day (IST) the worker adds that month's expense by itself, once: the expense names its recurring cost and month,
-- and that pair is unique. Pause keeps the next due day; resume moves it to the next one from today, so paused months are
-- never added. A refusal (the paying partner left, no partners, an archived category) pauses the cost by itself with a
-- plain reason. Changing one changes the months to come, never an expense already added. Never removed: ended instead.
-- Plan: norave-workspace/08-strategy/tech/PHASE-11-COSTS-PLAN.md.

-- +goose Up
CREATE TABLE finance.recurring_costs (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  vendor_name     text NOT NULL CHECK (char_length(vendor_name) BETWEEN 1 AND 120),
  vendor_gstin    text CHECK (vendor_gstin IS NULL OR vendor_gstin ~ '^[0-9]{2}[A-Z0-9]{13}$'),
  vendor_id       uuid REFERENCES finance.vendors (id),
  category_id     uuid NOT NULL REFERENCES finance.expense_categories (id),
  description     text NOT NULL DEFAULT '' CHECK (char_length(description) <= 300),
  payment_mode    text NOT NULL CHECK (payment_mode IN ('upi', 'bank', 'card', 'cash', 'other')),
  paid_by         text NOT NULL CHECK (paid_by IN ('company', 'partner')),
  paid_by_partner uuid REFERENCES finance.partners (id),
  taxable_paise   bigint NOT NULL DEFAULT 0 CHECK (taxable_paise >= 0),
  cgst_paise      bigint NOT NULL DEFAULT 0 CHECK (cgst_paise >= 0),
  sgst_paise      bigint NOT NULL DEFAULT 0 CHECK (sgst_paise >= 0),
  igst_paise      bigint NOT NULL DEFAULT 0 CHECK (igst_paise >= 0),
  cess_paise      bigint NOT NULL DEFAULT 0 CHECK (cess_paise >= 0),
  total_paise     bigint NOT NULL CHECK (total_paise > 0),
  -- The day of the month it is paid; 29 to 31 fall on the last day of a shorter month.
  day_of_month    smallint NOT NULL CHECK (day_of_month BETWEEN 1 AND 31),
  starts_on       date NOT NULL,
  -- The last day a month may fall on; empty for no end. Ending one sets it to the day it ended.
  ends_on         date,
  -- The next day an expense is added (IST); empty once it has ended.
  next_due        date,
  paused_at       timestamptz,
  -- Why it paused itself, in plain words; empty when a person paused it.
  pause_reason    text NOT NULL DEFAULT '' CHECK (char_length(pause_reason) <= 200),
  version         integer NOT NULL DEFAULT 1,
  created_by      uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  created_by_name text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_by_name text NOT NULL,
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT recurring_costs_partner CHECK ((paid_by = 'partner') = (paid_by_partner IS NOT NULL)),
  CONSTRAINT recurring_costs_window CHECK (ends_on IS NULL OR ends_on >= starts_on)
);
-- The worker's question each tick: what is due and not paused.
CREATE INDEX recurring_costs_due_idx ON finance.recurring_costs (next_due) WHERE next_due IS NOT NULL AND paused_at IS NULL;
CREATE TRIGGER recurring_costs_touch_updated_at BEFORE UPDATE ON finance.recurring_costs
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();
REVOKE DELETE, TRUNCATE ON finance.recurring_costs FROM mc_api;

-- The expense a recurring cost added, and the month it is for (the first of that month): one per cost and month, ever.
ALTER TABLE finance.expenses ADD COLUMN recurring_id uuid REFERENCES finance.recurring_costs (id);
ALTER TABLE finance.expenses ADD COLUMN recurring_month date;
ALTER TABLE finance.expenses ADD CONSTRAINT expenses_recurring_pair CHECK ((recurring_id IS NULL) = (recurring_month IS NULL));
CREATE UNIQUE INDEX expenses_recurring_month_key ON finance.expenses (recurring_id, recurring_month) WHERE recurring_id IS NOT NULL;

-- +goose Down
DROP INDEX finance.expenses_recurring_month_key;
ALTER TABLE finance.expenses DROP CONSTRAINT expenses_recurring_pair;
ALTER TABLE finance.expenses DROP COLUMN recurring_month;
ALTER TABLE finance.expenses DROP COLUMN recurring_id;
DROP TABLE finance.recurring_costs;
