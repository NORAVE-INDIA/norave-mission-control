-- Share links (Phase 17, step 17a).

-- name: ListShareLinks :many
-- Every link, those on first, newest first, with the collection's name when it shares one.
SELECT s.*, COALESCE(c.name, '')::text AS collection_name
FROM catalog.share_links s
LEFT JOIN catalog.collections c ON c.id = s.collection_id
ORDER BY s.active DESC, s.created_at DESC;

-- name: GetShareLink :one
SELECT s.*, COALESCE(c.name, '')::text AS collection_name
FROM catalog.share_links s
LEFT JOIN catalog.collections c ON c.id = s.collection_id
WHERE s.id = sqlc.arg(id)::uuid;

-- name: LockShareLink :one
SELECT * FROM catalog.share_links WHERE id = sqlc.arg(id)::uuid FOR UPDATE;

-- name: ShareCollectionExists :one
-- Only a collection live on the store can be shared: a draft would show the visitor nothing.
SELECT EXISTS (SELECT 1 FROM catalog.collections WHERE id = sqlc.arg(id)::uuid AND status = 'active' AND deleted_at IS NULL)::bool AS found;

-- name: CreateShareLink :one
INSERT INTO catalog.share_links (name, kind, collection_id, key, key_hash, gate, ends_at, created_by_name, updated_by_name)
VALUES (sqlc.arg(name), sqlc.arg(kind), sqlc.narg(collection_id)::uuid, sqlc.arg(key), sqlc.arg(key_hash), sqlc.arg(gate),
        sqlc.narg(ends_at), sqlc.arg(by_name), sqlc.arg(by_name))
RETURNING id;

-- name: UpdateShareLink :execrows
-- Saved over the version the person saw. What it shares and its key never change: a new link is made for that.
UPDATE catalog.share_links
SET name = sqlc.arg(name), gate = sqlc.arg(gate), ends_at = sqlc.narg(ends_at), updated_by_name = sqlc.arg(by_name),
    updated_at = now(), version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version);

-- name: SetShareLinkActive :exec
UPDATE catalog.share_links SET active = sqlc.arg(active), updated_by_name = sqlc.arg(by_name), updated_at = now(), version = version + 1
WHERE id = sqlc.arg(id)::uuid;

-- name: ListShareOpenings :many
-- Who opened a link (Phase 17, step 17c), newest first, from the store's openings: the checked email (none without a
-- gate), when, time on the page and the looks seen. The last 200; the store keeps a year.
SELECT v.id::text AS id, COALESCE(v.email::text, '')::text AS email, v.opened_at::timestamptz AS opened_at,
       v.last_seen_at::timestamptz AS last_seen_at, v.seconds::int AS seconds, v.looks::text[] AS looks
FROM commerce.share_views v
WHERE v.link_id = sqlc.arg(link_id)::uuid
ORDER BY v.opened_at DESC
LIMIT 200;
