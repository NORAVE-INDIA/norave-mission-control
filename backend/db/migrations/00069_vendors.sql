-- Vendors (Phase 11, step 11a, 5 Dec 2026): the people and companies NORAVÉ buys from or pays, added by hand or made
-- from a lead. An expense may name its vendor and keeps the name it was saved with. Never removed: switched off instead.
-- Plan: norave-workspace/08-strategy/tech/PHASE-11-COSTS-PLAN.md.

-- +goose Up
CREATE TABLE finance.vendors (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name            text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  gstin           text CHECK (gstin IS NULL OR gstin ~ '^[0-9]{2}[A-Z0-9]{13}$'),
  -- What they make or do, in a few words.
  makes           text NOT NULL DEFAULT '' CHECK (char_length(makes) <= 200),
  phone           text NOT NULL DEFAULT '' CHECK (char_length(phone) <= 40),
  email           text NOT NULL DEFAULT '' CHECK (char_length(email) <= 200),
  notes           text NOT NULL DEFAULT '' CHECK (char_length(notes) <= 500),
  active          boolean NOT NULL DEFAULT true,
  lead_id         uuid REFERENCES ops.leads (id) ON DELETE SET NULL,
  version         integer NOT NULL DEFAULT 1,
  created_by      uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  created_by_name text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_by_name text NOT NULL,
  updated_at      timestamptz NOT NULL DEFAULT now()
);
-- One vendor per name, per GSTIN and per lead, so the same seller is never added twice.
CREATE UNIQUE INDEX vendors_name_key ON finance.vendors (lower(name));
CREATE UNIQUE INDEX vendors_gstin_key ON finance.vendors (gstin) WHERE gstin IS NOT NULL;
CREATE UNIQUE INDEX vendors_lead_key ON finance.vendors (lead_id) WHERE lead_id IS NOT NULL;
CREATE INDEX vendors_search_trgm_idx ON finance.vendors
  USING gin ((name || ' ' || COALESCE(gstin, '') || ' ' || makes) public.gin_trgm_ops);
CREATE TRIGGER vendors_touch_updated_at BEFORE UPDATE ON finance.vendors
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

ALTER TABLE finance.expenses ADD COLUMN vendor_id uuid REFERENCES finance.vendors (id);
CREATE INDEX expenses_vendor_id_idx ON finance.expenses (vendor_id, expense_date DESC) WHERE vendor_id IS NOT NULL AND status = 'recorded';

-- Nothing is deleted: a vendor is switched off.
REVOKE DELETE ON finance.vendors FROM mc_api;

-- +goose Down
ALTER TABLE finance.expenses DROP COLUMN vendor_id;
DROP TABLE finance.vendors;
