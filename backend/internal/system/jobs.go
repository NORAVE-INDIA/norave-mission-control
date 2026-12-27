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
	// EveryBackup is the database backup's own schedule on GitHub (14d): 2 AM IST on the 2nd, 5th, 8th and every third
	// day to the 29th (20:30 UTC the day before). The worker never runs it; the backup writes its own row.
	EveryBackup Every = "backup"
)

// BackupJob is the database backup's name in the job runs log, and BackupMissingAfter how long without any backup
// run (a run that died before it could write) before it counts as missing: the longest normal gap (the 28th to the
// 1st, four days) and a day, so GitHub starting a run late never counts, and one missed run is caught.
const (
	BackupJob          = "backup"
	BackupMissingAfter = 5 * 24 * time.Hour
)

// BackupMissing is when the last backup ran, when that is longer ago than BackupMissingAfter where backups are
// expected (production); zero otherwise.
//
// shortcut: a production with no backup row at all is not counted (nothing to count from), as before the first
// backup after 14d's release; once one has run, a stop is caught.
func BackupMissing(expected bool, last, now time.Time) time.Time {
	if !expected || last.IsZero() || now.Sub(last) <= BackupMissingAfter {
		return time.Time{}
	}
	return last
}

// Job is one worker job as System shows it (Phase 13a1).
type Job struct {
	Name  string
	Title string
	Every Every
	// Loud jobs touch money: a failed run raises a loud dot (job_failed); the rest a quiet one. A store call that gave
	// up (store_call_failed) or Razorpay not answering (settlement_mismatch) does not fail its job, so a job dot always
	// means the job itself broke, never a second dot for one problem.
	Loud bool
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
	{Name: "outbox_dispatch", Title: "Send changes to the store", Every: EveryTick, Loud: true},
	// New order alerts to the team (S9a-4d), once per paid order.
	{Name: "order_alerts", Title: "Send new order alerts", Every: EveryTick},
	// The address check before dispatch (5a1): each new paid order's address, and whether a courier reaches it.
	{Name: "address_checks", Title: "Check delivery addresses", Every: EveryTick},
	{Name: "amazon_purge", Title: "Clear old Amazon checks", Every: EveryDay},
	{Name: "news_purge", Title: "Clear old seen news", Every: EveryDay},
	{Name: "sign_in_prune", Title: "Clear old sign in tries", Every: EveryDay},
	{Name: "job_runs_purge", Title: "Clear old job runs", Every: EveryDay},
	{Name: "mcp_purge", Title: "Clear old app sign ins", Every: EveryDay},
	// People a file brought onto a campaign who now shop become a link to them (15c), so forgetting reaches them.
	{Name: "campaign_people_link", Title: "Link campaign people who now shop", Every: EveryDay},
	// Journeys (15f): the emails each journey that is on owes (a batch opened, an order left unpaid, a quiet buyer) go
	// to the store, and a reminder whose order was paid is called off, just before campaign emails and the send run.
	{Name: "campaign_journeys", Title: "Hand journey emails to the store", Every: EveryTick},
	// Campaign emails whose time has come go to the store with their people (15d), just before it sends.
	{Name: "campaign_emails_due", Title: "Hand campaign emails to the store", Every: EveryTick},
	// Campaign emails (Phase 15): the store sends what is due, a few per call, while this gives it up to 3 minutes
	// (the day's share is about a minute of calls). After everything but Razorpay, so it holds up nothing else.
	{Name: "store_messages", Title: "Send campaign emails", Every: EveryTick},
	// What Google Search Console says about the store (R8b). Asked each tick, read once a day.
	{Name: "google_search", Title: "Read Google search numbers", Every: EveryTick},
	// Razorpay's payouts and their rows, this month and last (Phase 10). Late, so a slow Razorpay never holds up prices
	// or the calls to the store.
	{Name: "razorpay_settlements", Title: "Read Razorpay payouts", Every: EveryTick, Loud: true},
	// Photos saved before 27 Dec 2026 are saved again as lighter files, a few minutes of them per run until none is left.
	// The very last: decoding large photos takes the most memory, so a run it breaks has already done everything else.
	{Name: "media_lighten", Title: "Make older photos load faster", Every: EveryTick},
	// The database backup (14d) runs on GitHub, not in the tick; its read only login may add only its own row, through
	// admin.note_backup (00085, owner's choice 7 Dec 2026). Loud: a lost backup is lost data.
	{Name: BackupJob, Title: "Back up the database", Every: EveryBackup, Loud: true},
	// orphan_check is not listed: the backup runs it with that read only login, which may write nothing else.
}

// LoudJobs are the names of the loud jobs, for the news query.
func LoudJobs() []string { return names(func(j Job) bool { return j.Loud }) }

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

// TitleOf is a job's name for people; a job no longer listed (its news can outlive it) never shows its code name.
func TitleOf(name string) string {
	if i := slices.IndexFunc(Jobs, func(j Job) bool { return j.Name == name }); i >= 0 {
		return Jobs[i].Title
	}
	return "a job no longer used"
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
	case EveryBackup:
		// The backup workflow's cron: 20:30 UTC on the 1st, 4th, 7th and every third day to the 28th.
		u := now.UTC()
		for d := 0; d < 40; d++ {
			day := time.Date(u.Year(), u.Month(), u.Day(), 20, 30, 0, 0, time.UTC).AddDate(0, 0, d)
			if day.After(u) && day.Day() <= 28 && (day.Day()-1)%3 == 0 {
				return day
			}
		}
	}
	return time.Time{}
}
