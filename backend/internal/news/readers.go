package news

// The news kinds whose items are worked out on read rather than read from one table: failed jobs, a backup gone
// missing, a stopped scheduler, GST returns falling due, payouts that need a look and live links that lead nowhere.

import (
	"context"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/payouts"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/system"
)

// jobsFailed reads the failed runs of the loud jobs, or of the others.
func jobsFailed(name string, loud bool) func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
	return func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsJobsFailed(ctx, dbq.NewsJobsFailedParams{Since: a.since, Jobs: system.LoudJobs(), Loud: loud, StaffID: a.staffID, Kind: name})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			line := "A job did not finish: " + system.TitleOf(r.Job)
			if r.Times > 1 {
				line += fmt.Sprintf(", %d times that day", r.Times)
			}
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: line, At: r.At})
		}
		return out, err
	}
}

// withBackupMissing adds to the loud failed jobs a backup that has not run for five days (14d): a run that died
// before it could write its row cannot say so, so it is worked out on read, like a stopped scheduler. One item per
// stop, keyed by the last run, so a new stop after backups came back is news again.
func withBackupMissing(read func(context.Context, *dbq.Queries, ask) ([]Item, error)) func(context.Context, *dbq.Queries, ask) ([]Item, error) {
	return func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		out, err := read(ctx, q, a)
		if err != nil || !a.backups {
			return out, err
		}
		last, err := system.LastBackup(ctx, q)
		if err != nil {
			return nil, err
		}
		missing := system.BackupMissing(true, last, a.now)
		at := missing.Add(system.BackupMissingAfter)
		if missing.IsZero() || at.Before(a.since) {
			return out, nil
		}
		key := "backup-missing-" + missing.UTC().Format("200601021504")
		seen, err := q.NewsSeenOf(ctx, dbq.NewsSeenOfParams{StaffID: a.staffID, Kind: "job_failed", ItemKeys: []string{key}})
		if err != nil || len(seen) > 0 {
			return out, err
		}
		when := missing.In(ist).Format("2 Jan")
		return append(out, Item{Key: key, Row: system.BackupJob, Line: "No backup has run since " + when, At: at}), nil
	}
}

// schedulerStopped is one item per stop: keyed by the last tick, so a new stop after the tick came back is news again.
func schedulerStopped(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
	if !a.scheduled {
		return []Item{}, nil
	}
	last, err := system.LastTick(ctx, q)
	if err != nil {
		return nil, err
	}
	stopped := system.Stopped(true, last, a.now)
	at := stopped.Add(system.StoppedAfter)
	if stopped.IsZero() || at.Before(a.since) {
		return []Item{}, nil
	}
	key := "stopped-" + stopped.UTC().Format("200601021504")
	seen, err := q.NewsSeenOf(ctx, dbq.NewsSeenOfParams{StaffID: a.staffID, Kind: "scheduler_stopped", ItemKeys: []string{key}})
	if err != nil || len(seen) > 0 {
		return []Item{}, err
	}
	when := stopped.In(ist).Format("3:04\u00a0PM, 2 Jan") // the time never splits from its PM
	return []Item{{Key: key, Row: system.TickJob, Line: "The scheduler has not run since " + when, At: at}}, nil
}

// ist is India's clock, for the days GST returns fall due.
var ist = time.FixedZone("IST", 5*3600+30*60)

// gstReturns are the monthly returns and the day of the next month each is due (GSTR-1 on the 12th, owner
// 2 Dec 2026, and GSTR-3B on the 20th, for a monthly filer).
var gstReturns = []struct {
	name string
	day  int
}{{"GSTR-1", 12}, {"GSTR-3B", 20}}

// gstDueDays is how many days before its due day a return becomes news.
const gstDueDays = 5

// gstDue is last month's returns from five days before each is due until its due day. Worked out from the calendar,
// not a table, so seen is looked up for them.
func gstDue(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
	items := dueReturns(a.now, a.since)
	if len(items) == 0 {
		return items, nil
	}
	return unseen(ctx, q, a, "gst_due", items)
}

// dueReturns is the returns falling due around now: last month's, from gstDueDays before the due day to the day.
func dueReturns(now, since time.Time) []Item {
	today := now.In(ist)
	y, m, d := today.Date()
	last := time.Date(y, m-1, 1, 0, 0, 0, 0, ist)
	out := []Item{}
	for _, r := range gstReturns {
		if d < r.day-gstDueDays || d > r.day {
			continue
		}
		from := time.Date(y, m, r.day-gstDueDays, 0, 0, 0, 0, ist)
		if due := time.Date(y, m, r.day+1, 0, 0, 0, 0, ist); !due.After(since) {
			continue // the person's news starts after this return was due
		}
		if from.Before(since) {
			from = since // joined inside the window: still news, from the day they joined
		}
		key := strings.ToLower(strings.ReplaceAll(r.name, "-", "")) + "-" + last.Format("2006-01")
		out = append(out, Item{Key: key, Row: last.Format("2006-01"), At: from,
			Line: fmt.Sprintf("%s for %s is due by %d %s", r.name, last.Format("January"), r.day, today.Format("Jan"))})
	}
	return out
}

// settlementMismatch is everything in Razorpay's payouts that needs a look (payouts.NeedsLook), worked out on read
// like gst_due, so seen is looked up for it. Each item's row is its own key: the dot sits on its line in Needs a look.
func settlementMismatch(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
	all, err := payouts.NeedsLook(ctx, q)
	if err != nil {
		return nil, err
	}
	var items []Item
	for _, it := range all {
		if it.At.Before(a.since) {
			continue
		}
		items = append(items, Item{Key: it.Key, Row: it.Key, Line: it.Line, At: it.At})
	}
	if len(items) == 0 {
		return []Item{}, nil
	}
	return unseen(ctx, q, a, "settlement_mismatch", items)
}

// SendingRow and SendingPart are where the campaign sending news lands: the Journeys tab's line on how the store sends.
const (
	SendingRow  = "journeys"
	SendingPart = "sending"
)

// campaignsHeld reads the days the store's send run held for one of reasons, one item per IST day.
func campaignsHeld(name string, reasons []string, waitingOnly bool, line string) func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
	return func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsCampaignsHeld(ctx, dbq.NewsCampaignsHeldParams{Kind: name, Since: a.since, Reasons: reasons, WaitingOnly: waitingOnly, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: SendingRow, Line: line, At: r.At})
		}
		return out, err
	}
}

// unseen drops the items of a kind worked out on read that this person has already seen.
func unseen(ctx context.Context, q *dbq.Queries, a ask, kind string, items []Item) ([]Item, error) {
	keys := make([]string, len(items))
	for i, it := range items {
		keys[i] = it.Key
	}
	seen, err := q.NewsSeenOf(ctx, dbq.NewsSeenOfParams{StaffID: a.staffID, Kind: kind, ItemKeys: keys})
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(items))
	for _, it := range items {
		if !slices.Contains(seen, it.Key) {
			out = append(out, it)
		}
	}
	return out, nil
}

// liveNoCategory is a live product no published category holds (E3c); it goes once a published category holds it.
func liveNoCategory(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
	rows, err := q.NewsLiveNoCategory(ctx)
	if err != nil || len(rows) == 0 {
		return []Item{}, err
	}
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		items = append(items, Item{Key: r.ItemKey, Row: r.RowID, Line: r.Product + " is live but in no category on the store", At: r.At})
	}
	return unseen(ctx, q, a, "live_no_category", items)
}

// siteLinkBroken is a link on the live site that leads to a page no longer on the store (E1d): a product hidden or
// deleted after the menu, footer or a page that links to it was published. Keyed by the problem's words, so each
// broken link is its own news; it goes once the link is fixed and published, or the page is back on the store.
func siteLinkBroken(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
	problems, err := site.LiveLinkProblems(ctx, q)
	if err != nil || len(problems) == 0 {
		return []Item{}, err
	}
	items := make([]Item, 0, len(problems))
	for _, p := range problems {
		h := fnv.New32a()
		_, _ = h.Write([]byte(p.Message))
		key := fmt.Sprintf("%s-%08x", strings.ToLower(strings.ReplaceAll(p.Code, "_", "-")), h.Sum32())
		items = append(items, Item{Key: key, Row: "links", Line: p.Message, At: a.now})
	}
	return unseen(ctx, q, a, "site_link_broken", items)
}

// seasonStays is a look put on by hand and still on the store past its time (W6). Keyed by the look and the year, so it
// is one item until the look is taken down, and news again another year.
func seasonStays(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
	look, since, over, err := site.SeasonOverdue(ctx, q, a.now)
	if err != nil || !over {
		return []Item{}, err
	}
	key := strings.ToLower(strings.ReplaceAll(look, " ", "-")) + since.Format("-2006")
	return unseen(ctx, q, a, "season_stays", []Item{{Key: key, Row: "season", Line: "The " + look + " look is still on the store. Switch it off when you are ready", At: since}})
}

// waitingByPhone is a list whose piece can be bought while people who left only a number wait on it (G5); it goes once
// the list is marked told. More of them, or the piece coming in again on another day, is news again.
func waitingByPhone(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
	rows, err := q.ListsByPhone(ctx)
	if err != nil || len(rows) == 0 {
		return []Item{}, err
	}
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		who := "1 person waits"
		if r.People > 1 {
			who = fmt.Sprintf("%d people wait", r.People)
		}
		items = append(items, Item{Key: fmt.Sprintf("%s-%s-%d", r.ID, r.Since.In(ist).Format("20060102"), r.People), Row: r.Kind + ":" + r.ID,
			Line: r.Name + " can be bought, and " + who + " for a call or message", At: r.Since})
	}
	return unseen(ctx, q, a, "waiting_by_phone", items)
}
