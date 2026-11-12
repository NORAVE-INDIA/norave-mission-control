-- +goose Up
-- Staff sign in: passwords, 2FA, invites, sessions, two factor challenges and
-- recovery codes. Only hashes of tokens and codes are stored. 2FA secrets are
-- encrypted by the API before they reach the database.

ALTER TABLE admin.staff_users
  ADD COLUMN password_hash       text,
  ADD COLUMN totp_secret_enc     bytea,
  ADD COLUMN totp_nonce          bytea,
  ADD COLUMN totp_enabled_at     timestamptz,
  -- Last accepted TOTP step (unix time / 30). A code at or below it is refused, so a code works once.
  ADD COLUMN totp_last_step      bigint,
  ADD COLUMN failed_logins       integer NOT NULL DEFAULT 0,
  ADD COLUMN locked_until        timestamptz,
  ADD COLUMN last_login_at       timestamptz,
  ADD COLUMN password_changed_at timestamptz,
  ADD COLUMN disabled_at         timestamptz;

CREATE TABLE admin.invites (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  staff_id   uuid NOT NULL REFERENCES admin.staff_users(id),
  token_hash bytea NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  used_at    timestamptz,
  revoked_at timestamptz,
  -- Null when created from the command line.
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX invites_staff_idx ON admin.invites (staff_id);

CREATE TABLE admin.sessions (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  staff_id       uuid NOT NULL REFERENCES admin.staff_users(id),
  token_hash     bytea NOT NULL UNIQUE,
  created_at     timestamptz NOT NULL DEFAULT now(),
  last_seen_at   timestamptz NOT NULL DEFAULT now(),
  -- Absolute end of the session, whatever the activity.
  expires_at     timestamptz NOT NULL,
  step_up_at     timestamptz,
  revoked_at     timestamptz,
  revoked_reason text,
  ip             inet,
  user_agent     text
);
CREATE INDEX sessions_staff_active_idx ON admin.sessions (staff_id) WHERE revoked_at IS NULL;

CREATE TABLE admin.mfa_challenges (
  id                    uuid PRIMARY KEY DEFAULT uuidv7(),
  staff_id              uuid NOT NULL REFERENCES admin.staff_users(id),
  purpose               text NOT NULL CHECK (purpose IN ('login', 'enrol')),
  token_hash            bytea NOT NULL UNIQUE,
  -- Enrolment only: the new 2FA secret and password wait here until the first code proves the authenticator works.
  pending_secret_enc    bytea,
  pending_nonce         bytea,
  pending_password_hash text,
  attempts              integer NOT NULL DEFAULT 0,
  expires_at            timestamptz NOT NULL,
  used_at               timestamptz,
  created_at            timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX mfa_challenges_staff_idx ON admin.mfa_challenges (staff_id);

CREATE TABLE admin.recovery_codes (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  staff_id   uuid NOT NULL REFERENCES admin.staff_users(id),
  code_hash  bytea NOT NULL UNIQUE,
  used_at    timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX recovery_codes_staff_unused_idx ON admin.recovery_codes (staff_id) WHERE used_at IS NULL;

-- The audit page filters by person and by action, newest first.
CREATE INDEX audit_log_actor_idx ON admin.audit_log (actor_id, created_at DESC);
CREATE INDEX audit_log_action_idx ON admin.audit_log (action, created_at DESC);

-- Default privileges from migration 1 already give mc_api DML on these tables.
-- admin.audit_log stays append only for the API.

-- +goose Down
DROP INDEX admin.audit_log_action_idx;
DROP INDEX admin.audit_log_actor_idx;
DROP TABLE admin.recovery_codes;
DROP TABLE admin.mfa_challenges;
DROP TABLE admin.sessions;
DROP TABLE admin.invites;
ALTER TABLE admin.staff_users
  DROP COLUMN disabled_at,
  DROP COLUMN password_changed_at,
  DROP COLUMN last_login_at,
  DROP COLUMN locked_until,
  DROP COLUMN failed_logins,
  DROP COLUMN totp_last_step,
  DROP COLUMN totp_enabled_at,
  DROP COLUMN totp_nonce,
  DROP COLUMN totp_secret_enc,
  DROP COLUMN password_hash;
