-- Backups on System (Phase 14d, owner's choice 7 Dec 2026). The database backup runs on GitHub with the read only
-- login backup_reader, so it could not say whether it worked: three nightly backups failed silently 27 to 29 Nov. This
-- function lets that login add one row for its own run to the job runs log, and nothing else: the job is always
-- "backup", the time must be today's, and it can neither read the log nor touch any other job's rows. System shows
-- the run on its Jobs card; a failed run is the loud "A job failed", and none for four days is worked out on read.
-- Plan: norave-workspace/08-strategy/tech/PHASE-14-HARDENING-PLAN.md.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION admin.note_backup(p_kind text, p_started_at timestamptz, p_ms integer, p_done boolean)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
  IF p_kind IS NULL OR p_kind NOT IN ('nightly', 'weekly') THEN
    RAISE EXCEPTION 'note_backup: kind must be nightly or weekly';
  END IF;
  -- A run is noted as it ends, so it started in the last few hours: no back dating, no rows for the future.
  IF p_started_at IS NULL OR p_started_at > now() + interval '5 minutes' OR p_started_at < now() - interval '6 hours' THEN
    RAISE EXCEPTION 'note_backup: the start must be within the last six hours';
  END IF;
  IF p_ms IS NULL OR p_ms < 0 OR p_ms > 6 * 3600 * 1000 THEN
    RAISE EXCEPTION 'note_backup: the time taken is out of range';
  END IF;
  INSERT INTO admin.job_runs (job, started_at, ms, outcome, reason)
  VALUES ('backup', p_started_at, p_ms, CASE WHEN p_done THEN 'done' ELSE 'failed' END,
          CASE WHEN p_done THEN '' ELSE 'The ' || p_kind || ' backup did not finish. Its run on GitHub says why.' END);
END;
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION admin.note_backup(text, timestamptz, integer, boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION admin.note_backup(text, timestamptz, integer, boolean) TO backup_reader;

-- +goose Down
DROP FUNCTION admin.note_backup(text, timestamptz, integer, boolean);
