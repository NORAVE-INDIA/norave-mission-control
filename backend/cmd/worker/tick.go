package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/system"
)

// errNotSetUp marks a job whose feature has no settings yet (for example media
// storage before its keys are added). Run by hand it still fails; inside the
// tick it is skipped quietly so the schedule does not fail every run.
var errNotSetUp = errors.New("not set up yet")

// errHeld marks a job that ran but was held by its outside service's answer (the store's send run stopping for the
// day's share or a refused key). It is recorded as done with the reason, so the campaign news can read it (15f).
var errHeld = errors.New("held")

// loadVaultMasterKey reads the Vault master key for a job that reads the Vault (the jobs loader leaves it out). Only the
// master key matters: a missing store secrets key is not these jobs' problem. Not set: errNotSetUp; set but unreadable:
// the reason.
func loadVaultMasterKey(cfg *config.Config, getenv func(string) string) error {
	verr := cfg.LoadVault(getenv)
	if len(cfg.VaultMasterKey) > 0 {
		return nil
	}
	if getenv("VAULT_MASTER_KEY") != "" {
		return fmt.Errorf("vault keys: %w", verr)
	}
	return errNotSetUp
}

// tickEntry is one job the scheduled tick runs, with when it is due.
type tickEntry struct {
	name string
	due  func(now time.Time) bool
}

// everyTick is due on every run (Cloud Scheduler starts the tick every 30 minutes).
func everyTick(time.Time) bool { return true }

// tickJobs are the periodic jobs, in system.Jobs's order (Phase 13a1: one list runs them and shows them on System).
// orphan_check is not here: every scheduled backup run (every three days) runs it.
var tickJobs = tickEntries(system.Jobs)

func tickEntries(list []system.Job) []tickEntry {
	out := []tickEntry{}
	for _, j := range list {
		switch j.Every {
		case system.EveryTick:
			out = append(out, tickEntry{name: j.Name, due: everyTick})
		case system.EveryDay:
			out = append(out, tickEntry{name: j.Name, due: system.DailyDue})
		}
	}
	return out
}

func init() {
	// Registered here rather than in the jobs map literal, which would refer to itself.
	jobs["tick"] = func(ctx context.Context) error { return runTick(ctx, time.Now(), tickJobs, jobs, recordRun) }
}

// runTick runs every due job in order and records each run. One failing job does not stop the others; the tick
// fails at the end so the run shows up as a problem.
func runTick(ctx context.Context, now time.Time, entries []tickEntry, registry map[string]func(context.Context) error, rec recorder) error {
	var failed []string
	for _, e := range entries {
		if !e.due(now) {
			continue
		}
		fn, ok := registry[e.name]
		if !ok {
			failed = append(failed, e.name)
			slog.ErrorContext(ctx, "tick lists an unknown job", "job_name", e.name)
			continue
		}
		start := time.Now()
		err := runOne(e.name, fn)
		rec(e.name, start, time.Since(start), err)
		switch {
		case err == nil:
		case errors.Is(err, errNotSetUp):
			slog.InfoContext(ctx, "Job skipped, its settings are not there yet", "job_name", e.name, "reason", err.Error())
		case errors.Is(err, errHeld):
			// Already logged by the job; not a failure.
		default:
			failed = append(failed, e.name)
			slog.ErrorContext(ctx, "job failed", "job_name", e.name, "error", err)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d due jobs failed: %s", len(failed), strings.Join(failed, ", "))
	}
	return nil
}

// errPanicked is a job that panicked: logging.Job logs and swallows the panic, so it would otherwise read as done.
var errPanicked = errors.New("the job stopped part way (a panic, see the logs)")

// runOne runs a job through the logging helper and returns its error, or errPanicked.
func runOne(name string, fn func(context.Context) error) error {
	var err error
	finished := false
	logging.Job(name, func(ctx context.Context) { err = fn(ctx); finished = true })
	if !finished {
		return errPanicked
	}
	return err
}
