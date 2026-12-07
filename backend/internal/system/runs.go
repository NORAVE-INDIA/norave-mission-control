package system

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// JobRow is one job on System's Jobs card.
type JobRow struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Every Every  `json:"every"`
	// Last run: nil when it never ran here. Outcome is done, failed or skipped.
	LastAt      *time.Time `json:"last_at"`
	LastMS      int32      `json:"last_ms"`
	LastOutcome string     `json:"last_outcome"`
	// Why the last run failed or was skipped; only for owners and admins (it can name inner parts).
	LastReason string     `json:"last_reason"`
	FailedDay  int32      `json:"failed_day"`
	NextAt     *time.Time `json:"next_at"`
}

// JobsReport is the Jobs card: every job, and whether the scheduler is running.
type JobsReport struct {
	Jobs []JobRow `json:"jobs"`
	// Scheduled is true where a scheduler starts the tick (staging and production); locally jobs run only by hand.
	Scheduled  bool       `json:"scheduled"`
	LastTickAt *time.Time `json:"last_tick_at"`
	// StoppedSince is the last tick when none has come for over an hour where a scheduler is expected.
	StoppedSince *time.Time `json:"stopped_since"`
}

// Runs reads the job runs for System (Phase 13a1).
type Runs struct {
	q         *dbq.Queries
	scheduled bool
	now       func() time.Time
	media     bool
	backups   bool
}

// WithMedia says file storage is set up in the server's settings, for the Services card (13a2).
func (r *Runs) WithMedia(on bool) *Runs { r.media = on; return r }

// WithBackups says the database backup runs against this database (production only), for the backup's next run (14d).
func (r *Runs) WithBackups(on bool) *Runs { r.backups = on; return r }

// NewRuns answers the Jobs card. scheduled is true where a scheduler starts the tick (staging and production).
func NewRuns(d dbq.DBTX, scheduled bool, now func() time.Time) *Runs {
	if now == nil {
		now = time.Now
	}
	return &Runs{q: dbq.New(d), scheduled: scheduled, now: now}
}

// Stopped is when the scheduler stopped (the last tick), or zero while it runs, before its first tick, or where no
// scheduler is expected.
//
// shortcut: an environment whose scheduler never ticked at all is not caught (no tick to count from); staging and
// production already tick, so this only matters for a new environment. A tick run by hand also counts as one.
// shortcut: the tick's heartbeat row is written when the tick ends, so ticks killed at Cloud Run's 600s limit
// several times in a row would read as stopped; record a start row too if that ever happens.
func Stopped(scheduled bool, lastTick, now time.Time) time.Time {
	if !scheduled || lastTick.IsZero() || now.Sub(lastTick) <= StoppedAfter {
		return time.Time{}
	}
	return lastTick
}

// LastTick is when the tick last ran, zero when never.
func LastTick(ctx context.Context, q *dbq.Queries) (time.Time, error) {
	t, err := q.LastJobRun(ctx, TickJob)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	return t, err
}

// LastBackup is when the database backup last ran, zero when never (14d).
func LastBackup(ctx context.Context, q *dbq.Queries) (time.Time, error) {
	t, err := q.LastJobRun(ctx, BackupJob)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	return t, err
}

// Report is every listed job with its last run and next run, for anyone who may open System.
func (r *Runs) Report(ctx context.Context, p *auth.Principal) (JobsReport, error) {
	if p == nil || !p.May(auth.PermSystemView) {
		return JobsReport{}, &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Your role does not allow this."}
	}
	now := r.now()
	rows, err := r.q.JobRunsLast(ctx, dbq.JobRunsLastParams{DayAgo: now.Add(-24 * time.Hour), Jobs: JobNames()})
	if err != nil {
		return JobsReport{}, fmt.Errorf("read job runs: %w", err)
	}
	last := map[string]dbq.JobRunsLastRow{}
	for _, row := range rows {
		last[row.Job] = row
	}
	out := JobsReport{Jobs: make([]JobRow, 0, len(Jobs)), Scheduled: r.scheduled}
	var lastTick time.Time
	if t, ok := last[TickJob]; ok {
		lastTick = t.StartedAt
		out.LastTickAt = &lastTick
	}
	if s := Stopped(r.scheduled, lastTick, now); !s.IsZero() {
		out.StoppedSince = &s
	}
	reasons := p.May(auth.PermAuditView)
	for _, j := range Jobs {
		row := JobRow{Name: j.Name, Title: j.Title, Every: j.Every}
		if l, ok := last[j.Name]; ok {
			at := l.StartedAt
			row.LastAt, row.LastMS, row.LastOutcome, row.FailedDay = &at, l.Ms, l.Outcome, l.FailedDay
			if reasons {
				row.LastReason = l.Reason
			}
		}
		// No next time while the scheduler is stopped: it would be a promise nothing keeps. The backup runs on GitHub,
		// against production only, so its next time shows there, whatever the scheduler does.
		next := NextRun(j.Every, lastTick, now)
		if j.Every == EveryBackup {
			if r.backups && !next.IsZero() {
				row.NextAt = &next
			}
		} else if r.scheduled && out.StoppedSince == nil && !next.IsZero() {
			row.NextAt = &next
		}
		out.Jobs = append(out.Jobs, row)
	}
	return out, nil
}
