-- Campaigns (Phase 15b): content.campaigns and the pieces they are about.

-- name: ListCampaigns :many
-- Every live campaign, newest first, with its thumbnail's pictures. A search matches the title or the code.
SELECT c.id, c.title, c.offer, c.code, c.starts_on, c.ends_on, c.thumb_asset_id, c.version, c.updated_at, c.updated_by_name,
       a.variants AS thumb_variants, a.alt_text AS thumb_alt,
       (SELECT count(*) FROM content.campaign_products cp JOIN catalog.products p ON p.id = cp.product_id
         WHERE cp.campaign_id = c.id AND p.deleted_at IS NULL)::integer AS piece_count
  FROM content.campaigns c
  LEFT JOIN catalog.media_assets a ON a.id = c.thumb_asset_id AND a.deleted_at IS NULL
 WHERE c.deleted_at IS NULL
   AND (sqlc.arg(search)::text = '' OR c.title ILIKE '%' || sqlc.arg(search)::text || '%' OR c.code ILIKE '%' || sqlc.arg(search)::text || '%')
 ORDER BY c.created_at DESC, c.id
 LIMIT 200;

-- name: GetCampaign :one
SELECT c.id, c.title, c.offer, c.code, c.starts_on, c.ends_on, c.thumb_asset_id, c.image_prompt, c.version,
       c.created_at, c.created_by_name, c.updated_at, c.updated_by_name,
       a.variants AS thumb_variants, a.alt_text AS thumb_alt
  FROM content.campaigns c
  LEFT JOIN catalog.media_assets a ON a.id = c.thumb_asset_id AND a.deleted_at IS NULL
 WHERE c.id = $1 AND c.deleted_at IS NULL;

-- name: LockCampaigns :exec
-- Serialises the campaign codes, so two campaigns never take the same one at once.
SELECT pg_advisory_xact_lock(hashtext('content.campaigns'));

-- name: LockCampaign :one
SELECT id, title, offer, code, starts_on, ends_on, thumb_asset_id, image_prompt, version, deleted_at
  FROM content.campaigns WHERE id = $1 FOR UPDATE;

-- name: CampaignCodeTaken :one
-- Whether a live campaign other than this one has the code.
SELECT EXISTS (SELECT 1 FROM content.campaigns
                WHERE code = sqlc.arg(code) AND deleted_at IS NULL AND id IS DISTINCT FROM sqlc.narg(id)::uuid)::boolean;

-- name: InsertCampaign :one
INSERT INTO content.campaigns (title, offer, code, starts_on, ends_on, thumb_asset_id, created_by_name, updated_by_name)
VALUES (sqlc.arg(title), sqlc.arg(offer), sqlc.arg(code), sqlc.narg(starts_on), sqlc.narg(ends_on), sqlc.narg(thumb_asset_id),
        sqlc.arg(by_name), sqlc.arg(by_name))
RETURNING id;

-- name: UpdateCampaign :exec
UPDATE content.campaigns
   SET title = sqlc.arg(title), offer = sqlc.arg(offer), code = sqlc.arg(code), starts_on = sqlc.narg(starts_on),
       ends_on = sqlc.narg(ends_on), thumb_asset_id = sqlc.narg(thumb_asset_id), version = version + 1,
       updated_by_name = sqlc.arg(by_name)
 WHERE id = sqlc.arg(id);

-- name: SetCampaignPrompt :exec
UPDATE content.campaigns SET image_prompt = sqlc.arg(image_prompt), version = version + 1, updated_by_name = sqlc.arg(by_name)
 WHERE id = sqlc.arg(id);

-- name: SoftDeleteCampaign :exec
UPDATE content.campaigns SET deleted_at = now(), updated_by_name = sqlc.arg(by_name) WHERE id = sqlc.arg(id);

-- name: ListCampaignProducts :many
-- A campaign's pieces in order, with their first photo. Deleted products drop out.
SELECT cp.product_id, p.name, p.slug, p.status,
       (SELECT a.variants FROM catalog.product_images i JOIN catalog.media_assets a ON a.id = i.asset_id
         WHERE i.product_id = p.id AND a.deleted_at IS NULL ORDER BY i.position LIMIT 1) AS image_variants
  FROM content.campaign_products cp
  JOIN catalog.products p ON p.id = cp.product_id AND p.deleted_at IS NULL
 WHERE cp.campaign_id = $1
 ORDER BY cp.position;

-- name: DeleteCampaignProducts :exec
DELETE FROM content.campaign_products WHERE campaign_id = $1;

-- name: InsertCampaignProduct :exec
INSERT INTO content.campaign_products (campaign_id, product_id, position)
VALUES (sqlc.arg(campaign_id), sqlc.arg(product_id), sqlc.arg(position));

-- name: LiveProductNames :many
-- The products of the given ids that are not deleted, for checking a campaign's pieces.
SELECT id, name FROM catalog.products WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND deleted_at IS NULL;
