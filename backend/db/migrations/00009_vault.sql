-- +goose Up
-- The Vault: business records and integration keys, encrypted by the service before they reach the
-- database (envelope encryption, see internal/vault/crypto). Plain values are never stored here.
-- The store role gets no grant on these tables: it reads only vault.store_secrets.
CREATE TABLE vault.items (
  id                uuid PRIMARY KEY,
  kind              text NOT NULL CHECK (kind IN ('record', 'integration')),
  name              text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
  category          text NOT NULL DEFAULT 'General' CHECK (length(category) BETWEEN 1 AND 60),
  integration_key   text CHECK (integration_key IS NULL OR length(integration_key) BETWEEN 1 AND 80),
  hint              text CHECK (hint IS NULL OR length(hint) <= 8),
  notes_ciphertext  bytea,
  notes_nonce       bytea CHECK (notes_nonce IS NULL OR length(notes_nonce) = 12),
  value_ciphertext  bytea NOT NULL,
  value_nonce       bytea NOT NULL CHECK (length(value_nonce) = 12),
  wrapped_key       bytea NOT NULL,
  wrapped_key_nonce bytea NOT NULL CHECK (length(wrapped_key_nonce) = 12),
  key_version       integer NOT NULL DEFAULT 1 CHECK (key_version > 0),
  created_by        uuid,
  updated_by        uuid,
  last_revealed_at  timestamptz,
  last_revealed_by  uuid,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  deleted_at        timestamptz,
  CHECK ((notes_ciphertext IS NULL) = (notes_nonce IS NULL)),
  CHECK ((kind = 'integration') = (integration_key IS NOT NULL))
);
CREATE UNIQUE INDEX vault_items_kind_name_live_key ON vault.items (kind, name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX vault_items_integration_key_live_key ON vault.items (integration_key)
  WHERE integration_key IS NOT NULL AND deleted_at IS NULL;
-- updated_at means "someone changed this item". Revealing a value only records who looked and when,
-- so a change that touches nothing but last_revealed_at and last_revealed_by leaves updated_at alone.
CREATE TRIGGER vault_items_touch_updated_at BEFORE UPDATE ON vault.items
  FOR EACH ROW
  WHEN ((to_jsonb(OLD) - 'last_revealed_at' - 'last_revealed_by') IS DISTINCT FROM (to_jsonb(NEW) - 'last_revealed_at' - 'last_revealed_by'))
  EXECUTE FUNCTION ops.touch_updated_at();

-- The last connection test of each integration, so the Integrations screen can show
-- "Connected" or "Test failed" and when it was checked. One row per integration key.
CREATE TABLE vault.integration_tests (
  integration_key text PRIMARY KEY CHECK (length(integration_key) BETWEEN 1 AND 40),
  tested_at       timestamptz NOT NULL,
  ok              boolean NOT NULL,
  tested_by       uuid
);

-- +goose Down
DROP TABLE vault.integration_tests;
DROP TABLE vault.items;
