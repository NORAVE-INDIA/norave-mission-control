package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

func init() { jobs["job_runs_purge"] = jobRunsPurgeJob }

// recorder writes one job run to admin.job_runs (Phase 13a1).
type recorder func(job string, start time.Time, took time.Duration, err error)

// recordRun is the worker's recorder, set by main once the database is open; until then runs are not recorded.
var recordRun recorder = func(string, time.Time, time.Duration, error) {}

// reasonMax is how much of an error a run keeps.
const reasonMax = 300

// outcomeOf turns a job's error into its recorded outcome and reason, scrubbed of secrets as the logs are.
func outcomeOf(err error) (outcome, reason string) {
	switch {
	case err == nil:
		return "done", ""
	case errors.Is(err, errHeld):
		outcome = "done"
	case errors.Is(err, errNotSetUp):
		outcome = "skipped"
	default:
		outcome = "failed"
	}
	// Postgres refuses a NUL or broken UTF-8, which would lose the very failure we want to see.
	reason = logging.Scrub(strings.ToValidUTF8(strings.ReplaceAll(err.Error(), "\x00", ""), "?"))
	if utf8.RuneCountInString(reason) > reasonMax {
		reason = string([]rune(reason)[:reasonMax-1]) + "…"
	}
	return outcome, reason
}

// openRecorder opens a small pool for recording runs. Without a database it records nothing; a failed write is
// logged and never stops a job.
func openRecorder() (recorder, func()) {
	none := func() {}
	cfg, err := config.LoadForJobs(os.Getenv)
	if err != nil {
		slog.Warn("Job runs will not be recorded, the settings did not load", "error", err)
		return recordRun, none
	}
	if cfg.DatabaseURL == "" {
		return recordRun, none
	}
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-job-runs")
	if err != nil {
		slog.Warn("Job runs will not be recorded, the database did not open", "error", err)
		return recordRun, none
	}
	return poolRecorder(pool), pool.Close
}

func poolRecorder(pool *pgxpool.Pool) recorder {
	q := dbq.New(pool)
	return func(job string, start time.Time, took time.Duration, err error) {
		outcome, reason := outcomeOf(err)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ms := int32(min(took.Milliseconds(), 1<<31-1)) //nolint:gosec // capped at MaxInt32 just here
		if werr := q.InsertJobRun(ctx, dbq.InsertJobRunParams{Job: job, StartedAt: start, Ms: ms, Outcome: outcome, Reason: reason}); werr != nil {
			slog.Warn("A job run was not recorded", "job_name", job, "error", werr)
		}
	}
}

// jobRunsKeep is how long job runs are kept.
const jobRunsKeep = 60 * 24 * time.Hour

// jobRunsPurgeJob removes job runs older than 60 days.
func jobRunsPurgeJob(ctx context.Context) error {
	_, pool, _, err := publishJobSetup("job-runs-purge", false)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	n, err := dbq.New(pool).PurgeJobRuns(ctx, time.Now().Add(-jobRunsKeep))
	if n > 0 {
		slog.InfoContext(ctx, "Old job runs removed", "removed", n)
	}
	return err
}
