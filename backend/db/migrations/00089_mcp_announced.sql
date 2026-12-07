-- Mission Control by MCP (Phase 18, F1b): the tool list Mission Control last told connected apps about. On its first
-- start after a release whose tools changed, the API sends one "tools" note to the live room the apps' update
-- streams listen on, so Claude Code refreshes its list by itself (plan section 4, layer 2).

-- +goose Up
CREATE TABLE admin.mcp_announced (
  one         boolean PRIMARY KEY DEFAULT true CHECK (one),
  fingerprint text NOT NULL,
  at          timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE admin.mcp_announced;
