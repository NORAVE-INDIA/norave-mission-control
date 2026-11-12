-- +goose Up
-- Media library: one row per uploaded image and a table that records where each
-- image is used (written by later steps). Only storage keys are kept, never
-- URLs: the public address is put in front of a key when a response is built.

CREATE TABLE catalog.media_assets (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  status            text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready', 'failed')),
  original_filename text NOT NULL CHECK (length(original_filename) BETWEEN 1 AND 255),
  declared_type     text NOT NULL,
  declared_bytes    bigint NOT NULL CHECK (declared_bytes BETWEEN 1 AND 15728640),
  content_type      text,
  bytes             bigint,
  width             integer,
  height            integer,
  sha256            bytea,
  alt_text          text NOT NULL DEFAULT '' CHECK (length(alt_text) <= 250),
  -- Normalised crop rectangles per ratio, for example {"1x1": {"x": 0.1, "y": 0, "w": 0.8, "h": 1}}.
  crops             jsonb NOT NULL DEFAULT '{}'::jsonb,
  variant_version   integer NOT NULL DEFAULT 0,
  -- List of {ratio, width, height, key, bytes}.
  variants          jsonb NOT NULL DEFAULT '[]'::jsonb,
  share_key         text,
  failure_reason    text,
  uploaded_by       uuid,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  deleted_at        timestamptz,
  deleted_by        uuid,
  -- Every image in the library says what it shows.
  CONSTRAINT media_assets_ready_has_alt CHECK (status <> 'ready' OR length(btrim(alt_text)) > 0)
);

CREATE INDEX media_assets_library_idx ON catalog.media_assets (created_at DESC, id DESC)
  WHERE deleted_at IS NULL AND status = 'ready';
CREATE INDEX media_assets_library_name_idx ON catalog.media_assets (lower(original_filename), id)
  WHERE deleted_at IS NULL AND status = 'ready';
CREATE INDEX media_assets_trash_idx ON catalog.media_assets (created_at DESC, id DESC)
  WHERE deleted_at IS NOT NULL AND status = 'ready';
CREATE INDEX media_assets_search_trgm_idx ON catalog.media_assets
  USING gin ((original_filename || ' ' || alt_text) public.gin_trgm_ops);
-- The same image is never in the library twice.
CREATE UNIQUE INDEX media_assets_sha256_live_key ON catalog.media_assets (sha256)
  WHERE status = 'ready' AND deleted_at IS NULL;
-- Unfinished uploads: how many a person has, and which ones the cleanup job should end.
CREATE INDEX media_assets_pending_user_idx ON catalog.media_assets (uploaded_by) WHERE status = 'pending';
CREATE INDEX media_assets_pending_age_idx ON catalog.media_assets (created_at) WHERE status = 'pending';

CREATE TRIGGER media_assets_touch_updated_at BEFORE UPDATE ON catalog.media_assets
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

CREATE TABLE catalog.media_usages (
  asset_id   uuid NOT NULL REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  entity     text NOT NULL,
  entity_id  uuid NOT NULL,
  field      text NOT NULL,
  -- Plain words for the delete warning, for example "Product: Classic felt hat, main image".
  label      text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (asset_id, entity, entity_id, field)
);
CREATE INDEX media_usages_entity_idx ON catalog.media_usages (entity, entity_id);

-- Default privileges from migration 1 already give mc_api DML on these tables.

-- +goose Down
DROP TABLE catalog.media_usages;
DROP TABLE catalog.media_assets;
