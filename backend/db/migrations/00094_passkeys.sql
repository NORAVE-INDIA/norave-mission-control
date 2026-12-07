-- Face ID sign in (step P1, 8 Dec 2026, docs/PASSKEYS.md): a team member's passkeys, and the five minute challenges
-- that add one, sign in with one or confirm a step with one. A passkey goes with its account (cascade), like the
-- account's other sign in rows.

-- +goose Up
CREATE TABLE admin.passkeys (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  staff_id      uuid NOT NULL REFERENCES admin.staff_users(id) ON DELETE CASCADE,
  credential_id bytea NOT NULL UNIQUE,
  -- The library's credential: public key, flags and counter, saved again after every use.
  credential    jsonb NOT NULL,
  name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
  created_at    timestamptz NOT NULL DEFAULT now(),
  last_used_at  timestamptz
);
CREATE INDEX passkeys_staff_idx ON admin.passkeys (staff_id);

-- A sign in challenge has no person yet; adding one and confirming a step belong to the signed in person.
CREATE TABLE admin.passkey_challenges (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  token_hash bytea NOT NULL UNIQUE,
  purpose    text NOT NULL CHECK (purpose IN ('add', 'sign_in', 'step_up')),
  staff_id   uuid REFERENCES admin.staff_users(id) ON DELETE CASCADE,
  data       jsonb NOT NULL,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT passkey_challenges_person CHECK ((purpose = 'sign_in') = (staff_id IS NULL))
);
CREATE INDEX passkey_challenges_expires_idx ON admin.passkey_challenges (expires_at);
CREATE INDEX passkey_challenges_staff_idx ON admin.passkey_challenges (staff_id) WHERE staff_id IS NOT NULL;

-- Default privileges from migration 1 already give mc_api DML on these tables.

-- +goose Down
DROP TABLE admin.passkey_challenges;
DROP TABLE admin.passkeys;
