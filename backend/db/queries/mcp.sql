-- Mission Control by MCP (Phase 18): apps, sign in codes, connections and tokens. Codes and tokens only as hashes.

-- name: UpsertMCPClient :exec
INSERT INTO admin.mcp_clients (client_id, name, redirect_uris, kind, fetched_at)
VALUES (sqlc.arg(client_id), sqlc.arg(name), sqlc.arg(redirect_uris)::text[], sqlc.arg(kind), sqlc.arg(now)::timestamptz)
ON CONFLICT (client_id) DO UPDATE
  SET name = EXCLUDED.name, redirect_uris = EXCLUDED.redirect_uris, kind = EXCLUDED.kind, fetched_at = EXCLUDED.fetched_at;

-- name: GetMCPClient :one
SELECT client_id, name, redirect_uris, kind, fetched_at FROM admin.mcp_clients WHERE client_id = $1;

-- name: CountMCPClientsRegisteredSince :one
SELECT count(*) FROM admin.mcp_clients WHERE kind = 'registered' AND fetched_at > sqlc.arg(since)::timestamptz;

-- name: CreateMCPCode :exec
INSERT INTO admin.mcp_codes (code_hash, staff_id, client_id, app_name, redirect_uri, code_challenge, resource, can_change, expires_at)
VALUES (sqlc.arg(code_hash), sqlc.arg(staff_id), sqlc.arg(client_id), sqlc.arg(app_name), sqlc.arg(redirect_uri),
        sqlc.arg(code_challenge), sqlc.arg(resource), sqlc.arg(can_change), sqlc.arg(expires_at));

-- name: UseMCPCode :one
-- A code works once and only within its 60 seconds.
UPDATE admin.mcp_codes SET used_at = sqlc.arg(now)::timestamptz
WHERE code_hash = sqlc.arg(code_hash) AND used_at IS NULL AND expires_at > sqlc.arg(now)::timestamptz
RETURNING staff_id, client_id, app_name, redirect_uri, code_challenge, resource, can_change;

-- name: CreateMCPConnection :one
INSERT INTO admin.mcp_connections (staff_id, client_id, app_name, can_change, created_at, last_used_at)
VALUES (sqlc.arg(staff_id), sqlc.arg(client_id), sqlc.arg(app_name), sqlc.arg(can_change), sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz)
RETURNING id;

-- name: CreateMCPToken :exec
INSERT INTO admin.mcp_tokens (token_hash, connection_id, kind, expires_at, created_at)
VALUES (sqlc.arg(token_hash), sqlc.arg(connection_id), sqlc.arg(kind), sqlc.arg(expires_at), sqlc.arg(now)::timestamptz);

-- name: GetMCPAccess :one
-- The person and connection behind a live access token, read fresh on every call: role and partner never stale.
SELECT c.id AS connection_id, c.client_id, c.app_name, c.can_change, c.ask_first, c.tools_fingerprint, c.last_used_at, t.expires_at, t.used_at AS token_used_at,
       u.id AS staff_id, u.full_name, u.email, u.role, u.status, u.two_factor_on,
       EXISTS (SELECT 1 FROM finance.partners p WHERE p.staff_user_id = u.id AND p.active)::bool AS partner
FROM admin.mcp_tokens t
JOIN admin.mcp_connections c ON c.id = t.connection_id
JOIN admin.staff_users u ON u.id = c.staff_id
WHERE t.token_hash = sqlc.arg(token_hash) AND t.kind = 'access' AND t.expires_at > sqlc.arg(now)::timestamptz
  AND t.withdrawn_at IS NULL AND c.ended_at IS NULL;

-- name: MarkMCPAccessUsed :exec
-- An access token's first use, once: a refresh sent again after it is a copy, never a lost answer (ReplayMCPRefresh).
UPDATE admin.mcp_tokens SET used_at = sqlc.arg(now)::timestamptz WHERE token_hash = sqlc.arg(token_hash) AND used_at IS NULL;

-- name: UseMCPRefresh :one
-- A refresh token works once; the caller gives the app a new pair.
UPDATE admin.mcp_tokens t SET used_at = sqlc.arg(now)::timestamptz
FROM admin.mcp_connections c
WHERE t.token_hash = sqlc.arg(token_hash) AND t.kind = 'refresh' AND t.used_at IS NULL AND t.withdrawn_at IS NULL
  AND t.expires_at > sqlc.arg(now)::timestamptz AND c.id = t.connection_id AND c.ended_at IS NULL
RETURNING c.id AS connection_id, c.client_id, c.staff_id;

-- name: ReplayMCPRefresh :one
-- A refresh token sent again within seconds of its first use by the same app, when that answer was lost on the way:
-- the pair it gave, never used, is withdrawn and the caller gives a new one. Later, or once that pair was used, it
-- counts as copied. The withdrawn pair is kept: if it comes back, the refresh was replayed by a copy (GetMCPUsedRefresh).
WITH old AS (
  SELECT t.connection_id, t.used_at FROM admin.mcp_tokens t JOIN admin.mcp_connections c ON c.id = t.connection_id
  WHERE t.token_hash = sqlc.arg(token_hash) AND t.kind = 'refresh' AND t.used_at > sqlc.arg(since)::timestamptz
    AND c.ended_at IS NULL AND c.client_id = sqlc.arg(client_id)
    AND NOT EXISTS (SELECT 1 FROM admin.mcp_tokens n WHERE n.connection_id = t.connection_id AND n.created_at >= t.used_at AND n.used_at IS NOT NULL)
), gone AS (
  UPDATE admin.mcp_tokens n SET withdrawn_at = sqlc.arg(now)::timestamptz FROM old
  WHERE n.connection_id = old.connection_id AND n.created_at >= old.used_at AND n.used_at IS NULL AND n.withdrawn_at IS NULL
  RETURNING n.kind
)
SELECT old.connection_id FROM old WHERE (SELECT count(*) FROM gone WHERE kind = 'refresh') = 1;

-- name: GetMCPUsedRefresh :one
-- A refresh token that was already used or withdrawn: coming back means it was copied, so its app is ended.
SELECT connection_id FROM admin.mcp_tokens WHERE token_hash = $1 AND kind = 'refresh' AND (used_at IS NOT NULL OR withdrawn_at IS NOT NULL);

-- name: EndMCPConnection :execrows
UPDATE admin.mcp_connections SET ended_at = sqlc.arg(now)::timestamptz, end_reason = sqlc.arg(reason)::text
WHERE id = sqlc.arg(id) AND ended_at IS NULL;

-- name: TouchMCPConnection :exec
-- Writes at most once a minute per connection.
UPDATE admin.mcp_connections SET last_used_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id) AND (last_used_at IS NULL OR last_used_at < sqlc.arg(cutoff)::timestamptz);

-- name: SetMCPToolsFingerprint :exec
UPDATE admin.mcp_connections SET tools_fingerprint = sqlc.arg(fingerprint) WHERE id = sqlc.arg(id);

-- name: ListMCPConnections :many
-- Live connections: one member's, or everyone's when staff_id is null (owners).
SELECT c.id, c.app_name, c.can_change, c.ask_first, c.created_at, c.last_used_at, u.id AS staff_id, u.full_name
FROM admin.mcp_connections c
JOIN admin.staff_users u ON u.id = c.staff_id
WHERE c.ended_at IS NULL AND (sqlc.narg(staff_id)::uuid IS NULL OR c.staff_id = sqlc.narg(staff_id)::uuid)
ORDER BY c.created_at DESC
LIMIT 200;

-- name: SetMCPAskFirst :one
-- The member's own live app that may change things, and only an owner's; the role is checked here too, so a role
-- lowered meanwhile never leaves it off.
UPDATE admin.mcp_connections c SET ask_first = sqlc.arg(ask_first)
FROM admin.staff_users u
WHERE c.id = sqlc.arg(id) AND c.staff_id = sqlc.arg(staff_id) AND u.id = c.staff_id AND u.role = 'owner'
  AND c.can_change AND c.ended_at IS NULL
RETURNING c.app_name;

-- name: GetMCPConnection :one
SELECT id, staff_id, app_name, can_change, ended_at FROM admin.mcp_connections WHERE id = $1;

-- name: ExpireLapsedMCPConnections :execrows
-- The daily clean up: a connection whose last refresh token has run out is over, so Connected apps stops listing it.
UPDATE admin.mcp_connections c SET ended_at = sqlc.arg(now)::timestamptz, end_reason = 'expired'
WHERE c.ended_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM admin.mcp_tokens t WHERE t.connection_id = c.id AND t.expires_at > sqlc.arg(now)::timestamptz);

-- name: DeleteOldMCPCodesAndTokens :one
-- The daily clean up: codes and tokens a day past their end. Connections stay for the audit trail.
WITH codes AS (
  DELETE FROM admin.mcp_codes WHERE expires_at < sqlc.arg(before)::timestamptz RETURNING 1
), tokens AS (
  DELETE FROM admin.mcp_tokens WHERE expires_at < sqlc.arg(before)::timestamptz RETURNING 1
), confirms AS (
  DELETE FROM admin.mcp_confirms WHERE expires_at < sqlc.arg(before)::timestamptz RETURNING 1
)
SELECT ((SELECT count(*) FROM codes) + (SELECT count(*) FROM tokens) + (SELECT count(*) FROM confirms))::bigint AS removed;

-- name: CreateMCPConfirm :exec
INSERT INTO admin.mcp_confirms (key_hash, connection_id, tool, args_digest, preview, created_at, expires_at, approval)
VALUES (sqlc.arg(key_hash), sqlc.arg(connection_id), sqlc.arg(tool), sqlc.arg(args_digest), sqlc.arg(preview),
        sqlc.arg(now)::timestamptz, sqlc.arg(expires_at), sqlc.arg(approval));

-- name: UseMCPConfirm :execrows
-- The key works once, within its 10 minutes, for the same connection, tool and inputs. An approval's key never works
-- here: only UseMCPApproval, once the person approved it on the Approve page.
UPDATE admin.mcp_confirms SET used_at = sqlc.arg(now)::timestamptz
WHERE key_hash = sqlc.arg(key_hash) AND connection_id = sqlc.arg(connection_id) AND tool = sqlc.arg(tool)
  AND args_digest = sqlc.arg(args_digest) AND used_at IS NULL AND expires_at > sqlc.arg(now)::timestamptz AND NOT approval;

-- name: UseMCPApproval :one
-- An approved approval works once, within its 10 minutes, for the same connection, tool and inputs; it answers when
-- the person approved, the fresh code the change runs with.
UPDATE admin.mcp_confirms SET used_at = sqlc.arg(now)::timestamptz
WHERE key_hash = sqlc.arg(key_hash) AND connection_id = sqlc.arg(connection_id) AND tool = sqlc.arg(tool)
  AND args_digest = sqlc.arg(args_digest) AND used_at IS NULL AND expires_at > sqlc.arg(now)::timestamptz
  AND approval AND approved_at > sqlc.arg(fresh_since)::timestamptz
RETURNING approved_at::timestamptz;

-- name: MCPApprovalWaiting :one
-- Whether an approval for this very call is still waiting for the person (not approved, not used, not run out).
SELECT EXISTS (
  SELECT 1 FROM admin.mcp_confirms
  WHERE key_hash = sqlc.arg(key_hash) AND connection_id = sqlc.arg(connection_id) AND tool = sqlc.arg(tool)
    AND args_digest = sqlc.arg(args_digest) AND approval AND approved_at IS NULL AND used_at IS NULL
    AND expires_at > sqlc.arg(now)::timestamptz
)::boolean AS waiting;

-- name: GetMCPApproval :one
-- The Approve page: an approval of the signed in member's own live connection, with the app that asked.
SELECT c.preview, c.created_at, c.expires_at, c.approved_at, c.used_at, n.app_name
FROM admin.mcp_confirms c JOIN admin.mcp_connections n ON n.id = c.connection_id
WHERE c.key_hash = sqlc.arg(key_hash) AND c.approval AND n.staff_id = sqlc.arg(staff_id) AND n.ended_at IS NULL;

-- name: ApproveMCPApproval :execrows
-- The member approves with their fresh code: only their own, once, while it is waiting.
UPDATE admin.mcp_confirms c SET approved_at = sqlc.arg(now)::timestamptz
FROM admin.mcp_connections n
WHERE n.id = c.connection_id AND c.key_hash = sqlc.arg(key_hash) AND c.approval AND n.staff_id = sqlc.arg(staff_id)
  AND n.ended_at IS NULL AND c.approved_at IS NULL AND c.used_at IS NULL AND c.expires_at > sqlc.arg(now)::timestamptz;

-- name: CancelMCPApproval :execrows
-- The member says no on the Approve page: the approval stops working at once.
UPDATE admin.mcp_confirms c SET expires_at = sqlc.arg(now)::timestamptz
FROM admin.mcp_connections n
WHERE n.id = c.connection_id AND c.key_hash = sqlc.arg(key_hash) AND c.approval AND n.staff_id = sqlc.arg(staff_id)
  AND c.approved_at IS NULL AND c.used_at IS NULL AND c.expires_at > sqlc.arg(now)::timestamptz;

-- name: GetMCPConfirmResult :one
-- A key already used for this same call: its first result, so a retried confirm never acts twice.
SELECT result FROM admin.mcp_confirms
WHERE key_hash = sqlc.arg(key_hash) AND connection_id = sqlc.arg(connection_id) AND tool = sqlc.arg(tool)
  AND args_digest = sqlc.arg(args_digest) AND used_at IS NOT NULL AND result IS NOT NULL;

-- name: ClaimMCPChange :execrows
-- A change made without asking claims its own inputs for a short while; zero rows means the same call already ran. A
-- claim that ran out, or was given back after a refusal, can be taken again.
INSERT INTO admin.mcp_confirms (key_hash, connection_id, tool, args_digest, preview, created_at, expires_at, used_at)
VALUES (sqlc.arg(key_hash), sqlc.arg(connection_id), sqlc.arg(tool), sqlc.arg(args_digest), '',
        sqlc.arg(now)::timestamptz, sqlc.arg(expires_at), sqlc.arg(now)::timestamptz)
ON CONFLICT (key_hash) DO UPDATE SET created_at = EXCLUDED.created_at, expires_at = EXCLUDED.expires_at, used_at = EXCLUDED.used_at, result = NULL
WHERE admin.mcp_confirms.used_at IS NULL OR admin.mcp_confirms.expires_at <= EXCLUDED.created_at;

-- name: ReleaseMCPConfirm :exec
-- A confirmed change the route refused before anything changed gives its key back, so the same yes works once the
-- cause is fixed. A key whose change ran keeps its result and stays used.
UPDATE admin.mcp_confirms SET used_at = NULL WHERE key_hash = sqlc.arg(key_hash) AND result IS NULL;

-- name: SetMCPConfirmResult :exec
UPDATE admin.mcp_confirms SET result = sqlc.arg(result) WHERE key_hash = sqlc.arg(key_hash);

-- name: AnnounceMCPTools :execrows
-- Records the tool list once per change in each environment; zero rows means it was announced already.
INSERT INTO admin.mcp_announced (env, fingerprint, at) VALUES (sqlc.arg(env), sqlc.arg(fingerprint), sqlc.arg(now)::timestamptz)
ON CONFLICT (env) DO UPDATE SET fingerprint = EXCLUDED.fingerprint, at = EXCLUDED.at
WHERE admin.mcp_announced.fingerprint <> EXCLUDED.fingerprint;
