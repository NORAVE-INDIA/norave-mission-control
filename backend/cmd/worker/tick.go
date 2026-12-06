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
)

// errNotSetUp marks a job whose feature has no settings yet (for example media
// storage before its keys are added). Run by hand it still fails; inside the
// tick it is skipped quietly so the schedule does not fail every run.
var errNotSetUp = errors.New("not set up yet")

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

// tickJobs are the periodic jobs. Later steps add theirs here, so one scheduler
// job covers them all. orphan_check is not here: every scheduled backup run (every three days) runs it.
var tickJobs = []tickEntry{
	{name: "media_cleanup", due: everyTick},
	// Bills uploaded for an expense that was never saved, after a day (9c).
	{name: "bill_cleanup", due: everyTick},
	// Every tick: a cost and month are added once, ever, so the next run after its day (IST) adds it.
	{name: "recurring_costs", due: everyTick},
	// Prices first, so the calls they queue go out in the same run.
	{name: "price_switch", due: everyTick},
	// Queued before the dispatch, so it goes out in the same run; the hour is its dedupe key, so twice an hour is once.
	{name: "store_hourly", due: everyTick},
	// Before the dispatch too, so the Delivered email of an order the courier delivered goes out in the same run.
	{name: "parcels_delivered", due: everyTick},
	// Requests to cancel a packed order nobody settled within a day (S11b); the store's own refund call is direct.
	{name: "cancel_requests", due: everyTick},
	{name: "outbox_dispatch", due: everyTick},
	// New order alerts to the team (S9a-4d), once per paid order.
	{name: "order_alerts", due: everyTick},
	{name: "amazon_purge", due: oncePerDay},
	{name: "news_purge", due: oncePerDay},
	{name: "sign_in_prune", due: oncePerDay},
	// Razorpay's payouts and their rows, this month and last (Phase 10). Last, so a slow Razorpay never holds up prices
	// or the calls to the store.
	{name: "razorpay_settlements", due: everyTick},
}

// oncePerDay is due on the first tick after 3 AM IST (21:30 UTC), so daily clean ups run once a day.
func oncePerDay(now time.Time) bool {
	t := now.UTC()
	return t.Hour() == 21 && t.Minute() >= 30
}

func init() {
	// Registered here rather than in the jobs map literal, which would refer to itself.
	jobs["tick"] = func(ctx context.Context) error { return runTick(ctx, time.Now(), tickJobs, jobs) }
}

// runTick runs every due job in order. One failing job does not stop the
// others; the tick fails at the end so the run shows up as a problem.
func runTick(ctx context.Context, now time.Time, entries []tickEntry, registry map[string]func(context.Context) error) error {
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
		var err error
		logging.Job(e.name, func(ctx context.Context) { err = fn(ctx) })
		switch {
		case err == nil:
		case errors.Is(err, errNotSetUp):
			slog.InfoContext(ctx, "Job skipped, its settings are not there yet", "job_name", e.name, "reason", err.Error())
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
