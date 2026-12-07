-- Mission Control by MCP (Phase 18, 7 Dec 2026): the tool list last announced is kept per environment. Local runs
-- and staging share the development database, so one shared row let a local reload "announce" new tools before
-- staging deployed them, and staging then told no connected app.

-- +goose Up
DROP TABLE admin.mcp_announced;
CREATE TABLE admin.mcp_announced (
  env         text PRIMARY KEY,
  fingerprint text NOT NULL,
  at          timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE admin.mcp_announced;
CREATE TABLE admin.mcp_announced (
  one         boolean PRIMARY KEY DEFAULT true CHECK (one),
  fingerprint text NOT NULL,
  at          timestamptz NOT NULL DEFAULT now()
);
