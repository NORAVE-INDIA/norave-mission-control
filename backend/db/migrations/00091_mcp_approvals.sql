-- Mission Control by MCP (Phase 18, part F3a, 7 Dec 2026): a step that needs the person's fresh code (an Approval
-- tool, for example changing a barcode once set) is a confirm whose yes comes from the NORAVÉ Approve page instead of
-- the chat. It keeps the confirm's rules (one time key, 10 minutes, the same connection, tool and inputs) and adds
-- when the person approved it there with their code; the change then runs with that moment as its fresh code.

-- +goose Up
ALTER TABLE admin.mcp_confirms
  ADD COLUMN approval    boolean NOT NULL DEFAULT false,
  ADD COLUMN approved_at timestamptz,
  ADD CONSTRAINT mcp_confirms_approved_only_approvals CHECK (approved_at IS NULL OR approval);

-- +goose Down
ALTER TABLE admin.mcp_confirms
  DROP CONSTRAINT mcp_confirms_approved_only_approvals,
  DROP COLUMN approved_at,
  DROP COLUMN approval;
