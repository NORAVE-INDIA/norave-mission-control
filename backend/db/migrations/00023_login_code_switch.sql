-- +goose Up
-- Each person may turn their login code off in Account settings (owner decision 2026-11-13). Off means
-- signing in with the password alone, and sensitive actions ask for the password again instead of a code.
-- On for everyone already here, so nothing changes until someone turns it off. The authenticator secret
-- stays on the row while it is off; turning it back on sets up a new one.
ALTER TABLE admin.staff_users ADD COLUMN two_factor_on boolean NOT NULL DEFAULT true;

-- "setup": scanning a new authenticator from Account settings to turn the code back on.
ALTER TABLE admin.mfa_challenges DROP CONSTRAINT mfa_challenges_purpose_check;
ALTER TABLE admin.mfa_challenges ADD CONSTRAINT mfa_challenges_purpose_check CHECK (purpose IN ('login', 'enrol', 'setup'));

-- +goose Down
DELETE FROM admin.mfa_challenges WHERE purpose = 'setup';
ALTER TABLE admin.mfa_challenges DROP CONSTRAINT mfa_challenges_purpose_check;
ALTER TABLE admin.mfa_challenges ADD CONSTRAINT mfa_challenges_purpose_check CHECK (purpose IN ('login', 'enrol'));
ALTER TABLE admin.staff_users DROP COLUMN two_factor_on;
