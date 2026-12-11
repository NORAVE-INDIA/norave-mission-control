-- name: GetVisitingCardDefaults :one
SELECT payload, version FROM content.visiting_card_defaults WHERE singleton = true;

-- name: LockVisitingCardDefaults :one
SELECT payload, version FROM content.visiting_card_defaults WHERE singleton = true FOR UPDATE;

-- name: SaveVisitingCardDefaults :one
UPDATE content.visiting_card_defaults SET payload = $1, version = version + 1
WHERE singleton = true RETURNING version;
