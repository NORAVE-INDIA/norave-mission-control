-- Saving the partner list sets active = true on every kept partner, and a trigger on UPDATE OF a column fires even
-- when the value stays the same. So one save ended every partner's connected apps (Claude Code, Claude, ChatGPT).
-- The update now ends a member's apps only when they really become or stop being a partner, or the row moves to
-- another person. A new or removed partner row still ends them as before.

-- +goose Up
DROP TRIGGER partners_end_mcp ON finance.partners;
CREATE TRIGGER partners_end_mcp AFTER INSERT OR DELETE ON finance.partners
  FOR EACH ROW EXECUTE FUNCTION admin.end_mcp_connections();
CREATE TRIGGER partners_end_mcp_on_change AFTER UPDATE OF staff_user_id, active ON finance.partners
  FOR EACH ROW WHEN (OLD.active IS DISTINCT FROM NEW.active OR OLD.staff_user_id IS DISTINCT FROM NEW.staff_user_id)
  EXECUTE FUNCTION admin.end_mcp_connections();

-- +goose Down
DROP TRIGGER partners_end_mcp_on_change ON finance.partners;
DROP TRIGGER partners_end_mcp ON finance.partners;
CREATE TRIGGER partners_end_mcp AFTER INSERT OR UPDATE OF staff_user_id, active OR DELETE ON finance.partners
  FOR EACH ROW EXECUTE FUNCTION admin.end_mcp_connections();
