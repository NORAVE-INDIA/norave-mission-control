-- name: GetStaffByEmail :one
SELECT * FROM admin.staff_users WHERE email = $1;

-- name: GetStaffByID :one
SELECT * FROM admin.staff_users WHERE id = $1;

-- name: ReserveAttempt :one
-- Takes one of the account's five tries before a password or code is checked.
-- One atomic statement: it finds no row (so the try is refused) while the
-- account is locked or all five tries are already taken, so parallel guesses
-- can never be checked past the limit. failed_logins counts tries taken, and
-- a right password or code gives its try back or resets the count.
UPDATE admin.staff_users SET failed_logins = failed_logins + 1
WHERE id = sqlc.arg(id)
  AND (locked_until IS NULL OR locked_until <= sqlc.arg(now)::timestamptz)
  AND failed_logins < sqlc.arg(max_failures)::int
RETURNING failed_logins;

-- name: RefundAttempt :exec
-- Gives back a try that turned out right (or never reached a check).
UPDATE admin.staff_users SET failed_logins = GREATEST(failed_logins - 1, 0) WHERE id = $1;

-- name: UnlockStaff :exec
-- Break glass: clears the failure count and any lock.
-- Every address locked out of this account is cleared too (opening check 2, S14b).
WITH cleared AS (DELETE FROM admin.sign_in_tries WHERE staff_id = $1)
UPDATE admin.staff_users SET failed_logins = 0, locked_until = NULL WHERE id = $1;

-- name: RecordSuccessfulLogin :exec
UPDATE admin.staff_users
SET failed_logins = 0, locked_until = NULL, last_login_at = sqlc.arg(at)::timestamptz
WHERE id = sqlc.arg(id);

-- name: SetTOTPStep :execrows
-- Succeeds only when the step is newer than the last accepted one, so a code works once.
UPDATE admin.staff_users SET totp_last_step = sqlc.arg(step)::bigint
WHERE id = sqlc.arg(id) AND (totp_last_step IS NULL OR totp_last_step < sqlc.arg(step)::bigint);

-- name: ActivateStaff :execrows
UPDATE admin.staff_users SET
  password_hash = sqlc.arg(password_hash)::text,
  totp_secret_enc = sqlc.arg(totp_secret_enc)::bytea,
  totp_nonce = sqlc.arg(totp_nonce)::bytea,
  totp_enabled_at = sqlc.arg(at)::timestamptz,
  totp_last_step = sqlc.arg(step)::bigint,
  password_changed_at = sqlc.arg(at)::timestamptz,
  last_login_at = sqlc.arg(at)::timestamptz,
  failed_logins = 0,
  locked_until = NULL,
  two_factor_on = true,
  status = 'active'
WHERE id = sqlc.arg(id) AND status = 'invited';

-- name: ActivateStaffWithoutCode :execrows
-- The person skipped the authenticator when joining: the password alone signs
-- them in, and the login code can be turned on later in Account settings.
UPDATE admin.staff_users SET
  password_hash = sqlc.arg(password_hash)::text,
  totp_secret_enc = NULL,
  totp_nonce = NULL,
  totp_enabled_at = NULL,
  totp_last_step = NULL,
  password_changed_at = sqlc.arg(at)::timestamptz,
  last_login_at = sqlc.arg(at)::timestamptz,
  two_factor_on = false,
  status = 'active'
WHERE id = sqlc.arg(id) AND status = 'invited';

-- name: ClearStaffCredentials :exec
-- Break glass reset: the person has to be invited again.
UPDATE admin.staff_users SET
  password_hash = NULL, totp_secret_enc = NULL, totp_nonce = NULL, totp_enabled_at = NULL,
  totp_last_step = NULL, password_changed_at = NULL, failed_logins = 0, locked_until = NULL,
  status = 'invited'
WHERE id = $1;

-- name: CreateChallenge :one
INSERT INTO admin.mfa_challenges
  (staff_id, purpose, token_hash, pending_secret_enc, pending_nonce, pending_password_hash, expires_at)
VALUES (
  sqlc.arg(staff_id), sqlc.arg(purpose), sqlc.arg(token_hash), sqlc.narg(pending_secret_enc),
  sqlc.narg(pending_nonce), sqlc.narg(pending_password_hash), sqlc.arg(expires_at)
)
RETURNING id;

-- name: GetChallengeByHash :one
SELECT * FROM admin.mfa_challenges WHERE token_hash = $1;

-- name: ConsumeChallengeAttempt :one
-- Takes one of a challenge's five tries before a code is checked. Atomic: no
-- row means the challenge is used, expired or out of tries.
UPDATE admin.mfa_challenges SET attempts = attempts + 1
WHERE id = sqlc.arg(id) AND used_at IS NULL AND expires_at > sqlc.arg(now)::timestamptz AND attempts < sqlc.arg(max_attempts)::int
RETURNING attempts;

-- name: UseChallenge :execrows
UPDATE admin.mfa_challenges SET used_at = sqlc.arg(at)::timestamptz
WHERE id = sqlc.arg(id) AND used_at IS NULL AND expires_at > sqlc.arg(at)::timestamptz;

-- name: EndChallenges :exec
-- Closes every open challenge of one kind for a person, so a new one replaces them.
UPDATE admin.mfa_challenges SET used_at = sqlc.arg(at)::timestamptz
WHERE staff_id = sqlc.arg(staff_id) AND purpose = sqlc.arg(purpose) AND used_at IS NULL;

-- name: CreateInvite :one
INSERT INTO admin.invites (staff_id, token_hash, expires_at, created_by)
VALUES (sqlc.arg(staff_id), sqlc.arg(token_hash), sqlc.arg(expires_at), sqlc.narg(created_by))
RETURNING id;

-- name: GetInviteByHash :one
SELECT i.id, i.staff_id, i.expires_at, i.used_at, i.revoked_at,
       u.full_name, u.email, u.status AS staff_status
FROM admin.invites i
JOIN admin.staff_users u ON u.id = i.staff_id
WHERE i.token_hash = $1;

-- name: UseInvite :execrows
UPDATE admin.invites SET used_at = sqlc.arg(at)::timestamptz
WHERE id = sqlc.arg(id) AND used_at IS NULL AND revoked_at IS NULL AND expires_at > sqlc.arg(at)::timestamptz;

-- name: RevokeInvitesForStaff :exec
UPDATE admin.invites SET revoked_at = sqlc.arg(at)::timestamptz
WHERE staff_id = sqlc.arg(staff_id) AND used_at IS NULL AND revoked_at IS NULL;

-- name: CreateSession :one
INSERT INTO admin.sessions (staff_id, token_hash, expires_at, last_seen_at, ip, user_agent)
VALUES (
  sqlc.arg(staff_id), sqlc.arg(token_hash), sqlc.arg(expires_at), sqlc.arg(now)::timestamptz,
  NULLIF(sqlc.arg(ip)::text, '')::inet, NULLIF(sqlc.arg(user_agent)::text, '')
)
RETURNING id;

-- name: GetSessionByHash :one
SELECT s.id AS session_id, s.created_at, s.last_seen_at, s.expires_at, s.step_up_at, s.revoked_at,
       u.id AS staff_id, u.full_name, u.email, u.role, u.status, u.avatar_key, u.two_factor_on, u.nav_pins,
       -- A partner (Phase 9) sees and adds expenses whatever their role; read on every request, so never stale.
       EXISTS (SELECT 1 FROM finance.partners p WHERE p.staff_user_id = u.id AND p.active)::bool AS partner
FROM admin.sessions s
JOIN admin.staff_users u ON u.id = s.staff_id
WHERE s.token_hash = $1;

-- name: TouchSession :exec
-- Moves last_seen_at forward only when it is older than the cutoff, so a busy page writes once a minute.
UPDATE admin.sessions SET last_seen_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id) AND last_seen_at < sqlc.arg(cutoff)::timestamptz;

-- name: SetSessionStepUp :exec
UPDATE admin.sessions SET step_up_at = sqlc.arg(at)::timestamptz WHERE id = sqlc.arg(id);

-- name: RevokeSession :execrows
UPDATE admin.sessions SET revoked_at = sqlc.arg(at)::timestamptz, revoked_reason = sqlc.arg(reason)::text
WHERE id = sqlc.arg(id) AND staff_id = sqlc.arg(staff_id) AND revoked_at IS NULL;

-- name: RevokeSessionsForStaff :execrows
UPDATE admin.sessions SET revoked_at = sqlc.arg(at)::timestamptz, revoked_reason = sqlc.arg(reason)::text
WHERE staff_id = sqlc.arg(staff_id) AND revoked_at IS NULL;

-- name: RevokeOtherSessions :execrows
UPDATE admin.sessions SET revoked_at = sqlc.arg(at)::timestamptz, revoked_reason = sqlc.arg(reason)::text
WHERE staff_id = sqlc.arg(staff_id) AND id <> sqlc.arg(keep_id) AND revoked_at IS NULL;

-- name: ListActiveSessions :many
SELECT id, created_at, last_seen_at, COALESCE(host(ip), '')::text AS ip, COALESCE(user_agent, '')::text AS user_agent
FROM admin.sessions
WHERE staff_id = sqlc.arg(staff_id) AND revoked_at IS NULL
  AND expires_at > sqlc.arg(now)::timestamptz AND last_seen_at > sqlc.arg(idle_cutoff)::timestamptz
ORDER BY last_seen_at DESC, id DESC;

-- name: InsertRecoveryCode :exec
INSERT INTO admin.recovery_codes (staff_id, code_hash) VALUES ($1, $2);

-- name: ConsumeRecoveryCode :execrows
UPDATE admin.recovery_codes SET used_at = sqlc.arg(at)::timestamptz
WHERE staff_id = sqlc.arg(staff_id) AND code_hash = sqlc.arg(code_hash) AND used_at IS NULL;

-- name: DeleteRecoveryCodes :exec
DELETE FROM admin.recovery_codes WHERE staff_id = $1;

-- name: CountUnusedRecoveryCodes :one
SELECT count(*) FROM admin.recovery_codes WHERE staff_id = $1 AND used_at IS NULL;

-- name: TurnLoginCodeOff :execrows
-- The person signs in with the password alone from now on.
UPDATE admin.staff_users SET two_factor_on = false WHERE id = $1 AND two_factor_on;

-- name: TurnLoginCodeOn :execrows
-- A newly scanned authenticator replaces the old one and the code is asked for again.
UPDATE admin.staff_users SET
  totp_secret_enc = sqlc.arg(totp_secret_enc)::bytea,
  totp_nonce = sqlc.arg(totp_nonce)::bytea,
  totp_enabled_at = sqlc.arg(at)::timestamptz,
  totp_last_step = sqlc.arg(step)::bigint,
  two_factor_on = true
WHERE id = sqlc.arg(id) AND status = 'active';

-- name: CreatePasswordReset :one
INSERT INTO admin.password_resets (staff_id, token_hash, expires_at, created_at)
VALUES (sqlc.arg(staff_id), sqlc.arg(token_hash), sqlc.arg(expires_at), sqlc.arg(created_at)::timestamptz)
RETURNING id;

-- name: EndPasswordResets :exec
-- Closes every open link of the person, so only the newest one works.
UPDATE admin.password_resets SET used_at = sqlc.arg(at)::timestamptz
WHERE staff_id = sqlc.arg(staff_id) AND used_at IS NULL;

-- name: PasswordResetsSince :one
-- How many links the person was sent since a moment, to hold back floods.
SELECT count(*)::int FROM admin.password_resets
WHERE staff_id = sqlc.arg(staff_id) AND created_at > sqlc.arg(since)::timestamptz;

-- name: GetPasswordResetByHash :one
SELECT r.id, r.staff_id, r.expires_at, r.used_at, u.full_name, u.email, u.status
FROM admin.password_resets r
JOIN admin.staff_users u ON u.id = r.staff_id
WHERE r.token_hash = $1;

-- name: UsePasswordReset :execrows
UPDATE admin.password_resets SET used_at = sqlc.arg(at)::timestamptz
WHERE id = sqlc.arg(id) AND used_at IS NULL AND expires_at > sqlc.arg(at)::timestamptz;

-- name: SetStaffPassword :execrows
-- A new password; the failure count and any lockout are cleared with it.
UPDATE admin.staff_users SET
  password_hash = sqlc.arg(password_hash)::text,
  password_changed_at = sqlc.arg(at)::timestamptz,
  failed_logins = 0,
  locked_until = NULL
WHERE id = sqlc.arg(id) AND status = 'active';

-- Sign in tries per account and address (opening check 2, S14b). The address is a keyed hash: the visitor's address
-- before sign in, the session after it.

-- name: ReservePairAttempt :one
-- Takes one of this address's five tries on this account, in one atomic statement like ReserveAttempt: no row comes
-- back while the address is locked out of the account or all its tries are taken. A lock that has run out starts
-- the count again.
INSERT INTO admin.sign_in_tries AS t (staff_id, addr_hash, failed, updated_at)
VALUES (sqlc.arg(staff_id), sqlc.arg(addr_hash), 1, sqlc.arg(now)::timestamptz)
ON CONFLICT (staff_id, addr_hash) DO UPDATE
  SET failed = CASE WHEN t.locked_until IS NOT NULL THEN 1 ELSE t.failed + 1 END,
      locked_until = NULL, updated_at = sqlc.arg(now)::timestamptz
  WHERE (t.locked_until IS NULL OR t.locked_until <= sqlc.arg(now)::timestamptz)
    AND (t.locked_until IS NOT NULL OR t.failed < sqlc.arg(max_failures)::int)
RETURNING failed;

-- name: RefundPairAttempt :exec
-- Gives back this address's try that turned out right (or never reached a check).
UPDATE admin.sign_in_tries SET failed = GREATEST(failed - 1, 0)
WHERE staff_id = sqlc.arg(staff_id) AND addr_hash = sqlc.arg(addr_hash) AND locked_until IS NULL;

-- name: PairTries :one
-- This address's count and lock on the account (a plain read: the locks themselves are single statements).
SELECT failed, locked_until FROM admin.sign_in_tries
WHERE staff_id = sqlc.arg(staff_id) AND addr_hash = sqlc.arg(addr_hash);

-- name: ClearPair :exec
-- A finished sign in from this address: its count is gone.
DELETE FROM admin.sign_in_tries WHERE staff_id = sqlc.arg(staff_id) AND addr_hash = sqlc.arg(addr_hash);

-- name: PruneSignInTries :execrows
-- Clears addresses not tried for a day and no longer locked.
DELETE FROM admin.sign_in_tries
WHERE updated_at < sqlc.arg(before)::timestamptz AND (locked_until IS NULL OR locked_until < sqlc.arg(now)::timestamptz);

-- name: LockAccountIfSpent :execrows
-- Locks the whole account once all its tries are spent, in one statement, so many wrong tries at once never queue
-- behind a row lock. One row back means this call locked it (the count starts again from zero).
UPDATE admin.staff_users SET failed_logins = 0, locked_until = sqlc.arg(lock_until)::timestamptz
WHERE id = sqlc.arg(id) AND failed_logins >= sqlc.arg(max_failures)::int
  AND (locked_until IS NULL OR locked_until <= sqlc.arg(now)::timestamptz);

-- name: LockPairIfSpent :execrows
-- The same for one address on the account.
UPDATE admin.sign_in_tries SET failed = 0, locked_until = sqlc.arg(lock_until)::timestamptz, updated_at = sqlc.arg(now)::timestamptz
WHERE staff_id = sqlc.arg(staff_id) AND addr_hash = sqlc.arg(addr_hash) AND failed >= sqlc.arg(max_failures)::int
  AND (locked_until IS NULL OR locked_until <= sqlc.arg(now)::timestamptz);

-- name: SaveNavPins :execrows
-- The person's own pinned menu items (Pinned pages), replaced whole, only while they are still the list the page read
-- (`was`), so a second tab never undoes the first; 0 rows when they changed meanwhile or the account is not active.
UPDATE admin.staff_users SET nav_pins = sqlc.arg(pins)::text[]
WHERE id = sqlc.arg(id)::uuid AND status = 'active' AND nav_pins = sqlc.arg(was)::text[];
