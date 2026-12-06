-- Job runs (Phase 13, step 13a1, 6 Dec 2026): every run of a worker job, the scheduled tick's jobs and single runs
-- alike, so System shows each job's last run and failures, and a scheduler that stopped is noticed. The tick records
-- itself too (job 'tick'), as the heartbeat. Kept 60 days by the daily purge.
-- Plan: norave-workspace/08-strategy/tech/PHASE-13-MONEY-PLAN.md, 13a1.

-- +goose Up
CREATE TABLE admin.job_runs (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  job         text NOT NULL CHECK (job ~ '^[a-z0-9_]{1,60}$'),
  started_at  timestamptz NOT NULL,
  ms          integer NOT NULL CHECK (ms >= 0),
  outcome     text NOT NULL CHECK (outcome IN ('done', 'failed', 'skipped')),
  -- Why it failed or was skipped, cut to 300 letters and scrubbed of secrets as the logs are.
  reason      text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 300)
);
CREATE INDEX job_runs_job_idx ON admin.job_runs (job, started_at DESC);
CREATE INDEX job_runs_failed_idx ON admin.job_runs (started_at) WHERE outcome = 'failed';

-- +goose Down
DROP TABLE admin.job_runs;
