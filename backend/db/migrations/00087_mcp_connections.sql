-- Mission Control by MCP (Phase 18, part F1a, 7 Dec 2026): apps such as Claude Code, Claude and ChatGPT connect to a
-- team member's account through OAuth and then act with exactly that member's role. Every code and token is random and
-- kept only as its SHA-256, like sessions. A connection ends (never deleted while it matters) when the member
-- disconnects it, changes their password, turns 2FA off, changes role or partner, or leaves; its tokens stop at once.
-- Plan: norave-workspace/08-strategy/tech/S12F-MCP-PLAN.md.

-- +goose Up
-- An app as Mission Control knows it: from the app's published client file (Claude, ChatGPT) or, only for an app on
-- the member's own computer, registered by the app itself. Kept a day, then fetched again.
CREATE TABLE admin.mcp_clients (
  client_id     text PRIMARY KEY CHECK (char_length(client_id) BETWEEN 1 AND 512),
  name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
  redirect_uris text[] NOT NULL CHECK (cardinality(redirect_uris) BETWEEN 1 AND 10),
  kind          text NOT NULL CHECK (kind IN ('document', 'registered')),
  fetched_at    timestamptz NOT NULL DEFAULT now()
);

-- One app connected to one member's account. can_change is "Look and change"; false is "Look only".
CREATE TABLE admin.mcp_connections (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  staff_id          uuid NOT NULL REFERENCES admin.staff_users (id) ON DELETE CASCADE,
  client_id         text NOT NULL,
  app_name          text NOT NULL CHECK (char_length(app_name) BETWEEN 1 AND 80),
  can_change        boolean NOT NULL,
  created_at        timestamptz NOT NULL DEFAULT now(),
  last_used_at      timestamptz,
  ended_at          timestamptz,
  end_reason        text CHECK (end_reason IN ('disconnected', 'signed_out', 'role_changed', 'refresh_reused', 'expired')),
  -- The tool list this app last loaded, so an app on an older list is told how to refresh (plan section 4).
  tools_fingerprint text NOT NULL DEFAULT ''
);
CREATE INDEX mcp_connections_staff_idx ON admin.mcp_connections (staff_id, created_at DESC);

-- A sign in code: lives 60 seconds, works once, bound to its app, redirect, PKCE challenge and resource.
CREATE TABLE admin.mcp_codes (
  code_hash      bytea PRIMARY KEY CHECK (octet_length(code_hash) = 32),
  staff_id       uuid NOT NULL REFERENCES admin.staff_users (id) ON DELETE CASCADE,
  client_id      text NOT NULL,
  app_name       text NOT NULL,
  redirect_uri   text NOT NULL,
  code_challenge text NOT NULL CHECK (code_challenge ~ '^[A-Za-z0-9_-]{43}$'),
  resource       text NOT NULL,
  can_change     boolean NOT NULL,
  expires_at     timestamptz NOT NULL,
  used_at        timestamptz
);

-- Access tokens (one hour) and refresh tokens (30 days, rotated on every use; a used one coming back ends the app).
CREATE TABLE admin.mcp_tokens (
  token_hash    bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
  connection_id uuid NOT NULL REFERENCES admin.mcp_connections (id) ON DELETE CASCADE,
  kind          text NOT NULL CHECK (kind IN ('access', 'refresh')),
  expires_at    timestamptz NOT NULL,
  used_at       timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX mcp_tokens_connection_idx ON admin.mcp_tokens (connection_id);

-- The audit log names the app a change came through ("through Claude Code"); empty for the screens.
ALTER TABLE admin.audit_log ADD COLUMN via text CHECK (via IS NULL OR char_length(via) <= 80);

-- A member's apps end the moment their sign in or rights change: a new password, the login code switched or reset,
-- the account disabled, a new role, or becoming or no longer being a partner. In the database, so no code path that
-- changes these can forget it.
-- +goose StatementBegin
CREATE FUNCTION admin.end_mcp_connections() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_TABLE_NAME = 'staff_users' THEN
    UPDATE admin.mcp_connections
       SET ended_at = now(),
           end_reason = CASE WHEN OLD.role IS DISTINCT FROM NEW.role THEN 'role_changed' ELSE 'signed_out' END
     WHERE staff_id = NEW.id AND ended_at IS NULL;
  ELSE
    UPDATE admin.mcp_connections SET ended_at = now(), end_reason = 'role_changed'
     WHERE ended_at IS NULL
       AND staff_id IN (SELECT (CASE WHEN TG_OP = 'INSERT' THEN NULL ELSE OLD.staff_user_id END)
                        UNION SELECT (CASE WHEN TG_OP = 'DELETE' THEN NULL ELSE NEW.staff_user_id END));
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER staff_users_end_mcp AFTER UPDATE ON admin.staff_users FOR EACH ROW
  WHEN (OLD.role IS DISTINCT FROM NEW.role OR OLD.status IS DISTINCT FROM NEW.status
        OR OLD.password_changed_at IS DISTINCT FROM NEW.password_changed_at
        OR OLD.two_factor_on IS DISTINCT FROM NEW.two_factor_on OR OLD.totp_secret_enc IS DISTINCT FROM NEW.totp_secret_enc)
  EXECUTE FUNCTION admin.end_mcp_connections();
CREATE TRIGGER partners_end_mcp AFTER INSERT OR UPDATE OF staff_user_id, active OR DELETE ON finance.partners
  FOR EACH ROW EXECUTE FUNCTION admin.end_mcp_connections();

-- +goose Down
DROP TRIGGER partners_end_mcp ON finance.partners;
DROP TRIGGER staff_users_end_mcp ON admin.staff_users;
DROP FUNCTION admin.end_mcp_connections();
ALTER TABLE admin.audit_log DROP COLUMN via;
DROP TABLE admin.mcp_tokens;
DROP TABLE admin.mcp_codes;
DROP TABLE admin.mcp_connections;
DROP TABLE admin.mcp_clients;
