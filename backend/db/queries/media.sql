-- name: LockMediaUploads :exec
-- Serialises one person's new uploads so the pending limit cannot be beaten by two requests at once.
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(lock_key)::text, 0));

-- name: CountPendingMedia :one
-- Only unfinished uploads younger than the cutoff count: an old one can never lock a person out.
SELECT count(*) FROM catalog.media_assets
WHERE status = 'pending' AND uploaded_by = sqlc.arg(uploaded_by)::uuid AND created_at >= sqlc.arg(cutoff)::timestamptz;

-- name: CreateMediaAsset :one
INSERT INTO catalog.media_assets (original_filename, declared_type, declared_bytes, uploaded_by)
VALUES (sqlc.arg(original_filename), sqlc.arg(declared_type), sqlc.arg(declared_bytes), sqlc.narg(uploaded_by))
RETURNING id, created_at;

-- name: GetMediaAsset :one
SELECT a.id, a.status, a.original_filename, a.declared_type, a.declared_bytes, a.content_type, a.bytes, a.width, a.height,
       a.alt_text, a.crops, a.variant_version, a.variants, a.share_key, a.master_key, a.failure_reason,
       a.uploaded_by, COALESCE(u.full_name, CASE WHEN a.uploaded_by IS NOT NULL THEN 'Former team member' END, '')::text AS uploaded_by_name, a.created_at, a.updated_at, a.deleted_at,
       (SELECT count(*) FROM catalog.media_usages mu WHERE mu.asset_id = a.id)::int AS usage_count
FROM catalog.media_assets a
LEFT JOIN admin.staff_users u ON u.id = a.uploaded_by
WHERE a.id = $1;

-- name: LockMediaAsset :one
SELECT id, status, original_filename, declared_bytes, uploaded_by, alt_text, crops, variant_version, variants, share_key,
       master_key, deleted_at
FROM catalog.media_assets WHERE id = $1 FOR UPDATE;

-- name: MarkMediaReady :exec
UPDATE catalog.media_assets SET
  status = 'ready', content_type = sqlc.arg(content_type), bytes = sqlc.arg(bytes), width = sqlc.arg(width),
  height = sqlc.arg(height), sha256 = sqlc.arg(sha256), alt_text = sqlc.arg(alt_text), variant_version = 1,
  variants = sqlc.arg(variants), share_key = sqlc.arg(share_key), master_key = sqlc.arg(master_key), failure_reason = NULL,
  has_alpha = sqlc.arg(has_alpha), clear_corners = sqlc.arg(clear_corners), subject_box = sqlc.arg(subject_box)::int[]
WHERE id = sqlc.arg(id) AND status = 'pending';

-- name: MarkMediaFailed :exec
UPDATE catalog.media_assets SET status = 'failed', failure_reason = sqlc.arg(reason)
WHERE id = sqlc.arg(id) AND status = 'pending';

-- name: FindReadyMediaBySHA :one
SELECT id FROM catalog.media_assets
WHERE sha256 = sqlc.arg(sha256) AND status = 'ready' AND deleted_at IS NULL AND id <> sqlc.arg(except_id)::uuid
LIMIT 1;

-- name: GetMediaCutout :one
-- What is known about a picture as a cut-out, and where its master copy is, to read it once when it is not known.
SELECT id, master_key, clear_corners, subject_box, width FROM catalog.media_assets
WHERE id = $1 AND status = 'ready' AND deleted_at IS NULL;

-- name: SetMediaCutout :exec
-- Saves what the pixels say about a picture uploaded before cut-outs were read. Never overwrites a known answer.
UPDATE catalog.media_assets SET clear_corners = sqlc.arg(clear_corners), subject_box = sqlc.arg(subject_box)::int[]
WHERE id = sqlc.arg(id) AND clear_corners IS NULL;

-- name: UpdateMediaAlt :exec
UPDATE catalog.media_assets SET alt_text = sqlc.arg(alt_text) WHERE id = sqlc.arg(id) AND status = 'ready';

-- name: UpdateMediaVariants :execrows
-- Never writes alt_text: a crop save must not overwrite an alt text edited meanwhile.
UPDATE catalog.media_assets SET
  crops = sqlc.arg(crops), variant_version = sqlc.arg(new_version),
  variants = sqlc.arg(variants), share_key = sqlc.arg(share_key)
WHERE id = sqlc.arg(id) AND status = 'ready' AND variant_version = sqlc.arg(old_version);

-- name: SoftDeleteMedia :exec
UPDATE catalog.media_assets SET deleted_at = sqlc.arg(at), deleted_by = sqlc.narg(by)
WHERE id = sqlc.arg(id) AND status = 'ready' AND deleted_at IS NULL;

-- name: RestoreMedia :exec
UPDATE catalog.media_assets SET deleted_at = NULL, deleted_by = NULL
WHERE id = sqlc.arg(id) AND status = 'ready' AND deleted_at IS NOT NULL;

-- name: ListMediaNewest :many
SELECT a.id, a.alt_text, a.original_filename, a.width, a.height, a.bytes, a.content_type, a.created_at,
       COALESCE(u.full_name, CASE WHEN a.uploaded_by IS NOT NULL THEN 'Former team member' END, '')::text AS uploaded_by_name, a.variants, a.deleted_at,
       (SELECT count(*) FROM catalog.media_usages mu WHERE mu.asset_id = a.id)::int AS usage_count
FROM catalog.media_assets a
LEFT JOIN admin.staff_users u ON u.id = a.uploaded_by
WHERE a.status = 'ready'
  AND ((sqlc.arg(trashed)::boolean AND a.deleted_at IS NOT NULL) OR (NOT sqlc.arg(trashed)::boolean AND a.deleted_at IS NULL))
  AND (sqlc.narg(q)::text IS NULL OR (a.original_filename || ' ' || a.alt_text) ILIKE '%' || sqlc.narg(q)::text || '%')
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: ListMediaOldest :many
SELECT a.id, a.alt_text, a.original_filename, a.width, a.height, a.bytes, a.content_type, a.created_at,
       COALESCE(u.full_name, CASE WHEN a.uploaded_by IS NOT NULL THEN 'Former team member' END, '')::text AS uploaded_by_name, a.variants, a.deleted_at,
       (SELECT count(*) FROM catalog.media_usages mu WHERE mu.asset_id = a.id)::int AS usage_count
FROM catalog.media_assets a
LEFT JOIN admin.staff_users u ON u.id = a.uploaded_by
WHERE a.status = 'ready'
  AND ((sqlc.arg(trashed)::boolean AND a.deleted_at IS NOT NULL) OR (NOT sqlc.arg(trashed)::boolean AND a.deleted_at IS NULL))
  AND (sqlc.narg(q)::text IS NULL OR (a.original_filename || ' ' || a.alt_text) ILIKE '%' || sqlc.narg(q)::text || '%')
ORDER BY a.created_at ASC, a.id ASC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: ListMediaByName :many
SELECT a.id, a.alt_text, a.original_filename, a.width, a.height, a.bytes, a.content_type, a.created_at,
       COALESCE(u.full_name, CASE WHEN a.uploaded_by IS NOT NULL THEN 'Former team member' END, '')::text AS uploaded_by_name, a.variants, a.deleted_at,
       (SELECT count(*) FROM catalog.media_usages mu WHERE mu.asset_id = a.id)::int AS usage_count
FROM catalog.media_assets a
LEFT JOIN admin.staff_users u ON u.id = a.uploaded_by
WHERE a.status = 'ready'
  AND ((sqlc.arg(trashed)::boolean AND a.deleted_at IS NOT NULL) OR (NOT sqlc.arg(trashed)::boolean AND a.deleted_at IS NULL))
  AND (sqlc.narg(q)::text IS NULL OR (a.original_filename || ' ' || a.alt_text) ILIKE '%' || sqlc.narg(q)::text || '%')
ORDER BY lower(a.original_filename), a.id
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: CountMedia :one
SELECT count(*) FROM catalog.media_assets a
WHERE a.status = 'ready'
  AND ((sqlc.arg(trashed)::boolean AND a.deleted_at IS NOT NULL) OR (NOT sqlc.arg(trashed)::boolean AND a.deleted_at IS NULL))
  AND (sqlc.narg(q)::text IS NULL OR (a.original_filename || ' ' || a.alt_text) ILIKE '%' || sqlc.narg(q)::text || '%');

-- name: ListMediaUsages :many
SELECT entity, entity_id, field, label FROM catalog.media_usages
WHERE asset_id = $1 ORDER BY label, entity, entity_id, field;

-- name: UpsertMediaUsage :execrows
-- Only an image that is in the library and not in the trash can be used. Zero rows means it cannot.
-- FOR SHARE holds the asset row until the usage commits, so a delete running at the same time either
-- waits and then sees the usage, or has already trashed the image and this finds no row.
INSERT INTO catalog.media_usages (asset_id, entity, entity_id, field, label)
SELECT a.id, sqlc.arg(entity), sqlc.arg(entity_id), sqlc.arg(field), sqlc.arg(label)
FROM catalog.media_assets a
WHERE a.id = sqlc.arg(asset_id) AND a.status = 'ready' AND a.deleted_at IS NULL
FOR SHARE OF a
ON CONFLICT (asset_id, entity, entity_id, field) DO UPDATE SET label = EXCLUDED.label;

-- name: DeleteMediaUsage :exec
DELETE FROM catalog.media_usages
WHERE asset_id = sqlc.arg(asset_id) AND entity = sqlc.arg(entity) AND entity_id = sqlc.arg(entity_id) AND field = sqlc.arg(field);

-- name: ListStalePendingMedia :many
SELECT id FROM catalog.media_assets
WHERE status = 'pending' AND created_at < sqlc.arg(cutoff)::timestamptz
  AND (sqlc.narg(owner)::uuid IS NULL OR uploaded_by = sqlc.narg(owner)::uuid)
ORDER BY created_at LIMIT sqlc.arg(max_rows)::int;

-- name: GetMediaLookFit :one
-- What fitting a picture to the look frame needs: its size, whether it has see-through pixels, the box around the
-- model, where its master copy is, and its pictures.
SELECT id, original_filename, alt_text, width, height, has_alpha, subject_box, master_key, variants
FROM catalog.media_assets
WHERE id = $1 AND status = 'ready' AND deleted_at IS NULL;

-- name: KeptPictureKeys :many
-- Step 15g: of a picture's old files, those a re-crop keeps, so an email already in inboxes never loses its picture:
-- each one a campaign email on the store shows (its image_key), and every 16:9 file while the picture is a campaign's
-- thumbnail (an email being handed to the store right now may name one). Campaign emails are few, so no index.
SELECT e.image_key::text AS key FROM commerce.campaign_emails e WHERE e.image_key = ANY (sqlc.arg(keys)::text[])
UNION
SELECT k::text AS key FROM unnest(sqlc.arg(keys)::text[]) AS k
WHERE k LIKE '%/16x9/%' AND EXISTS (SELECT 1 FROM catalog.media_usages mu
    WHERE mu.asset_id = sqlc.arg(asset_id)::uuid AND mu.entity = 'campaign' AND mu.field = 'thumbnail');

-- name: ListOldMedia :many
-- Pictures whose files were made by an older rule and can be cut again from their master, the ones on products first:
-- less encoder effort than now, or no copy at the photo's own width (keepsOwnWidth in internal/media/process). The job
-- that asks runs every half hour over a library of hundreds, so no index.
SELECT a.id FROM catalog.media_assets a
WHERE a.status = 'ready' AND a.deleted_at IS NULL AND a.master_key IS NOT NULL
  AND (NOT a.variants @> jsonb_build_array(jsonb_build_object('effort', sqlc.arg(effort)::int))
    OR (a.width < sqlc.arg(widest)::int AND a.width * 10 >= 11 * (
      SELECT max((v->>'width')::int) FROM jsonb_array_elements(a.variants) v WHERE v->>'ratio' = 'orig')))
ORDER BY EXISTS (SELECT 1 FROM catalog.product_images p WHERE p.asset_id = a.id) DESC, a.created_at DESC, a.id;
