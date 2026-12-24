-- name: GoogleSearchSync :one
SELECT COALESCE(to_char(through, 'YYYY-MM-DD'), '')::text AS through, last_ok_at, last_try_at, last_problem,
  COALESCE((SELECT to_char(min(day), 'YYYY-MM-DD') FROM ops.google_search_days), '')::text AS since
FROM ops.google_search_sync WHERE id = 1;

-- name: GoogleSearchWorked :exec
UPDATE ops.google_search_sync SET through = sqlc.arg(through)::text::date, last_ok_at = sqlc.arg(at), last_try_at = sqlc.arg(at), last_problem = ''
WHERE id = 1;

-- name: GoogleSearchFailed :exec
UPDATE ops.google_search_sync SET last_try_at = sqlc.arg(at), last_problem = sqlc.arg(problem)::text WHERE id = 1;

-- name: GoogleSearchClearDays :exec
DELETE FROM ops.google_search_days WHERE day >= sqlc.arg(since)::text::date;

-- name: GoogleSearchClearRows :exec
DELETE FROM ops.google_search_rows WHERE day >= sqlc.arg(since)::text::date;

-- name: GoogleSearchAddDay :exec
INSERT INTO ops.google_search_days (day, clicks, shown, place, ai_shown)
VALUES (sqlc.arg(day)::text::date, sqlc.arg(clicks), sqlc.arg(shown), sqlc.arg(place), sqlc.narg(ai_shown))
ON CONFLICT (day) DO NOTHING;

-- name: GoogleSearchAddRows :exec
-- Many rows in one call. Two reads at the same moment bring the same final numbers, so a row already there stays.
INSERT INTO ops.google_search_rows (day, kind, key, clicks, shown, place)
SELECT unnest(sqlc.arg(days)::text[])::date, sqlc.arg(kind)::text, unnest(sqlc.arg(keys)::text[]),
  unnest(sqlc.arg(clicks)::int[]), unnest(sqlc.arg(shown)::int[]), unnest(sqlc.arg(places)::float8[])
ON CONFLICT (day, kind, key) DO NOTHING;

-- name: GoogleSearchDays :many
SELECT to_char(day, 'YYYY-MM-DD')::text AS day, clicks, shown, place, ai_shown
FROM ops.google_search_days
WHERE day BETWEEN sqlc.arg(since)::text::date AND sqlc.arg(until)::text::date
ORDER BY day;

-- name: GoogleSearchTop :many
-- The searches or pages of a range, most shown first. The average place counts each day by how often it was shown.
SELECT key, sum(clicks)::bigint AS clicks, sum(shown)::bigint AS shown,
  (sum(place * shown) / GREATEST(sum(shown), 1))::float8 AS place
FROM ops.google_search_rows
WHERE kind = sqlc.arg(kind)::text AND day BETWEEN sqlc.arg(since)::text::date AND sqlc.arg(until)::text::date
GROUP BY key ORDER BY shown DESC, clicks DESC, key LIMIT sqlc.arg(size)::int;

-- name: GoogleSearchByName :one
-- Times shown for searches with the brand's name in them, and for the rest that Google names.
SELECT COALESCE(sum(shown) FILTER (WHERE key ILIKE '%norav%'), 0)::bigint AS by_name,
  COALESCE(sum(shown) FILTER (WHERE key NOT ILIKE '%norav%'), 0)::bigint AS by_need
FROM ops.google_search_rows
WHERE kind = 'search' AND day BETWEEN sqlc.arg(since)::text::date AND sqlc.arg(until)::text::date;
