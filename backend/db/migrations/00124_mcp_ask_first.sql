-- An owner may let their own app make everyday changes (photos, words, prices, stock, publishing) without asking each
-- time (owner, 1 Jan 2027). Every connection starts asking; only the person turns it off, with a fresh code.

-- +goose Up
ALTER TABLE admin.mcp_connections ADD COLUMN ask_first boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE admin.mcp_connections DROP COLUMN ask_first;
