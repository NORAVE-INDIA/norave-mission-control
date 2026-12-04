-- Settling up between partners (Phase 9, step 9d, 5 Dec 2026). A payment from one partner to another, recorded so
-- the balances (summed from expenses and payments on every read, never stored) show it. Deleted with a reason, never
-- removed. Plan: norave-workspace/08-strategy/tech/PHASE-9-EXPENSES-PLAN.md.

-- +goose Up
CREATE TABLE finance.settlements (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  status          text NOT NULL DEFAULT 'recorded' CHECK (status IN ('recorded', 'deleted')),
  from_partner    uuid NOT NULL REFERENCES finance.partners (id),
  to_partner      uuid NOT NULL REFERENCES finance.partners (id),
  amount_paise    bigint NOT NULL CHECK (amount_paise > 0 AND amount_paise <= 10000000000),
  paid_on         date NOT NULL,
  payment_mode    text NOT NULL CHECK (payment_mode IN ('upi', 'bank', 'card', 'cash', 'other')),
  note            text NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
  created_by      uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  created_by_name text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  deleted_by_name text,
  deleted_at      timestamptz,
  delete_reason   text CHECK (delete_reason IS NULL OR char_length(delete_reason) BETWEEN 1 AND 300),
  CONSTRAINT settlements_two_people CHECK (from_partner <> to_partner),
  CONSTRAINT settlements_deleted CHECK ((status = 'deleted') = (deleted_at IS NOT NULL))
);
CREATE INDEX settlements_from_idx ON finance.settlements (from_partner) WHERE status = 'recorded';
CREATE INDEX settlements_to_idx ON finance.settlements (to_partner) WHERE status = 'recorded';
CREATE INDEX settlements_recent_idx ON finance.settlements (paid_on DESC, created_at DESC);

-- Nothing is deleted: a payment is marked deleted with a reason.
REVOKE DELETE ON finance.settlements FROM mc_api;

-- +goose Down
DROP TABLE finance.settlements;
