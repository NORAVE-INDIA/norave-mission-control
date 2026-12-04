-- Expenses (Phase 9, step 9b, 5 Dec 2026). Every expense is the company's; its split between the partners is worked
-- out when it is saved and stored per partner, so later changes to the partners never move it. Paid by the company or
-- by one partner. The bill's own GST facts are kept for matching with GSTR-2B later (Phase 11): its date, place of
-- supply, reverse charge, cess, and whether input credit may be claimed. Nothing is deleted: an expense is marked
-- deleted with a reason, leaves the balances and stays in the audit log. Bills attach in 9c, balances come in 9d.
-- Plan: norave-workspace/08-strategy/tech/PHASE-9-EXPENSES-PLAN.md.

-- +goose Up
CREATE TABLE finance.expense_categories (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 40),
  -- Whether GST paid on it may be claimed back as input credit (food, for one, is blocked).
  input_credit text NOT NULL CHECK (input_credit IN ('eligible', 'blocked')),
  position     integer NOT NULL,
  archived_at  timestamptz
);
CREATE UNIQUE INDEX expense_categories_name_key ON finance.expense_categories (lower(name));
INSERT INTO finance.expense_categories (name, input_credit, position) VALUES
  ('Stock purchase', 'eligible', 1), ('Packaging', 'eligible', 2), ('Shipping', 'eligible', 3),
  ('Marketplace fees', 'eligible', 4), ('Software and tools', 'eligible', 5), ('Marketing', 'eligible', 6),
  ('Professional fees', 'eligible', 7), ('Government and filings', 'blocked', 8), ('Travel', 'eligible', 9),
  ('Office', 'eligible', 10), ('Food and refreshments', 'blocked', 11), ('Other', 'eligible', 12);

CREATE TABLE finance.expenses (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  status           text NOT NULL DEFAULT 'recorded' CHECK (status IN ('recorded', 'deleted')),
  -- The day the money went out, and the bill's own date when it has one (GSTR-2B matches on the bill's).
  expense_date     date NOT NULL,
  bill_date        date,
  vendor_name      text NOT NULL CHECK (char_length(vendor_name) BETWEEN 1 AND 120),
  vendor_gstin     text CHECK (vendor_gstin IS NULL OR vendor_gstin ~ '^[0-9]{2}[A-Z0-9]{13}$'),
  bill_number      text CHECK (bill_number IS NULL OR char_length(bill_number) BETWEEN 1 AND 40),
  category_id      uuid NOT NULL REFERENCES finance.expense_categories (id),
  description      text NOT NULL DEFAULT '' CHECK (char_length(description) <= 300),
  payment_mode     text NOT NULL CHECK (payment_mode IN ('upi', 'bank', 'card', 'cash', 'other')),
  paid_by          text NOT NULL CHECK (paid_by IN ('company', 'partner')),
  paid_by_partner  uuid REFERENCES finance.partners (id),
  taxable_paise    bigint NOT NULL DEFAULT 0 CHECK (taxable_paise >= 0),
  cgst_paise       bigint NOT NULL DEFAULT 0 CHECK (cgst_paise >= 0),
  sgst_paise       bigint NOT NULL DEFAULT 0 CHECK (sgst_paise >= 0),
  igst_paise       bigint NOT NULL DEFAULT 0 CHECK (igst_paise >= 0),
  cess_paise       bigint NOT NULL DEFAULT 0 CHECK (cess_paise >= 0),
  total_paise      bigint NOT NULL CHECK (total_paise > 0),
  place_of_supply  text CHECK (place_of_supply IS NULL OR place_of_supply ~ '^[0-9]{2}$'),
  reverse_charge   boolean NOT NULL DEFAULT false,
  input_credit     text NOT NULL CHECK (input_credit IN ('eligible', 'blocked')),
  -- How it was split: by the partners' shares when saved, by typed percents, or by typed amounts.
  split_mode       text NOT NULL CHECK (split_mode IN ('shares', 'percent', 'amount')),
  partner_revision integer NOT NULL,
  notes            text NOT NULL DEFAULT '' CHECK (char_length(notes) <= 500),
  version          integer NOT NULL DEFAULT 1,
  created_by       uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  created_by_name  text NOT NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_by_name  text NOT NULL,
  updated_at       timestamptz NOT NULL DEFAULT now(),
  deleted_by_name  text,
  deleted_at       timestamptz,
  delete_reason    text CHECK (delete_reason IS NULL OR char_length(delete_reason) BETWEEN 1 AND 300),
  CONSTRAINT expenses_paid_by_partner CHECK ((paid_by = 'partner') = (paid_by_partner IS NOT NULL)),
  CONSTRAINT expenses_deleted CHECK ((status = 'deleted') = (deleted_at IS NOT NULL AND delete_reason IS NOT NULL))
);
CREATE INDEX expenses_date_idx ON finance.expenses (expense_date DESC, created_at DESC) WHERE status = 'recorded';
CREATE INDEX expenses_category_idx ON finance.expenses (category_id);
CREATE INDEX expenses_vendor_trgm_idx ON finance.expenses USING gin (vendor_name gin_trgm_ops);
CREATE INDEX expenses_bill_idx ON finance.expenses (vendor_gstin, bill_number) WHERE status = 'recorded' AND vendor_gstin IS NOT NULL;

CREATE TABLE finance.expense_shares (
  expense_id   uuid NOT NULL REFERENCES finance.expenses (id),
  partner_id   uuid NOT NULL REFERENCES finance.partners (id),
  -- The partner's place, the weight their part was worked out with (basis points, 1 for by head, or the amount typed).
  position     integer NOT NULL,
  weight       bigint NOT NULL CHECK (weight >= 0),
  amount_paise bigint NOT NULL CHECK (amount_paise >= 0),
  PRIMARY KEY (expense_id, partner_id)
);
CREATE INDEX expense_shares_partner_idx ON finance.expense_shares (partner_id);

-- +goose StatementBegin
CREATE FUNCTION finance.check_expense_shares() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
  v_id uuid := COALESCE(NEW.expense_id, OLD.expense_id);
BEGIN
  IF EXISTS (SELECT 1 FROM finance.expenses e WHERE e.id = v_id AND e.status = 'recorded'
             AND e.total_paise <> COALESCE((SELECT sum(s.amount_paise) FROM finance.expense_shares s WHERE s.expense_id = v_id), 0)) THEN
    RAISE EXCEPTION 'an expense''s shares must add to its total' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER expense_shares_add_up
  AFTER INSERT OR UPDATE OR DELETE ON finance.expense_shares
  DEFERRABLE INITIALLY DEFERRED
  FOR EACH ROW EXECUTE FUNCTION finance.check_expense_shares();

-- +goose StatementBegin
CREATE FUNCTION finance.check_expense_total() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
BEGIN
  IF NEW.status = 'recorded' AND NEW.total_paise <> COALESCE((SELECT sum(s.amount_paise) FROM finance.expense_shares s WHERE s.expense_id = NEW.id), 0) THEN
    RAISE EXCEPTION 'an expense''s shares must add to its total' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER expenses_total_split
  AFTER INSERT OR UPDATE ON finance.expenses
  DEFERRABLE INITIALLY DEFERRED
  FOR EACH ROW EXECUTE FUNCTION finance.check_expense_total();

-- Nothing is deleted; shares are replaced only while saving an expense (the service deletes and writes them again).
REVOKE DELETE ON finance.expense_categories, finance.expenses FROM mc_api;

-- +goose Down
DROP TABLE finance.expense_shares;
DROP TABLE finance.expenses;
DROP TABLE finance.expense_categories;
DROP FUNCTION finance.check_expense_total();
DROP FUNCTION finance.check_expense_shares();
