package system

import (
	"slices"
	"time"
)

// Every is how often a job runs.
type Every string

const (
	// EveryTick is every run of the scheduled tick (every 30 minutes on staging and production).
	EveryTick Every = "tick"
	// EveryDay is the first tick after 3 AM IST.
	EveryDay Every = "day"
)

// Job is one worker job as System shows it (Phase 13a1).
type Job struct {
	Name  string
	Title string
	Every Every
	// Loud jobs touch money or the backups: a failure raises a loud dot (job_failed); the rest a quiet one.
	Loud bool
	// OwnDot jobs already raise a dot of their own for what goes wrong, so a failed run is not dotted twice.
	OwnDot bool
}

// TickJob is the scheduled tick itself; its runs are the heartbeat.
const TickJob = "tick"

// TickGap is how often the scheduler starts the tick, and StoppedAfter how long without one before it counts as stopped.
const (
	TickGap      = 30 * time.Minute
	StoppedAfter = time.Hour
)

// Jobs are the worker's jobs in the order the tick runs them; the worker builds its tick from this list, so a job
// added here is both run and shown.
var Jobs = []Job{
	{Name: "media_cleanup", Title: "Clear unfinished uploads", Every: EveryTick},
	// Bills uploaded for an expense that was never saved, after a day (9c).
	{Name: "bill_cleanup", Title: "Clear bills never saved", Every: EveryTick},
	// A cost and month are added once, ever, so the next run after its day (IST) adds it.
	{Name: "recurring_costs", Title: "Add recurring costs", Every: EveryTick, Loud: true},
	// Prices first, so the calls they queue go out in the same run.
	{Name: "price_switch", Title: "Switch scheduled prices", Every: EveryTick, Loud: true},
	// Queued before the dispatch, so it goes out in the same run; the hour is its dedupe key, so twice an hour is once.
	{Name: "store_hourly", Title: "Store's hourly clean up", Every: EveryTick},
	// Before the dispatch too, so the Delivered email of an order the courier delivered goes out in the same run.
	{Name: "parcels_delivered", Title: "Mark delivered parcels", Every: EveryTick},
	// Requests to cancel a packed order nobody settled within a day (S11b); they refund the shopper, so loud.
	{Name: "cancel_requests", Title: "Settle old cancel requests", Every: EveryTick, Loud: true},
	{Name: "outbox_dispatch", Title: "Send changes to the store", Every: EveryTick, Loud: true, OwnDot: true}, // store_call_failed
	// New order alerts to the team (S9a-4d), once per paid order.
	{Name: "order_alerts", Title: "Send new order alerts", Every: EveryTick},
	{Name: "amazon_purge", Title: "Clear old Amazon checks", Every: EveryDay},
	{Name: "news_purge", Title: "Clear old seen news", Every: EveryDay},
	{Name: "sign_in_prune", Title: "Clear old sign in tries", Every: EveryDay},
	{Name: "job_runs_purge", Title: "Clear old job runs", Every: EveryDay},
	// Razorpay's payouts and their rows, this month and last (Phase 10). Last, so a slow Razorpay never holds up prices
	// or the calls to the store.
	{Name: "razorpay_settlements", Title: "Read Razorpay payouts", Every: EveryTick, Loud: true, OwnDot: true}, // settlement_mismatch
	// orphan_check is not listed: the backup runs it with a read only database user, so its runs cannot be recorded
	// (13a1 review). It joins once the backup reads production and the owner decides on that user writing this one
	// table.
}

// LoudJobs are the names of the loud jobs, for the news query.
func LoudJobs() []string { return names(func(j Job) bool { return j.Loud }) }

// OwnDotJobs are the jobs whose failures are not job news, as they have a dot of their own.
func OwnDotJobs() []string { return names(func(j Job) bool { return j.OwnDot }) }

// JobNames are every listed job and the tick, for reading their last runs.
func JobNames() []string { return append(names(func(Job) bool { return true }), TickJob) }

func names(keep func(Job) bool) []string {
	out := []string{}
	for _, j := range Jobs {
		if keep(j) {
			out = append(out, j.Name)
		}
	}
	return out
}

// TitleOf is a job's name for people, or its own name for a job no longer listed.
func TitleOf(name string) string {
	if i := slices.IndexFunc(Jobs, func(j Job) bool { return j.Name == name }); i >= 0 {
		return Jobs[i].Title
	}
	return name
}

// DailyDue is the first tick after 3 AM IST (21:30 UTC), so daily clean ups run once a day.
func DailyDue(now time.Time) bool {
	t := now.UTC()
	return t.Hour() == 21 && t.Minute() >= 30
}

// NextRun is when a job should next run: the tick's after the last tick, a daily job at the next 21:30 UTC (it runs
// on the first tick after). Zero when not known (a tick job before any tick).
func NextRun(e Every, lastTick, now time.Time) time.Time {
	switch e {
	case EveryTick:
		if lastTick.IsZero() {
			return time.Time{}
		}
		next := lastTick.Add(TickGap)
		for next.Before(now) {
			next = next.Add(TickGap)
		}
		return next
	case EveryDay:
		u := now.UTC()
		next := time.Date(u.Year(), u.Month(), u.Day(), 21, 30, 0, 0, time.UTC)
		if !next.After(u) {
			next = next.AddDate(0, 0, 1)
		}
		return next
	}
	return time.Time{}
}
