-- +goose Up
-- Hold and team notes (S10a1-2, step 13b-2a). Both are Mission Control's own: the store never shows them, so they live
-- here, not in the store's commerce schema. A held order cannot be packed or dispatched; releasing a hold removes its
-- row, and the audit log keeps who held and released it. Notes are never changed or deleted.
CREATE TABLE ops.order_holds (
  order_id        uuid PRIMARY KEY,
  reason          text NOT NULL CHECK (length(reason) BETWEEN 3 AND 300),
  created_by      uuid,
  created_by_name text NOT NULL CHECK (length(created_by_name) BETWEEN 1 AND 120),
  created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ops.order_notes (
  id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  order_id        uuid NOT NULL,
  body            text NOT NULL CHECK (length(body) BETWEEN 1 AND 1000),
  created_by      uuid,
  created_by_name text NOT NULL CHECK (length(created_by_name) BETWEEN 1 AND 120),
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX order_notes_order_idx ON ops.order_notes (order_id, created_at);
REVOKE UPDATE, DELETE ON ops.order_notes FROM mc_api;
REVOKE UPDATE ON ops.order_holds FROM mc_api;

-- +goose Down
DROP TABLE ops.order_notes;
DROP TABLE ops.order_holds;
