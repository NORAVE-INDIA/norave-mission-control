-- The campaign calendar (Phase 15, step 15e): a month of campaigns and emails, and each member's private calendar
-- link. Plan: norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md 10.10.

-- name: CalendarCampaigns :many
-- Campaigns with days that touch the span from first_day to last_day (a campaign with no last day touches only its
-- first), earliest first.
SELECT c.id, c.title, c.code, c.starts_on, c.ends_on, c.updated_at,
       EXISTS (SELECT 1 FROM content.campaign_emails e WHERE e.campaign_id = c.id AND e.state = 'scheduled')::boolean AS has_scheduled
  FROM content.campaigns c
 WHERE c.deleted_at IS NULL AND c.starts_on IS NOT NULL
   AND c.starts_on <= sqlc.arg(last_day)::date
   AND COALESCE(c.ends_on, c.starts_on) >= sqlc.arg(first_day)::date
 ORDER BY c.starts_on, c.title, c.id
 LIMIT 2000;

-- name: CalendarEmails :many
-- Emails that wait for, went at or were set for a time in the span, earliest first.
SELECT e.id, e.campaign_id, c.title AS campaign_title, e.subject, e.state, e.send_at::timestamptz AS send_at, e.updated_at
  FROM content.campaign_emails e
  JOIN content.campaigns c ON c.id = e.campaign_id AND c.deleted_at IS NULL
 WHERE e.state <> 'draft' AND e.send_at >= sqlc.arg(from_at)::timestamptz AND e.send_at < sqlc.arg(to_at)::timestamptz
 ORDER BY e.send_at, e.id
 LIMIT 2000;

-- name: CalendarFeedOf :one
SELECT created_at, read_at FROM admin.calendar_feeds WHERE staff_id = $1;

-- name: SaveCalendarFeed :one
-- A new secret for the member, replacing the old one, which stops at once.
INSERT INTO admin.calendar_feeds (staff_id, token_hash) VALUES (sqlc.arg(staff_id), sqlc.arg(token_hash))
ON CONFLICT (staff_id) DO UPDATE SET token_hash = EXCLUDED.token_hash, created_at = now(), read_at = NULL
RETURNING created_at;

-- name: DeleteCalendarFeed :execrows
DELETE FROM admin.calendar_feeds WHERE staff_id = $1;

-- name: CalendarFeedByHash :one
-- The member behind a calendar link, as they are now.
SELECT f.staff_id, s.role, s.status, f.read_at
  FROM admin.calendar_feeds f
  JOIN admin.staff_users s ON s.id = f.staff_id
 WHERE f.token_hash = $1;

-- name: NoteCalendarFeedRead :exec
-- A calendar read the link; kept at most once an hour.
UPDATE admin.calendar_feeds SET read_at = now()
 WHERE staff_id = $1 AND (read_at IS NULL OR read_at < now() - interval '1 hour');
