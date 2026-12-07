-- Mission Control by MCP (Phase 18, 8 Dec 2026): a refresh sent again within seconds, after an answer lost on the way,
-- withdraws the pair that answer carried. The pair is now kept and marked withdrawn instead of deleted: it never works,
-- and if it ever comes back the refresh was copied and replayed by someone else, so the app is ended.

-- +goose Up
ALTER TABLE admin.mcp_tokens ADD COLUMN withdrawn_at timestamptz;

-- +goose Down
ALTER TABLE admin.mcp_tokens DROP COLUMN withdrawn_at;
