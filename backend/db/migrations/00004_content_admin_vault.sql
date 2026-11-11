-- +goose Up
-- Published site content versions, staff accounts, the audit log and the
-- encrypted secrets the store needs. Passwords, 2FA and sessions come in S3.

CREATE TABLE content.site_versions (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  version      integer NOT NULL UNIQUE CHECK (version > 0),
  status       text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'archived')),
  -- Same shape as the store's /v1/site JSON.
  payload      jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
  created_by   uuid,
  published_by uuid,
  published_at timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now()
);
-- At most one published version at any time.
CREATE UNIQUE INDEX site_versions_one_published_key ON content.site_versions ((true)) WHERE status = 'published';
CREATE TRIGGER site_versions_touch_updated_at BEFORE UPDATE ON content.site_versions
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

CREATE TABLE admin.staff_users (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  email      public.citext NOT NULL UNIQUE,
  full_name  text NOT NULL CHECK (length(full_name) BETWEEN 1 AND 120),
  role       text NOT NULL CHECK (role IN ('owner', 'admin', 'editor', 'operations', 'finance', 'viewer')),
  status     text NOT NULL DEFAULT 'invited' CHECK (status IN ('invited', 'active', 'disabled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER staff_users_touch_updated_at BEFORE UPDATE ON admin.staff_users
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

CREATE TABLE admin.audit_log (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  actor_id    uuid,
  actor_label text NOT NULL,
  action      text NOT NULL,
  entity      text NOT NULL,
  entity_id   text,
  before      jsonb,
  after       jsonb,
  ip          inet,
  request_id  text,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_entity_idx ON admin.audit_log (entity, entity_id, created_at DESC);
CREATE INDEX audit_log_created_idx ON admin.audit_log (created_at DESC);
-- The audit log is append only for the API.
REVOKE UPDATE, DELETE ON admin.audit_log FROM mc_api;

CREATE TABLE vault.store_secrets (
  id          uuid PRIMARY KEY DEFAULT uuidv7(),
  name        text NOT NULL UNIQUE CHECK (name ~ '^[a-z0-9_]{1,64}$'),
  ciphertext  bytea NOT NULL,
  nonce       bytea NOT NULL CHECK (length(nonce) = 12),
  key_version integer NOT NULL DEFAULT 1 CHECK (key_version > 0),
  updated_by  uuid,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
GRANT SELECT ON vault.store_secrets TO store_api;
CREATE TRIGGER store_secrets_touch_updated_at BEFORE UPDATE ON vault.store_secrets
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

-- +goose Down
DROP TABLE vault.store_secrets;
DROP TABLE admin.audit_log;
DROP TABLE admin.staff_users;
DROP TABLE content.site_versions;
