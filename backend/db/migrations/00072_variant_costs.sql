-- Purchase cost per size (Phase 11, step 11b, 6 Dec 2026): what one piece of a size costs to buy, before freight and
-- packing (Phase 12 adds those as landed cost), who it is bought from and from which day (IST). Kept like price history:
-- a new cost ends the one before on its first day, nothing is overwritten, and an archived size keeps its rows. A second
-- cost on the same first day replaces the first (a typo fixed) and the replaced row stays, marked.
-- Only money roles read it (costs.view). It is never joined into catalog reads, the product snapshot or MCP catalog
-- tools, and the store has no rights on the finance schema. Plan: norave-workspace/08-strategy/tech/PHASE-11-COSTS-PLAN.md.

-- +goose Up
CREATE TABLE finance.variant_costs (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  variant_id      uuid NOT NULL REFERENCES catalog.variants (id) ON DELETE RESTRICT,
  cost_paise      bigint NOT NULL CHECK (cost_paise BETWEEN 1 AND 100000000),
  vendor_id       uuid REFERENCES finance.vendors (id),
  starts_on       date NOT NULL,
  -- The first day it no longer applies (the next cost's first day); empty while it is the cost now.
  ends_on         date,
  note            text NOT NULL DEFAULT '' CHECK (char_length(note) <= 200),
  created_by      uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  created_by_name text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  -- Set when another cost with the same first day took its place.
  replaced_at     timestamptz,
  CONSTRAINT variant_costs_window CHECK (ends_on IS NULL OR ends_on > starts_on)
);
-- One cost in force per size: a save made at the same moment as another is refused here.
CREATE UNIQUE INDEX variant_costs_current_key ON finance.variant_costs (variant_id) WHERE ends_on IS NULL AND replaced_at IS NULL;
CREATE INDEX variant_costs_variant_idx ON finance.variant_costs (variant_id, starts_on DESC);
CREATE INDEX variant_costs_vendor_idx ON finance.variant_costs (vendor_id) WHERE vendor_id IS NOT NULL;
REVOKE DELETE, TRUNCATE ON finance.variant_costs FROM mc_api;

-- +goose StatementBegin
CREATE FUNCTION finance.variant_costs_guard() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
  -- Only an end day or a replaced time can be added, once: a row is never reopened or rewritten.
  IF (NEW.id, NEW.variant_id, NEW.cost_paise, NEW.vendor_id, NEW.starts_on, NEW.note, NEW.created_by, NEW.created_by_name, NEW.created_at)
     IS DISTINCT FROM
     (OLD.id, OLD.variant_id, OLD.cost_paise, OLD.vendor_id, OLD.starts_on, OLD.note, OLD.created_by, OLD.created_by_name, OLD.created_at)
     OR (OLD.ends_on IS NOT NULL AND NEW.ends_on IS DISTINCT FROM OLD.ends_on)
     OR (OLD.replaced_at IS NOT NULL AND NEW.replaced_at IS DISTINCT FROM OLD.replaced_at) THEN
    RAISE EXCEPTION USING ERRCODE = 'NR023', MESSAGE = 'COST_ROW_LOCKED',
      DETAIL = 'Only ends_on and replaced_at of a purchase cost row can be set, once.';
  END IF;
  RETURN NEW;
END
$fn$;
-- +goose StatementEnd
CREATE TRIGGER variant_costs_guard BEFORE UPDATE ON finance.variant_costs
  FOR EACH ROW EXECUTE FUNCTION finance.variant_costs_guard();

-- +goose Down
DROP TABLE finance.variant_costs;
DROP FUNCTION finance.variant_costs_guard();
