-- +goose Up
-- Publishing (S5b): the outbox of calls to the store, product and collection versions, the working copy of a
-- live product, publish columns, and the site content versions.
-- Schemas catalog, content and ops only. No existing view is edited, and nothing S5a uses is dropped or renamed.

-- The outbox. A row is written in the same transaction as the change it tells the store about.
CREATE TABLE ops.outbox (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  target          text NOT NULL CHECK (target IN ('store_api')),
  event           text NOT NULL CHECK (event IN (
    'product.published', 'product.unpublished', 'product.archived', 'product.changed', 'product.deleted',
    'collection.published', 'collection.unpublished', 'collection.archived', 'collection.changed',
    'price.changed', 'site.published')),
  entity          text NOT NULL CHECK (entity IN ('product', 'collection', 'site')),
  entity_id       text NOT NULL,
  entity_version  integer,
  tags            text[] NOT NULL CHECK (cardinality(tags) BETWEEN 1 AND 50),
  dedupe_key      text,
  status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'dead')),
  attempts        integer NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  locked_until    timestamptz,
  last_status     integer,
  last_error      text CHECK (length(last_error) <= 300),
  created_by      uuid,
  created_at      timestamptz NOT NULL DEFAULT now(),
  sent_at         timestamptz,
  dead_at         timestamptz
);
CREATE UNIQUE INDEX outbox_dedupe_key ON ops.outbox (dedupe_key) WHERE dedupe_key IS NOT NULL;
CREATE INDEX outbox_due_idx ON ops.outbox (next_attempt_at) WHERE status = 'pending';
CREATE INDEX outbox_status_created_idx ON ops.outbox (status, created_at DESC);
REVOKE DELETE, TRUNCATE ON ops.outbox FROM mc_api;

-- +goose StatementBegin
CREATE FUNCTION ops.outbox_immutable() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
  IF (NEW.event, NEW.entity, NEW.entity_id, NEW.tags, NEW.created_at)
     IS DISTINCT FROM (OLD.event, OLD.entity, OLD.entity_id, OLD.tags, OLD.created_at) THEN
    RAISE EXCEPTION USING ERRCODE = 'NR030', MESSAGE = 'OUTBOX_LOCKED',
      DETAIL = 'What an outbox row says never changes.';
  END IF;
  RETURN NEW;
END
$fn$;
-- +goose StatementEnd
CREATE TRIGGER outbox_immutable BEFORE UPDATE ON ops.outbox
  FOR EACH ROW EXECUTE FUNCTION ops.outbox_immutable();

-- Sent rows older than the given age are removed by the tick job. Dead rows are never removed.
-- +goose StatementBegin
CREATE FUNCTION ops.outbox_purge(p_older_than interval) RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_count integer;
BEGIN
  IF p_older_than IS NULL OR p_older_than < interval '7 days' THEN
    RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'INVALID_ARGUMENT', DETAIL = 'Keep sent rows for at least 7 days.';
  END IF;
  DELETE FROM ops.outbox o WHERE o.status = 'sent' AND o.sent_at < pg_catalog.now() - p_older_than;
  GET DIAGNOSTICS v_count = ROW_COUNT;
  RETURN v_count;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION ops.outbox_purge(interval) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ops.outbox_purge(interval) TO mc_api;

-- Published versions of products and collections. Append only for the API.
CREATE TABLE catalog.publish_versions (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  entity            text NOT NULL CHECK (entity IN ('product', 'collection')),
  entity_id         uuid NOT NULL,
  version           integer NOT NULL CHECK (version > 0),
  action            text NOT NULL CHECK (action IN ('publish', 'restore_publish')),
  restored_from     integer,
  note              text CHECK (length(note) <= 200),
  snapshot          jsonb NOT NULL,
  published_by      uuid,
  published_by_name text NOT NULL,
  request_key       uuid,
  created_at        timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT publish_versions_unique UNIQUE (entity, entity_id, version)
);
CREATE INDEX publish_versions_entity_idx ON catalog.publish_versions (entity, entity_id, version DESC);
CREATE UNIQUE INDEX publish_versions_request_key ON catalog.publish_versions (entity, entity_id, request_key) WHERE request_key IS NOT NULL;
REVOKE UPDATE, DELETE, TRUNCATE ON catalog.publish_versions FROM mc_api;

-- The working copy of a live product or collection: only the changed fields.
CREATE TABLE catalog.entity_drafts (
  entity       text NOT NULL CHECK (entity IN ('product', 'collection')),
  entity_id    uuid NOT NULL,
  payload      jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
  base_version integer NOT NULL,
  updated_by   uuid,
  updated_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (entity, entity_id)
);

ALTER TABLE catalog.products
  ADD COLUMN published_version integer NOT NULL DEFAULT 0,
  ADD COLUMN published_at timestamptz,
  ADD COLUMN archived_at timestamptz;
ALTER TABLE catalog.collections
  ADD COLUMN published_version integer NOT NULL DEFAULT 0,
  ADD COLUMN published_at timestamptz,
  ADD COLUMN archived_at timestamptz;

-- Site content: one draft at most, a lock number for the draft, and published rows that cannot change.
ALTER TABLE content.site_versions
  ADD COLUMN note text CHECK (length(note) <= 200),
  ADD COLUMN published_by_name text,
  ADD COLUMN restored_from integer,
  ADD COLUMN revision integer NOT NULL DEFAULT 1,
  ADD COLUMN editor_meta jsonb NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN request_key uuid;
CREATE UNIQUE INDEX site_versions_one_draft_key ON content.site_versions ((true)) WHERE status = 'draft';
CREATE UNIQUE INDEX site_versions_request_key ON content.site_versions (request_key) WHERE request_key IS NOT NULL;

-- A published or archived row keeps its payload, and only a migration session can remove one.
-- +goose StatementBegin
CREATE FUNCTION content.site_versions_frozen() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
  IF TG_OP = 'DELETE' THEN
    IF OLD.status <> 'draft' AND session_user <> 'mc_migrator' THEN
      RAISE EXCEPTION USING ERRCODE = 'NR031', MESSAGE = 'FROZEN', DETAIL = 'A published version is never removed.';
    END IF;
    RETURN OLD;
  END IF;
  IF OLD.status <> 'draft' AND NEW.payload IS DISTINCT FROM OLD.payload THEN
    RAISE EXCEPTION USING ERRCODE = 'NR031', MESSAGE = 'FROZEN', DETAIL = 'A published version never changes.';
  END IF;
  RETURN NEW;
END
$fn$;
-- +goose StatementEnd
CREATE TRIGGER site_versions_frozen BEFORE UPDATE OR DELETE ON content.site_versions
  FOR EACH ROW EXECUTE FUNCTION content.site_versions_frozen();
REVOKE DELETE ON content.site_versions FROM mc_api;

-- A discarded draft is removed through this function, which deletes a draft row and nothing else.
-- +goose StatementBegin
CREATE FUNCTION content.discard_site_draft() RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_count integer;
BEGIN
  DELETE FROM content.site_versions s WHERE s.status = 'draft';
  GET DIAGNOSTICS v_count = ROW_COUNT;
  RETURN v_count;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION content.discard_site_draft() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION content.discard_site_draft() TO mc_api;

-- +goose Down
DROP FUNCTION content.discard_site_draft();
DROP TRIGGER site_versions_frozen ON content.site_versions;
DROP FUNCTION content.site_versions_frozen();
GRANT DELETE ON content.site_versions TO mc_api;
DROP INDEX content.site_versions_request_key;
DROP INDEX content.site_versions_one_draft_key;
ALTER TABLE content.site_versions
  DROP COLUMN request_key, DROP COLUMN editor_meta, DROP COLUMN revision, DROP COLUMN restored_from,
  DROP COLUMN published_by_name, DROP COLUMN note;

ALTER TABLE catalog.collections DROP COLUMN archived_at, DROP COLUMN published_at, DROP COLUMN published_version;
ALTER TABLE catalog.products DROP COLUMN archived_at, DROP COLUMN published_at, DROP COLUMN published_version;
DROP TABLE catalog.entity_drafts;
DROP TABLE catalog.publish_versions;

DROP FUNCTION ops.outbox_purge(interval);
DROP TRIGGER outbox_immutable ON ops.outbox;
DROP FUNCTION ops.outbox_immutable();
DROP TABLE ops.outbox;
