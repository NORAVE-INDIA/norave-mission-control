-- Razorpay payouts (Phase 10, step 10a, 5 Dec 2026). Razorpay's own record of the money it paid into the bank
-- (payouts, called settlements by Razorpay) and of each payment, refund and adjustment in them, read from its API by
-- the razorpay_settlements job and "Check now". Kept by (mode, type, entity id), upserted on every read so a late row
-- or a status change lands. Only ids, amounts, method and times: no notes, descriptions or card details. Matching to
-- the store's payments and refunds is worked out on read (10b). Plan: norave-workspace/08-strategy/tech/PHASE-10-SETTLEMENTS-PLAN.md.

-- +goose Up
CREATE TABLE finance.razorpay_payouts (
  id            text NOT NULL CHECK (id ~ '^setl_[A-Za-z0-9]{1,40}$'),
  mode          text NOT NULL CHECK (mode IN ('test', 'live')),
  amount_paise  bigint NOT NULL,
  status        text NOT NULL CHECK (char_length(status) BETWEEN 1 AND 20),
  utr           text NOT NULL DEFAULT '' CHECK (char_length(utr) <= 64),
  created_at    timestamptz NOT NULL,
  fetched_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (mode, id)
);
CREATE INDEX razorpay_payouts_recent_idx ON finance.razorpay_payouts (mode, created_at DESC);

CREATE TABLE finance.razorpay_rows (
  mode             text NOT NULL CHECK (mode IN ('test', 'live')),
  type             text NOT NULL CHECK (char_length(type) BETWEEN 1 AND 20),
  entity_id        text NOT NULL CHECK (char_length(entity_id) BETWEEN 1 AND 64),
  debit_paise      bigint NOT NULL DEFAULT 0,
  credit_paise     bigint NOT NULL DEFAULT 0,
  amount_paise     bigint NOT NULL DEFAULT 0,
  fee_paise        bigint NOT NULL DEFAULT 0,
  tax_paise        bigint NOT NULL DEFAULT 0,
  settled          boolean NOT NULL DEFAULT false,
  settlement_id    text CHECK (settlement_id IS NULL OR char_length(settlement_id) <= 64),
  settlement_utr   text NOT NULL DEFAULT '' CHECK (char_length(settlement_utr) <= 64),
  -- Razorpay's order id, and for a refund the Razorpay payment it refunds.
  order_id         text NOT NULL DEFAULT '' CHECK (char_length(order_id) <= 64),
  payment_id       text NOT NULL DEFAULT '' CHECK (char_length(payment_id) <= 64),
  method           text NOT NULL DEFAULT '' CHECK (char_length(method) <= 32),
  created_at       timestamptz NOT NULL,
  settled_at       timestamptz,
  -- Someone with money.view looked at an adjustment and marked it reviewed (shared, audited).
  reviewed_by_name text,
  reviewed_at      timestamptz,
  fetched_at       timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (mode, type, entity_id)
);
CREATE INDEX razorpay_rows_settlement_idx ON finance.razorpay_rows (mode, settlement_id) WHERE settlement_id IS NOT NULL;
CREATE INDEX razorpay_rows_settled_idx ON finance.razorpay_rows (mode, settled_at DESC);
CREATE INDEX razorpay_rows_payment_idx ON finance.razorpay_rows (mode, payment_id) WHERE payment_id <> '';

-- One row: when syncing first worked with live keys (where "not paid out yet" starts), when it last worked, and the
-- last problem, shown on the screen.
CREATE TABLE finance.razorpay_sync (
  id                 integer PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  first_live_ok_at   timestamptz,
  last_ok_at         timestamptz,
  last_try_at        timestamptz,
  last_problem       text NOT NULL DEFAULT '' CHECK (char_length(last_problem) <= 300),
  updated_at         timestamptz NOT NULL DEFAULT now()
);
INSERT INTO finance.razorpay_sync (id) VALUES (1);

-- Razorpay's record is never removed here: rows and payouts are only upserted.
REVOKE DELETE ON finance.razorpay_payouts, finance.razorpay_rows, finance.razorpay_sync FROM mc_api;

-- +goose Down
DROP TABLE finance.razorpay_sync;
DROP TABLE finance.razorpay_rows;
DROP TABLE finance.razorpay_payouts;
