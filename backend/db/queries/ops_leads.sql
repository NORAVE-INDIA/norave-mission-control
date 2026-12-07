-- Leads: shops and makers for sourcing (S16g, brought forward).

-- name: ListLeads :many
-- Newest first. q matches the name, category, address or city; status and kind filter when given.
SELECT id, kind, name, category, phone, website, address, city, maps_url, place_id, rating, reviews, source, status, notes,
       next_follow_up, created_by_name, created_at, updated_at,
       count(*) OVER ()::bigint AS total
FROM ops.leads
WHERE (sqlc.arg(status)::text = '' OR status = sqlc.arg(status)::text)
  AND (sqlc.arg(kind)::text = '' OR kind = sqlc.arg(kind)::text)
  AND (sqlc.arg(q)::text = '' OR (name || ' ' || COALESCE(category, '') || ' ' || COALESCE(address, '') || ' ' || COALESCE(city, '')) ILIKE '%' || sqlc.arg(q)::text || '%')
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(page_offset);

-- name: GetLead :one
SELECT id, kind, name, category, phone, website, address, city, maps_url, place_id, rating, reviews, source, status, notes,
       next_follow_up, created_by_name, created_at, updated_at
FROM ops.leads WHERE id = $1;

-- name: InsertLead :one
-- A place already saved (same Google place id) is skipped and answers no row.
INSERT INTO ops.leads (kind, name, category, phone, website, address, city, maps_url, place_id, rating, reviews, source, created_by, created_by_name)
VALUES (sqlc.arg(kind), sqlc.arg(name), sqlc.narg(category), sqlc.narg(phone), sqlc.narg(website), sqlc.narg(address), sqlc.narg(city),
        sqlc.narg(maps_url), sqlc.narg(place_id), sqlc.narg(rating), sqlc.narg(reviews), sqlc.arg(source), sqlc.narg(created_by), sqlc.arg(created_by_name))
ON CONFLICT (place_id) WHERE place_id IS NOT NULL DO NOTHING
RETURNING id;

-- name: LeadIDsByPlaceIDs :many
SELECT id, place_id FROM ops.leads WHERE place_id = ANY(sqlc.arg(place_ids)::text[]);

-- name: LeadByPhoneDigits :one
SELECT id, name FROM ops.leads WHERE phone_digits = sqlc.arg(digits)::text LIMIT 1;

-- name: UpdateLead :execrows
-- add_note, when given, is added under the notes as they are in the row, so two notes saved at once both stay; no row
-- changes when that would pass the notes' limit.
UPDATE ops.leads SET kind = sqlc.arg(kind), status = sqlc.arg(status), next_follow_up = sqlc.narg(next_follow_up)::date,
  notes = CASE WHEN sqlc.arg(add_note)::text = '' THEN sqlc.arg(notes)::text ELSE btrim(notes || E'\n' || sqlc.arg(add_note)::text) END
WHERE id = sqlc.arg(id) AND (sqlc.arg(add_note)::text = '' OR length(btrim(notes || E'\n' || sqlc.arg(add_note)::text)) <= 2000);

-- name: DeleteLead :exec
DELETE FROM ops.leads WHERE id = $1;

-- name: ExportLeads :many
-- Every lead, for the CSV that goes on the phone before a trip.
SELECT kind, name, category, phone, website, address, city, maps_url, rating, reviews, source, status, notes, next_follow_up, created_at
FROM ops.leads ORDER BY status, city, name;

-- name: CountLeadsByStatus :many
SELECT status, count(*)::bigint AS n FROM ops.leads GROUP BY status;
