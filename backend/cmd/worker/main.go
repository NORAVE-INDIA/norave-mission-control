// Command worker runs one named job once and exits, for Cloud Scheduler and
// for running a job by hand: go run ./cmd/worker <job>
// Jobs are added here as their steps land.
// orphan_check compares the catalog with commerce and fails when they disagree.
// media_cleanup ends media uploads nobody confirmed within an hour.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/system"
)

// jobs maps a job name to its function. Every job is safe to run twice.
var jobs = map[string]func(ctx context.Context) error{
	"noop": func(ctx context.Context) error {
		slog.InfoContext(ctx, "Worker is set up, no real jobs yet")
		return nil
	},
	"orphan_check":  orphanCheckJob,
	"media_cleanup": mediaCleanupJob,
	// media_lighten saves older photos again as lighter files, just as sharp.
	"media_lighten": mediaLightenJob,
	"bill_cleanup":  billCleanupJob,
	// recurring_costs adds the month's expense for each recurring cost whose day has come (11c).
	"recurring_costs": recurringCostsJob,
	// razorpay_settlements reads Razorpay's payouts and their rows (Phase 10).
	"razorpay_settlements": razorpaySettlementsJob,
	// price_switch moves live prices when a scheduled price starts or a sale ends. outbox_dispatch sends the
	// store calls that are waiting (retries included) and removes sent rows older than 30 days.
	"price_switch":    priceSwitchJob,
	"outbox_dispatch": outboxDispatchJob,
	// amazon_purge removes Amazon checks older than 90 days.
	"amazon_purge": amazonPurgeJob,
	// parcels_delivered marks delivered the orders whose parcel the courier delivered (tracking step T4).
	"parcels_delivered": parcelsDeliveredJob,
}

func main() {
	if err := config.LoadDotEnv(".env"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	logging.Init(logging.OptionsFromEnv("MC", "35", os.Getenv))
	if len(os.Args) < 2 {
		slog.Error("usage: worker <job>", "jobs", names())
		os.Exit(2)
	}
	name := os.Args[1]
	fn, ok := jobs[name]
	if !ok {
		slog.Error("unknown job", "job_name", name, "jobs", names())
		os.Exit(2)
	}
	// Runs are recorded for System (13a1) only for the jobs it lists and the tick (the heartbeat); the backup's own
	// check runs as a read only user, so it opens nothing.
	rec, closeRec := recordRun, func() {}
	if name == system.TickJob || slices.ContainsFunc(system.Jobs, func(j system.Job) bool { return j.Name == name }) {
		rec, closeRec = openRecorder()
	}
	recordRun = rec
	start := time.Now()
	jobErr := runOne(name, fn)
	rec(name, start, time.Since(start), jobErr)
	closeRec()
	if jobErr != nil && !errors.Is(jobErr, errHeld) {
		slog.Error("job failed", "job_name", name, "error", jobErr)
		os.Exit(1)
	}
}

func names() string {
	out := make([]string, 0, len(jobs))
	for k := range jobs {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}
