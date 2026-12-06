-- The team board (Phase 12, step 12e).

-- name: BoardCards :many
-- Every card, To do and Doing in full and Done newest first; the screen folds Done older than 30 days.
-- shortcut: at most 1000 cards; a few partners make a few dozen a month, page Done when that passes.
SELECT c.id::text AS id, c.title, c.note, c.lane, COALESCE(c.for_staff_id::text, '')::text AS for_id,
       COALESCE(f.full_name, '')::text AS for_name, c.due_on, c.link, c.version, COALESCE(c.created_by::text, '')::text AS created_by,
       c.created_by_name, c.created_at, c.updated_by_name, c.updated_at, c.moved_at
FROM admin.board_cards c
LEFT JOIN admin.staff_users f ON f.id = c.for_staff_id
ORDER BY CASE c.lane WHEN 'todo' THEN 0 WHEN 'doing' THEN 1 ELSE 2 END, c.moved_at DESC
LIMIT 1000;

-- name: LockBoardCard :one
SELECT c.id::text AS id, c.title, c.note, c.lane, COALESCE(c.for_staff_id::text, '')::text AS for_id, c.due_on, c.link, c.version,
       COALESCE(c.created_by::text, '')::text AS created_by, COALESCE(f.full_name, '')::text AS for_name
FROM admin.board_cards c
LEFT JOIN admin.staff_users f ON f.id = c.for_staff_id
WHERE c.id = sqlc.arg(id)::uuid
FOR UPDATE OF c;

-- name: InsertBoardCard :one
INSERT INTO admin.board_cards (title, note, lane, for_staff_id, assigned_at, assigned_by, due_on, link, created_by, created_by_name, updated_by_name)
VALUES (sqlc.arg(title), sqlc.arg(note), sqlc.arg(lane), sqlc.narg(for_staff_id)::uuid,
        CASE WHEN sqlc.narg(for_staff_id)::uuid IS NULL THEN NULL ELSE now() END, sqlc.narg(by_id)::uuid,
        sqlc.narg(due_on)::date, sqlc.arg(link), sqlc.narg(by_id)::uuid, sqlc.arg(by_name)::text, sqlc.arg(by_name)::text)
RETURNING id::text;

-- name: UpdateBoardCard :execrows
-- Saves over the version read. Giving it to someone new starts their dot again.
UPDATE admin.board_cards
SET title = sqlc.arg(title), note = sqlc.arg(note), due_on = sqlc.narg(due_on)::date, link = sqlc.arg(link),
    assigned_at = CASE WHEN sqlc.narg(for_staff_id)::uuid IS NULL THEN NULL
                       WHEN for_staff_id IS DISTINCT FROM sqlc.narg(for_staff_id)::uuid THEN now() ELSE assigned_at END,
    assigned_by = CASE WHEN for_staff_id IS DISTINCT FROM sqlc.narg(for_staff_id)::uuid THEN sqlc.narg(by_id)::uuid ELSE assigned_by END,
    for_staff_id = sqlc.narg(for_staff_id)::uuid,
    updated_by_name = sqlc.arg(by_name)::text, updated_at = now(), version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)::int;

-- name: MoveBoardCard :execrows
UPDATE admin.board_cards
SET lane = sqlc.arg(lane), moved_at = now(), updated_by_name = sqlc.arg(by_name)::text, updated_at = now(), version = version + 1
WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)::int;

-- name: DeleteBoardCard :execrows
DELETE FROM admin.board_cards WHERE id = sqlc.arg(id)::uuid AND version = sqlc.arg(version)::int;

-- name: BoardPeople :many
-- Who a card can be for: everyone signed up and not switched off.
SELECT s.id::text AS id, s.full_name, s.role FROM admin.staff_users s WHERE s.status = 'active' ORDER BY lower(s.full_name) LIMIT 200;

-- name: BoardPersonActive :one
SELECT s.full_name FROM admin.staff_users s WHERE s.id = sqlc.arg(id)::uuid AND s.status = 'active';
