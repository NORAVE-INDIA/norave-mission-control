-- Share links (Phase 17, step 17a, 7 Dec 2026): the lookbook or a collection shared as a private link, with an end date
-- and an email gate, switched off at once. Mission Control keeps the key so the link can be copied again; the store
-- reads only the key's hash through the public view, so the store's side never holds a working link. Never deleted.
-- Plan: norave-workspace/08-strategy/tech/PHASE-17-SHARE-TOOLS-PLAN.md.

-- +goose Up
CREATE TABLE catalog.share_links (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name            text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
  kind            text NOT NULL CHECK (kind IN ('lookbook', 'collection')),
  collection_id   uuid REFERENCES catalog.collections (id),
  key             text NOT NULL UNIQUE CHECK (key ~ '^[A-Za-z0-9_-]{32}$'),
  key_hash        bytea NOT NULL UNIQUE CHECK (octet_length(key_hash) = 32),
  gate            boolean NOT NULL DEFAULT false,
  ends_at         timestamptz,
  active          boolean NOT NULL DEFAULT true,
  version         integer NOT NULL DEFAULT 1,
  created_by_name text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_by_name text NOT NULL,
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CHECK ((kind = 'collection') = (collection_id IS NOT NULL))
);
CREATE INDEX share_links_updated_idx ON catalog.share_links (updated_at DESC);
REVOKE DELETE, TRUNCATE ON catalog.share_links FROM mc_api;

-- The live links as the store sees them: switched on and not ended. No name, no key.
CREATE VIEW catalog_public.share_links_v1 AS
SELECT id, key_hash, kind, collection_id, gate, ends_at
  FROM catalog.share_links
 WHERE active AND (ends_at IS NULL OR ends_at > now());
GRANT SELECT ON catalog_public.share_links_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.share_links_v1;
DROP TABLE catalog.share_links;
