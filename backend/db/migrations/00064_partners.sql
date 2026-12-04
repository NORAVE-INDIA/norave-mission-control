-- Partners (Phase 9, step 9a, 5 Dec 2026). The people in Mission Control who own the company and share its costs. A
-- partner row keeps its own id and the person's name, so removing someone from the team never touches the money
-- history (the link to the team member is set to null); disabling a person ends their sign in, not their partnership.
-- Only the owner chooses partners and their shares, replacing all of them at once; active shares always add to 10,000
-- (checked when the transaction ends). partner_set.revision moves on every change, so an expense saved against an
-- older split is refused. Nothing is deleted. Plan: norave-workspace/08-strategy/tech/PHASE-9-EXPENSES-PLAN.md.

-- +goose Up
CREATE TABLE finance.partners (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  staff_user_id   uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  name            text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  share_bp        integer NOT NULL CHECK (share_bp BETWEEN 0 AND 10000),
  active          boolean NOT NULL DEFAULT true,
  -- The fixed order odd paise go in when a total is split.
  position        integer NOT NULL,
  joined_at       timestamptz NOT NULL DEFAULT now(),
  left_at         timestamptz,
  updated_by_name text NOT NULL,
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT partners_share_when_active CHECK ((active AND share_bp >= 1 AND left_at IS NULL) OR (NOT active AND share_bp = 0))
);
-- One partner row per person: a partner who comes back takes up their row again.
CREATE UNIQUE INDEX partners_staff_key ON finance.partners (staff_user_id) WHERE staff_user_id IS NOT NULL;

CREATE TABLE finance.partner_set (
  id         smallint PRIMARY KEY CHECK (id = 1),
  revision   integer NOT NULL DEFAULT 0,
  -- Equal shares split a total by head (three partners: ₹983.34, ₹983.33, ₹983.33 of ₹2,950), never by the rounded
  -- percentages; off, the shares the owner set are used.
  equal      boolean NOT NULL DEFAULT true,
  updated_at timestamptz
);
INSERT INTO finance.partner_set (id) VALUES (1);

-- +goose StatementBegin
CREATE FUNCTION finance.check_partner_shares() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM finance.partners WHERE active)
     AND (SELECT sum(share_bp) FROM finance.partners WHERE active) <> 10000 THEN
    RAISE EXCEPTION 'active partner shares must add to 10000' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER partners_shares_add_up
  AFTER INSERT OR UPDATE ON finance.partners
  DEFERRABLE INITIALLY DEFERRED
  FOR EACH ROW EXECUTE FUNCTION finance.check_partner_shares();

-- Nothing is deleted.
REVOKE DELETE ON finance.partners, finance.partner_set FROM mc_api;

-- +goose Down
DROP TABLE finance.partner_set;
DROP TABLE finance.partners;
DROP FUNCTION finance.check_partner_shares();
