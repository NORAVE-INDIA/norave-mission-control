-- Mission Control by MCP (Phase 18, part F1b, 7 Dec 2026): a change shoppers or the team would feel asks the person
-- first. The first call stores a preview under a random one time key (only its hash kept), bound to the connection,
-- the tool and a digest of its exact inputs; the change runs only when that key comes back within 10 minutes, once,
-- with the same inputs. A repeat of a confirmed key answers the first result instead of acting twice.

-- +goose Up
CREATE TABLE admin.mcp_confirms (
  key_hash      bytea PRIMARY KEY CHECK (octet_length(key_hash) = 32),
  connection_id uuid NOT NULL REFERENCES admin.mcp_connections (id) ON DELETE CASCADE,
  tool          text NOT NULL,
  args_digest   bytea NOT NULL CHECK (octet_length(args_digest) = 32),
  preview       text NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  expires_at    timestamptz NOT NULL,
  used_at       timestamptz,
  result        jsonb
);
CREATE INDEX mcp_confirms_expires_idx ON admin.mcp_confirms (expires_at);

-- +goose Down
DROP TABLE admin.mcp_confirms;
