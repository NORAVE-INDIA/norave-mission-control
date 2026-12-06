-- E-way bills (Phase 13, step 13e, 7 Dec 2026). The two limits (between states, and within the home state, which the
-- state notifies and the CA confirms) live in their own row, not in Seller details: every Seller details save makes a
-- new version that invoices copy. An order's e-way bill number is kept beside it here (this repo never writes the
-- store's tables). Plan: norave-workspace/08-strategy/tech/PHASE-13-MONEY-PLAN.md, 13e.

-- +goose Up
CREATE TABLE finance.eway_settings (
  id              integer PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  between_paise   bigint NOT NULL DEFAULT 5000000 CHECK (between_paise BETWEEN 100 AND 100000000000),
  within_paise    bigint NOT NULL DEFAULT 5000000 CHECK (within_paise BETWEEN 100 AND 100000000000),
  version         integer NOT NULL DEFAULT 1,
  updated_by_name text NOT NULL DEFAULT '',
  updated_at      timestamptz NOT NULL DEFAULT now()
);
INSERT INTO finance.eway_settings (id) VALUES (1);
REVOKE DELETE, TRUNCATE ON finance.eway_settings FROM mc_api;

CREATE TABLE ops.order_eway (
  order_id        uuid PRIMARY KEY,
  number          text NOT NULL CHECK (number ~ '^[0-9]{12}$'),
  entered_by_name text NOT NULL CHECK (char_length(entered_by_name) BETWEEN 1 AND 120),
  entered_at      timestamptz NOT NULL DEFAULT now()
);
REVOKE TRUNCATE ON ops.order_eway FROM mc_api;

-- +goose Down
DROP TABLE ops.order_eway;
DROP TABLE finance.eway_settings;
