-- name: InsertJobRun :exec
INSERT INTO admin.job_runs (job, started_at, ms, outcome, reason)
VALUES (sqlc.arg(job), sqlc.arg(started_at), sqlc.arg(ms), sqlc.arg(outcome), sqlc.arg(reason));

-- name: PurgeJobRuns :execrows
DELETE FROM admin.job_runs WHERE started_at < sqlc.arg(before)::timestamptz;

-- name: JobRunsLast :many
-- Each named job's last run, with how many of its runs failed since day_ago: one index probe per job.
SELECT j.job::text AS job, l.started_at, l.ms, l.outcome, l.reason,
  (SELECT count(*) FROM admin.job_runs f
   WHERE f.job = j.job AND f.outcome = 'failed' AND f.started_at >= sqlc.arg(day_ago)::timestamptz)::int AS failed_day
FROM unnest(sqlc.arg(jobs)::text[]) AS j(job)
CROSS JOIN LATERAL (SELECT r.started_at, r.ms, r.outcome, r.reason FROM admin.job_runs r
                    WHERE r.job = j.job ORDER BY r.started_at DESC LIMIT 1) l;

-- name: LastJobRun :one
-- When a job last ran (the tick's is the heartbeat).
SELECT started_at FROM admin.job_runs WHERE job = sqlc.arg(job) ORDER BY started_at DESC LIMIT 1;

-- name: NewsJobsFailed :many
-- Jobs that failed, one item per job per IST day. loud picks the jobs in jobs (true) or the others (false); the tick
-- itself is never news, as the jobs it ran say what failed. One item per day: a second failure the same day, once
-- the first was seen, shows on the card's count, not as a new dot.
SELECT g.item_key::text AS item_key, g.job AS row_id, g.job, g.at::timestamptz AS at, g.times::int AS times
FROM (
  SELECT replace(r.job, '_', '-') || '-' || to_char(r.started_at AT TIME ZONE 'Asia/Kolkata', 'YYYYMMDD') AS item_key,
    r.job, min(r.started_at) AS at, count(*) AS times
  FROM admin.job_runs r
  WHERE r.outcome = 'failed' AND r.started_at >= sqlc.arg(since)::timestamptz AND r.job <> 'tick'
    AND (r.job = ANY(sqlc.arg(jobs)::text[])) = sqlc.arg(loud)::bool
  GROUP BY 1, 2
) g
WHERE NOT EXISTS (SELECT 1 FROM admin.news_seen s
                  WHERE s.staff_id = sqlc.arg(staff_id)::uuid AND s.kind = sqlc.arg(kind)::text AND s.item_key = g.item_key)
ORDER BY g.at DESC
LIMIT 100;
