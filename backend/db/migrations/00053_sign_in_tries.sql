-- Opening check 2 (S14b, 3 Dec 2026): wrong sign in tries are counted per account and address, so five wrong
-- passwords from one place lock that place out of that account, never the owner everywhere. The address is kept
-- only as a keyed hash (never the address itself). Before sign in it is the visitor's address; after it (step up,
-- password change) it is the session. admin.staff_users keeps the whole account's count, with a higher limit, for
-- guessing spread over many addresses. Rows are cleared a day after their last try.

-- +goose Up
CREATE TABLE admin.sign_in_tries (
  staff_id     uuid NOT NULL REFERENCES admin.staff_users (id) ON DELETE CASCADE,
  addr_hash    bytea NOT NULL CHECK (octet_length(addr_hash) = 32),
  failed       integer NOT NULL DEFAULT 0 CHECK (failed >= 0),
  locked_until timestamptz,
  updated_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (staff_id, addr_hash)
);
CREATE INDEX sign_in_tries_updated_idx ON admin.sign_in_tries (updated_at);

-- +goose Down
DROP TABLE admin.sign_in_tries;
