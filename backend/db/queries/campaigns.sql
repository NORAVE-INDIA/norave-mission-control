-- Campaigns (Phase 15b): content.campaigns and the pieces they are about.

-- name: ListCampaigns :many
-- Every live campaign, newest first, with its thumbnail's pictures. A search matches the title or the code.
SELECT c.id, c.title, c.offer, c.code, c.starts_on, c.ends_on, c.thumb_asset_id, c.version, c.updated_at, c.updated_by_name,
       a.variants AS thumb_variants, a.alt_text AS thumb_alt,
       (SELECT count(*) FROM content.campaign_products cp JOIN catalog.products p ON p.id = cp.product_id
         WHERE cp.campaign_id = c.id AND p.deleted_at IS NULL)::integer AS piece_count,
       EXISTS (SELECT 1 FROM content.campaign_emails e WHERE e.campaign_id = c.id AND e.state = 'scheduled')::boolean AS has_scheduled
  FROM content.campaigns c
  LEFT JOIN catalog.media_assets a ON a.id = c.thumb_asset_id AND a.deleted_at IS NULL
 WHERE c.deleted_at IS NULL
   AND (sqlc.arg(search)::text = '' OR c.title ILIKE '%' || sqlc.arg(search)::text || '%' OR c.code ILIKE '%' || sqlc.arg(search)::text || '%')
 ORDER BY c.created_at DESC, c.id
 LIMIT 200;

-- name: GetCampaign :one
SELECT c.id, c.title, c.offer, c.code, c.starts_on, c.ends_on, c.thumb_asset_id, c.image_prompt, c.version,
       c.created_at, c.created_by_name, c.updated_at, c.updated_by_name,
       a.variants AS thumb_variants, a.alt_text AS thumb_alt,
       EXISTS (SELECT 1 FROM content.campaign_emails e WHERE e.campaign_id = c.id AND e.state = 'scheduled')::boolean AS has_scheduled,
       -- The discount (15h): its code and whether a shopper can use it now; emails carry it only then.
       c.discount_id, d.code AS discount_code, d.active AS discount_active, d.starts_at AS discount_starts_at, d.ends_at AS discount_ends_at
  FROM content.campaigns c
  LEFT JOIN catalog.media_assets a ON a.id = c.thumb_asset_id AND a.deleted_at IS NULL
  LEFT JOIN catalog.discount_codes d ON d.id = c.discount_id
 WHERE c.id = $1 AND c.deleted_at IS NULL;

-- name: LockCampaigns :exec
-- Serialises the campaign codes, so two campaigns never take the same one at once.
SELECT pg_advisory_xact_lock(hashtext('content.campaigns'));

-- name: LockCampaign :one
SELECT id, title, offer, code, starts_on, ends_on, thumb_asset_id, image_prompt, version, deleted_at, discount_id
  FROM content.campaigns WHERE id = $1 FOR UPDATE;

-- name: CampaignCodeTaken :one
-- Whether a live campaign other than this one has the code.
SELECT EXISTS (SELECT 1 FROM content.campaigns
                WHERE code = sqlc.arg(code) AND deleted_at IS NULL AND id IS DISTINCT FROM sqlc.narg(id)::uuid)::boolean;

-- name: InsertCampaign :one
INSERT INTO content.campaigns (title, offer, code, starts_on, ends_on, thumb_asset_id, discount_id, created_by_name, updated_by_name)
VALUES (sqlc.arg(title), sqlc.arg(offer), sqlc.arg(code), sqlc.narg(starts_on), sqlc.narg(ends_on), sqlc.narg(thumb_asset_id),
        sqlc.narg(discount_id), sqlc.arg(by_name), sqlc.arg(by_name))
RETURNING id;

-- name: UpdateCampaign :exec
UPDATE content.campaigns
   SET title = sqlc.arg(title), offer = sqlc.arg(offer), code = sqlc.arg(code), starts_on = sqlc.narg(starts_on),
       ends_on = sqlc.narg(ends_on), thumb_asset_id = sqlc.narg(thumb_asset_id), discount_id = sqlc.narg(discount_id), version = version + 1,
       updated_by_name = sqlc.arg(by_name)
 WHERE id = sqlc.arg(id);

-- name: DiscountForCampaign :one
-- A redeem code a campaign may name: its code, whether it is switched off or has ended, and whether it is a batch
-- offer (its own text is never a code a shopper can type) or kept for one shopper. FOR SHARE holds a switch off until the campaign is saved.
SELECT code, (NOT active)::boolean AS off, (ends_at IS NOT NULL AND ends_at <= now())::boolean AS ended,
       (batch_size IS NOT NULL)::boolean AS batch, (for_customer_id IS NOT NULL)::boolean AS for_one
  FROM catalog.discount_codes WHERE id = $1 FOR SHARE;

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

-- Import people (15c): content.campaign_people. A NORAVÉ person is a link to commerce.customers and shows their details
-- as the store has them now; a forgotten (anonymised or deleted) shopper drops out of every count and list.

-- name: CampaignPeopleGroups :many
-- Who is on a campaign, by where they came from: how many, with an email, with a number only, NORAVÉ people.
SELECT p.source, p.source_ref, max(p.source_label)::text AS source_label, count(*)::int AS people,
       count(*) FILTER (WHERE COALESCE(c.email::text, p.email::text) IS NOT NULL)::int AS with_email,
       count(*) FILTER (WHERE COALESCE(c.email::text, p.email::text) IS NULL)::int AS phone_only,
       count(*) FILTER (WHERE p.customer_id IS NOT NULL)::int AS norave_people,
       max(p.added_at)::timestamptz AS last_added_at
  FROM content.campaign_people p
  LEFT JOIN commerce.customers c ON c.id = p.customer_id AND c.anonymised_at IS NULL
 WHERE p.campaign_id = $1 AND (p.customer_id IS NULL OR c.id IS NOT NULL)
 GROUP BY p.source, p.source_ref
 ORDER BY max(p.added_at) DESC;

-- name: CampaignPeopleList :many
-- One page of a campaign's people with their details, newest first. q matches a name, an email or a number.
SELECT p.id::text AS id, (p.customer_id IS NOT NULL)::boolean AS is_person, COALESCE(p.customer_id::text, '')::text AS customer_id,
       COALESCE(c.full_name, p.full_name, '')::text AS full_name, COALESCE(c.email::text, p.email::text, '')::text AS email,
       COALESCE(c.phone, p.phone, '')::text AS phone, p.source, p.source_label, p.added_at,
       count(*) OVER ()::bigint AS total_rows
  FROM content.campaign_people p
  LEFT JOIN commerce.customers c ON c.id = p.customer_id AND c.anonymised_at IS NULL
 WHERE p.campaign_id = sqlc.arg(campaign_id) AND (p.customer_id IS NULL OR c.id IS NOT NULL)
   AND (sqlc.narg(q)::text IS NULL
        OR COALESCE(c.email::text, p.email::text) ILIKE '%' || sqlc.narg(q)::text || '%'
        OR COALESCE(c.full_name, p.full_name) ILIKE '%' || sqlc.narg(q)::text || '%'
        OR (sqlc.narg(digits)::text IS NOT NULL AND COALESCE(c.phone, p.phone) LIKE '%' || sqlc.narg(digits)::text || '%'))
 ORDER BY p.added_at DESC, p.id
 LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: CampaignPeopleCount :one
-- Everyone on a campaign, forgotten shoppers left out (the cap on how many a campaign holds).
SELECT count(*)::int FROM content.campaign_people p
  LEFT JOIN commerce.customers c ON c.id = p.customer_id AND c.anonymised_at IS NULL
 WHERE p.campaign_id = $1 AND (p.customer_id IS NULL OR c.id IS NOT NULL);

-- name: CampaignPeopleKeys :many
-- The emails, numbers and NORAVÉ links already on a campaign, for the preview's "already here".
SELECT COALESCE(p.customer_id::text, '')::text AS customer_id, COALESCE(lower(p.email::text), '')::text AS email, COALESCE(p.phone, '')::text AS phone
  FROM content.campaign_people p WHERE p.campaign_id = $1;

-- name: CustomersByContact :many
-- The NORAVÉ people with any of these emails or numbers (not forgotten).
SELECT c.id::text AS id, COALESCE(lower(c.email::text), '')::text AS email, COALESCE(c.phone, '')::text AS phone
  FROM commerce.customers c
 WHERE c.anonymised_at IS NULL
   AND (c.email = ANY(sqlc.arg(emails)::public.citext[]) OR c.phone = ANY(sqlc.arg(phones)::text[]));

-- name: CampaignAddPeopleLinks :execrows
-- Adds NORAVÉ people to a campaign by their link. Someone already there (by link, or as a file line with their email or
-- number) is left as they are.
INSERT INTO content.campaign_people (campaign_id, customer_id, source, source_ref, source_label, added_by_name)
SELECT sqlc.arg(campaign_id)::uuid, c.id, sqlc.arg(source), sqlc.arg(source_ref), sqlc.arg(source_label), sqlc.arg(by_name)
  FROM commerce.customers c
 WHERE c.id = ANY(sqlc.arg(ids)::uuid[]) AND c.anonymised_at IS NULL
   AND NOT EXISTS (SELECT 1 FROM content.campaign_people f
                    WHERE f.campaign_id = sqlc.arg(campaign_id)::uuid AND f.customer_id IS NULL
                      AND (f.email = c.email OR f.phone = c.phone))
ON CONFLICT DO NOTHING;

-- name: CampaignAddPeopleRows :execrows
-- Adds people from a file who are not NORAVÉ people: a JSON array of {email, phone, name}.
INSERT INTO content.campaign_people (campaign_id, email, phone, full_name, source, source_ref, source_label, added_by_name)
SELECT sqlc.arg(campaign_id)::uuid, NULLIF(r.email, '')::public.citext, NULLIF(r.phone, ''), NULLIF(r.name, ''),
       'file', sqlc.arg(source_ref), sqlc.arg(source_label), sqlc.arg(by_name)
  FROM jsonb_to_recordset(sqlc.arg(rows)::jsonb) AS r (email text, phone text, name text)
ON CONFLICT DO NOTHING;

-- name: CampaignCopyPeople :execrows
-- Adds another campaign's people to this one, as they are there.
INSERT INTO content.campaign_people (campaign_id, customer_id, email, phone, full_name, source, source_ref, source_label, added_by_name)
SELECT sqlc.arg(campaign_id)::uuid, p.customer_id, p.email, p.phone, p.full_name, 'campaign', sqlc.arg(source_ref), sqlc.arg(source_label), sqlc.arg(by_name)
  FROM content.campaign_people p
 WHERE p.campaign_id = sqlc.arg(from_id)::uuid
   -- A forgotten shopper is never carried to another campaign.
   AND (p.customer_id IS NULL OR EXISTS (SELECT 1 FROM commerce.customers k WHERE k.id = p.customer_id AND k.anonymised_at IS NULL))
   AND (p.customer_id IS NOT NULL OR NOT EXISTS (
        SELECT 1 FROM content.campaign_people x JOIN commerce.customers c ON c.id = x.customer_id
         WHERE x.campaign_id = sqlc.arg(campaign_id)::uuid AND (c.email = p.email OR c.phone = p.phone)))
ON CONFLICT DO NOTHING;

-- name: OfferPeopleIDs :many
-- Everyone who said yes to offers.
SELECT c.id::text FROM commerce.customers c WHERE c.anonymised_at IS NULL AND c.offers_ok ORDER BY c.offers_ok_at NULLS LAST, c.id;

-- name: BuyerIDs :many
-- Everyone with a real paid order that was not cancelled or refunded: on their account, or a guest order with their email.
SELECT c.id::text FROM commerce.customers c
 WHERE c.anonymised_at IS NULL AND EXISTS (
       SELECT 1 FROM commerce.orders o
        WHERE o.paid_at IS NOT NULL AND NOT o.is_test AND o.status NOT IN ('cancelled', 'refunded')
          AND (o.customer_id = c.id OR (o.customer_id IS NULL AND c.email IS NOT NULL AND o.email = c.email)))
 ORDER BY c.created_at, c.id;

-- name: CampaignPeopleSourceCounts :one
-- How many are on the lists that have no list of their own: offers yes and past buyers.
SELECT (SELECT count(*) FROM commerce.customers c WHERE c.anonymised_at IS NULL AND c.offers_ok)::int AS offers,
       (SELECT count(*) FROM commerce.customers c WHERE c.anonymised_at IS NULL AND EXISTS (
          SELECT 1 FROM commerce.orders o
           WHERE o.paid_at IS NOT NULL AND NOT o.is_test AND o.status NOT IN ('cancelled', 'refunded')
             AND (o.customer_id = c.id OR (o.customer_id IS NULL AND c.email IS NOT NULL AND o.email = c.email))))::int AS buyers;

-- name: CampaignsWithPeople :many
-- Other campaigns that have people, for "another campaign's people".
SELECT c.id::text AS id, c.title, count(*)::int AS people
  FROM content.campaigns c JOIN content.campaign_people p ON p.campaign_id = c.id
  LEFT JOIN commerce.customers k ON k.id = p.customer_id AND k.anonymised_at IS NULL
 WHERE c.deleted_at IS NULL AND c.id <> $1 AND (p.customer_id IS NULL OR k.id IS NOT NULL)
 GROUP BY c.id, c.title
 ORDER BY max(c.created_at) DESC
 LIMIT 50;

-- name: CampaignRemovePeopleGroup :execrows
DELETE FROM content.campaign_people WHERE campaign_id = $1 AND source = $2 AND source_ref = $3;

-- name: CampaignRemovePerson :execrows
DELETE FROM content.campaign_people WHERE campaign_id = $1 AND id = $2;

-- name: CampaignRemoveAllPeople :exec
DELETE FROM content.campaign_people WHERE campaign_id = $1;

-- name: RemoveCustomerFromCampaigns :exec
-- A person removed from People leaves every campaign too.
DELETE FROM content.campaign_people WHERE customer_id = $1;

-- name: MoveCustomerCampaigns :exec
-- A merged person's campaign links move to the account kept, unless that account is on the campaign already.
UPDATE content.campaign_people p SET customer_id = sqlc.arg(into_id)::uuid
 WHERE p.customer_id = sqlc.arg(from_id)::uuid
   AND NOT EXISTS (SELECT 1 FROM content.campaign_people x WHERE x.campaign_id = p.campaign_id AND x.customer_id = sqlc.arg(into_id)::uuid);

-- People from a file who now shop with NORAVÉ become a link to them, so forgetting them on the store reaches them here
-- too. A campaign id narrows it to one campaign; none means every campaign (the daily job). Run in order: drop, link
-- by email, drop, link by number. Each step leaves at most one row a shopper on a campaign.

-- name: DropKnownDuplicates :execrows
-- File rows whose email or number belongs to a shopper already linked on that campaign.
DELETE FROM content.campaign_people p USING commerce.customers c
 WHERE p.customer_id IS NULL AND c.anonymised_at IS NULL AND (c.email = p.email OR c.phone = p.phone)
   AND (sqlc.narg(campaign_id)::uuid IS NULL OR p.campaign_id = sqlc.narg(campaign_id)::uuid)
   AND EXISTS (SELECT 1 FROM content.campaign_people x WHERE x.campaign_id = p.campaign_id AND x.customer_id = c.id);

-- name: LinkKnownByEmail :execrows
UPDATE content.campaign_people p SET customer_id = c.id, email = NULL, phone = NULL, full_name = NULL
  FROM commerce.customers c
 WHERE p.customer_id IS NULL AND p.email IS NOT NULL AND c.email = p.email AND c.anonymised_at IS NULL
   AND (sqlc.narg(campaign_id)::uuid IS NULL OR p.campaign_id = sqlc.narg(campaign_id)::uuid)
   AND NOT EXISTS (SELECT 1 FROM content.campaign_people x WHERE x.campaign_id = p.campaign_id AND x.customer_id = c.id);

-- name: LinkKnownByPhone :execrows
UPDATE content.campaign_people p SET customer_id = c.id, email = NULL, phone = NULL, full_name = NULL
  FROM commerce.customers c
 WHERE p.customer_id IS NULL AND p.phone IS NOT NULL AND c.phone = p.phone AND c.anonymised_at IS NULL
   AND (sqlc.narg(campaign_id)::uuid IS NULL OR p.campaign_id = sqlc.narg(campaign_id)::uuid)
   AND NOT EXISTS (SELECT 1 FROM content.campaign_people x WHERE x.campaign_id = p.campaign_id AND x.customer_id = c.id);
