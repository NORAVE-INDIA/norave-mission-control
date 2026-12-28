-- Site content versions (S5b).

-- name: GetPublishedSite :one
SELECT * FROM content.site_versions WHERE status = 'published';

-- name: GetSiteDraft :one
SELECT * FROM content.site_versions WHERE status = 'draft';

-- name: LockSiteDraft :one
SELECT * FROM content.site_versions WHERE status = 'draft' FOR UPDATE;

-- name: LockSiteTable :exec
-- Serialises everything that creates, publishes or discards the site draft.
SELECT pg_advisory_xact_lock(hashtext('content.site_versions'));

-- name: InsertSiteDraft :one
INSERT INTO content.site_versions (version, status, payload, editor_meta, created_by, restored_from)
VALUES ((SELECT COALESCE(max(version), 0) + 1 FROM content.site_versions), 'draft', sqlc.arg(payload), sqlc.arg(editor_meta),
        sqlc.narg(created_by), sqlc.narg(restored_from))
RETURNING *;

-- name: UpdateSiteDraft :exec
UPDATE content.site_versions SET payload = sqlc.arg(payload), editor_meta = sqlc.arg(editor_meta), revision = revision + 1
WHERE status = 'draft';

-- name: ArchiveSitePublished :exec
UPDATE content.site_versions SET status = 'archived' WHERE status = 'published';

-- name: PublishSiteDraft :exec
UPDATE content.site_versions SET status = 'published', payload = sqlc.arg(payload), published_at = now(),
  published_by = sqlc.narg(published_by), published_by_name = sqlc.arg(published_by_name), note = sqlc.narg(note),
  request_key = sqlc.narg(request_key), revision = revision + 1
WHERE status = 'draft';

-- name: DiscardSiteDraft :one
SELECT content.discard_site_draft()::int;

-- name: GetSiteVersion :one
SELECT * FROM content.site_versions WHERE version = $1 AND status <> 'draft';

-- name: SiteVersionByKey :one
SELECT version FROM content.site_versions WHERE request_key = $1;

-- name: ListSiteVersions :many
SELECT version, status, note, published_by_name, published_at, restored_from, count(*) OVER ()::bigint AS total_rows
FROM content.site_versions WHERE status <> 'draft' ORDER BY version DESC LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(page_offset);

-- name: SiteHeroAsset :one
SELECT id, alt_text, variants FROM catalog.media_assets WHERE id = $1;

-- name: ProductOnStore :one
-- Whether a store product page exists for this web address right now (active, not in the trash).
SELECT EXISTS (SELECT 1 FROM catalog_public.products_v1 WHERE slug = $1)::boolean AS on_store;

-- name: CollectionOnStore :one
-- Whether a store category page exists for this web address right now.
SELECT EXISTS (SELECT 1 FROM catalog_public.collections_v1 WHERE slug = $1)::boolean AS on_store;

-- name: LinkProducts :many
-- The products on the store, for the link picker (E1): the same set ProductOnStore counts as there, by name, with
-- the main photo (finished and not deleted, as the store shows it).
-- shortcut: capped at 500, so past 500 products a link to one left out reads as missing in the picker; search on the
-- server when the catalog grows that far.
SELECT p.slug::text AS slug, p.name::text AS name,
       COALESCE((SELECT a.variants FROM catalog.product_images pi JOIN catalog.media_assets a ON a.id = pi.asset_id
         WHERE pi.product_id = p.id AND pi.position = 0 AND a.status = 'ready' AND a.deleted_at IS NULL LIMIT 1), '[]'::jsonb)::jsonb AS thumb_variants
  FROM catalog_public.products_v1 p
 ORDER BY p.name, p.slug
 LIMIT 500;

-- name: LinkCollections :many
-- The categories on the store, for the link picker (E1): the same set CollectionOnStore counts, in the store's order.
SELECT c.slug::text AS slug, c.name::text AS name, COALESCE(c.cover_variants, '[]'::jsonb)::jsonb AS thumb_variants
  FROM catalog_public.collections_v1 c
 ORDER BY c.position, c.name
 LIMIT 500;

-- name: AnyCollectionOnStore :one
-- Whether the store has at least one category, so the page listing them exists.
SELECT EXISTS (SELECT 1 FROM catalog_public.collections_v1)::boolean AS on_store;

-- name: PreviewLinkAudited :one
-- True when this person already has a preview link row for this draft revision (repeats are not logged again).
SELECT EXISTS (
  SELECT 1 FROM admin.audit_log
   WHERE actor_id = sqlc.arg(actor_id)::uuid AND action = 'site.preview_link_created' AND entity = 'site'
     AND (after->>'version')::int = sqlc.arg(version)::int AND (after->>'revision')::int = sqlc.arg(revision)::int
)::boolean AS audited;

-- name: SeasonPiece :one
-- What the season's warnings need to know of one piece: on the store, can be bought right now (in stock, or its batch
-- still takes reservations), and has a see-through photo for the window (its own, or its front cut-out on the rail).
SELECT EXISTS (SELECT 1 FROM catalog_public.products_v1 WHERE slug = sqlc.arg(slug)::text)::boolean AS on_store,
       EXISTS (SELECT 1 FROM catalog_public.products_v1 p
                WHERE p.slug = sqlc.arg(slug)::text
                  AND ((p.sell_state = 'ready' AND EXISTS (SELECT 1 FROM catalog_public.variants_v1 v WHERE v.product_id = p.id AND v.available > 0))
                    OR (p.sell_state = 'preorder' AND EXISTS (SELECT 1 FROM catalog_public.batches_v1 b WHERE b.product_id = p.id AND b.taking))))::boolean AS can_buy,
       EXISTS (SELECT 1 FROM catalog_public.products_v1 p JOIN catalog_public.product_cutouts_v1 c ON c.product_id = p.id
                WHERE p.slug = sqlc.arg(slug)::text)::boolean AS see_through;

-- name: CountWomensPieces :one
-- How many pieces on the store are for women or for everyone, so her side is not opened half empty.
SELECT count(*) FROM catalog_public.product_audience_v1 WHERE made_for IN ('women', 'everyone');

-- name: SeasonVersions :many
-- The season of every version published since a moment, and of the one on the store then (W6).
SELECT published_at::timestamptz AS at, COALESCE(payload->'season', '{}')::jsonb AS season
FROM content.site_versions
WHERE status <> 'draft' AND published_at >= COALESCE(
  (SELECT max(b.published_at) FROM content.site_versions b WHERE b.status <> 'draft' AND b.published_at <= sqlc.arg(since)::timestamptz),
  sqlc.arg(since)::timestamptz)
ORDER BY published_at, version;
