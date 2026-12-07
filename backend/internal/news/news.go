// Package news is Blinking Dot (S10a1-4): what is new in Mission Control for each team member. News is read from the
// facts already stored (orders, requests to cancel, tickets), filtered by the person's role, minus what that person
// has seen. Seen is kept per person, so one partner opening something never clears it for the others.
package news

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/payouts"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/system"
)

// Window is how far back news reaches; a new member's news starts the day they joined.
const Window = 30 * 24 * time.Hour

// MaxKeys is how many items one "seen" call may mark.
const MaxKeys = 200

// Item is one piece of news: where its dot sits (tab, the row in that tab's list, the part inside the row's sheet)
// and a short line for the menu and screen readers.
type Item struct {
	Kind string    `json:"kind"`
	Key  string    `json:"key"`
	Tab  string    `json:"tab"`
	Row  string    `json:"row"`
	Part string    `json:"part"`
	Line string    `json:"line"`
	Loud bool      `json:"loud"` // waits on us, often with a clock
	At   time.Time `json:"at"`
}

// Feed is one person's news, newest first, and when they last looked at each tab's list.
type Feed struct {
	Items  []Item               `json:"items"`
	Looked map[string]time.Time `json:"looked"`
}

// kind is one kind of news: the permission its screen needs, its tab, part and loudness, and how to read it.
type kind struct {
	name string
	perm auth.Permission
	tab  string
	part string
	loud bool
	read func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error)
}

// ask is what every news query takes.
type ask struct {
	staffID  string
	since    time.Time
	withTest bool
	now      time.Time
	// allExpenses is a money role (owners, admins, finance): every expense is theirs to watch, not only a partner's share.
	allExpenses bool
	// scheduled is true where a scheduler starts the worker's tick (staging and production), for scheduler_stopped.
	scheduled bool
	// backups is true where the database backup runs (production), for a backup gone missing (14d).
	backups bool
}

// kinds is the registry: every feature that creates something the team should notice adds its kind here (the
// Blinking Dot rule), with its permission, tab, part and a test.
var kinds = []kind{
	{name: "order_paid", perm: auth.PermOrdersView, tab: "/orders", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsOrdersPaid(ctx, dbq.NewsOrdersPaidParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			line := "New order " + r.Number
			if r.Reserved {
				line = "New reservation " + r.Number
			}
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: line, At: r.At})
		}
		return out, err
	}},
	{name: "cancel_requested", perm: auth.PermOrdersView, tab: "/orders", part: "cancel-request", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsCancelRequests(ctx, dbq.NewsCancelRequestsParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "Request to cancel " + r.Number, At: r.At})
		}
		return out, err
	}},
	{name: "ticket_opened", perm: auth.PermSupportView, tab: "/complaints", part: "messages", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsTicketsOpened(ctx, dbq.NewsTicketsOpenedParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "Help asked, " + r.Number + " on " + r.OrderNumber, At: r.At})
		}
		return out, err
	}},
	{name: "shopper_wrote", perm: auth.PermSupportView, tab: "/complaints", part: "messages", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsShopperWrote(ctx, dbq.NewsShopperWroteParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "Shopper wrote again on " + r.Number, At: r.At})
		}
		return out, err
	}},
	{name: "ticket_clock", perm: auth.PermSupportView, tab: "/complaints", part: "clock", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsTicketClock(ctx, dbq.NewsTicketClockParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: fmt.Sprintf("%s open %d weeks", r.Number, r.Weeks), At: r.At})
		}
		return out, err
	}},
	{name: "parcel_problem", perm: auth.PermOrdersView, tab: "/orders", part: "parcel", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsParcelProblems(ctx, dbq.NewsParcelProblemsParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "Parcel needs a look, " + r.Number, At: r.At})
		}
		return out, err
	}},
	{name: "parcel_long", perm: auth.PermOrdersView, tab: "/orders", part: "parcel", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsParcelsLong(ctx, dbq.NewsParcelsLongParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: r.Number + " is long on the road", At: r.At})
		}
		return out, err
	}},
	{name: "parcel_back", perm: auth.PermOrdersView, tab: "/orders", part: "parcel", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsParcelsBack(ctx, dbq.NewsParcelsBackParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: r.Number + " came back to us", At: r.At})
		}
		return out, err
	}},
	{name: "stock_low", perm: auth.PermCatalogView, tab: "/products", part: "sizes", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsStockLow(ctx, dbq.NewsStockLowParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			what := r.Product
			if r.Size != "" {
				what += ", size " + r.Size
			}
			line := fmt.Sprintf("Low stock: %s, %d left", what, r.LeftOver)
			if r.LeftOver == 0 {
				line = "Sold out: " + what
			}
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: line, At: r.At})
		}
		return out, err
	}},
	{name: "batch_milestone", perm: auth.PermBatchesView, tab: "/batches", part: "reservations", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsBatchMilestones(ctx, dbq.NewsBatchMilestonesParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			line := r.Product + ", " + catalog.BatchLabel(int(r.Number)) + " goes ahead"
			if r.What == "full" {
				line = r.Product + ", " + catalog.BatchLabel(int(r.Number)) + " is fully reserved"
			}
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: line, At: r.At})
		}
		return out, err
	}},
	{name: "batch_clock", perm: auth.PermBatchesView, tab: "/batches", part: "reservations", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsBatchClock(ctx, dbq.NewsBatchClockParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: r.Product + ", " + catalog.BatchLabel(int(r.Number)) + " is close to its dispatch date", At: r.At})
		}
		return out, err
	}},
	// Phase 12a: an ordered purchase order past its expected day. Loud: the maker needs a call.
	{name: "po_late", perm: auth.PermPurchasesView, tab: "/purchase-orders", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsPurchaseOrdersLate(ctx, dbq.NewsPurchaseOrdersLateParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: fmt.Sprintf("PO-%04d from %s is late", r.Number, r.VendorName), At: r.At})
		}
		return out, err
	}},
	// Phase 12d: a maker's BIS licence in its last 30 days, and again once ended. Loud: footwear cannot be ordered
	// from that maker without asking once it has ended.
	{name: "bis_expiry", perm: auth.PermVendorsManage, tab: "/vendors", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsBISExpiry(ctx, dbq.NewsBISExpiryParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			line := "BIS licence " + r.Number + " of " + r.VendorName + " ends within 30 days"
			if r.Ended {
				line = "BIS licence " + r.Number + " of " + r.VendorName + " has ended"
			}
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: line, At: r.At})
		}
		return out, err
	}},
	// Phase 12e: a board card someone else gave this person. Quiet: it is theirs to pick up, not an alarm.
	{name: "task_assigned", perm: auth.PermBoardView, tab: "/board", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsTaskAssigned(ctx, dbq.NewsTaskAssignedParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: r.ByName + " gave you a card: " + r.Title, At: r.At})
		}
		return out, err
	}},
	{name: "refund_made", perm: auth.PermMoneyView, tab: "/orders", part: "refund", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsRefundsMade(ctx, dbq.NewsRefundsMadeParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "Refund of " + catalog.FormatRupees(r.AmountPaise) + " made on " + r.Number, At: r.At})
		}
		return out, err
	}},
	// A refund that did not go through (13b-3d): loud, the shopper's money has not gone back yet.
	{name: "refund_failed", perm: auth.PermMoneyView, tab: "/orders", part: "refund", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsRefundsFailed(ctx, dbq.NewsRefundsFailedParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "Refund of " + catalog.FormatRupees(r.AmountPaise) + " on " + r.Number + " did not go through. Send it again", At: r.At})
		}
		return out, err
	}},
	// Phase 9d: an expense another partner paid, in which the person has a share. Quiet: it waits on nobody; the
	// balances show what is owed.
	{name: "expense_share", perm: auth.PermExpensesView, tab: "/expenses", part: "split", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsExpenseShares(ctx, dbq.NewsExpenseSharesParams{StaffID: a.staffID, Since: a.since})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "Your share of " + catalog.FormatRupees(r.AmountPaise) + " for " + r.VendorName + ", paid by " + r.PayerName, At: r.At})
		}
		return out, err
	}},
	// Phase 11c: a month a recurring cost added by itself (money roles: every one; a partner: the ones they share), and a
	// recurring cost that paused itself (money roles, and the partner who pays it). Both quiet.
	{name: "recurring_added", perm: auth.PermExpensesView, tab: "/expenses", part: "split", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsRecurringAdded(ctx, dbq.NewsRecurringAddedParams{StaffID: a.staffID, Since: a.since, AllExpenses: a.allExpenses})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "Recurring cost added: " + catalog.FormatRupees(r.TotalPaise) + " to " + r.VendorName, At: r.At})
		}
		return out, err
	}},
	{name: "recurring_paused", perm: auth.PermExpensesView, tab: "/expenses", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsRecurringPaused(ctx, dbq.NewsRecurringPausedParams{StaffID: a.staffID, Since: a.since, AllExpenses: a.allExpenses})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "Recurring cost to " + r.VendorName + " paused itself. " + r.PauseReason, At: r.At})
		}
		return out, err
	}},
	{name: "sign_in_locked", perm: auth.PermTeamView, tab: "/team", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsSignInLocked(ctx, dbq.NewsSignInLockedParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "Sign in to " + r.FullName + " locked after many wrong tries", At: r.At})
		}
		return out, err
	}},
	{name: "store_call_failed", perm: auth.PermOutboxManage, tab: "/system", part: "details", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsStoreCallsFailed(ctx, dbq.NewsStoreCallsFailedParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "A change did not reach the store", At: r.At})
		}
		return out, err
	}},
	{name: "amazon_difference", perm: auth.PermAmazonView, tab: "/amazon", part: "differences", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsAmazonDifferences(ctx, dbq.NewsAmazonDifferencesParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: r.Product + " now differs from Amazon", At: r.At})
		}
		return out, err
	}},
	// Redeem codes (Phase 7e): on the code's row in Discounts, for the roles that change codes (owners and admins).
	{name: "code_nearly_used", perm: auth.PermPriceChange, tab: "/discounts", part: "uses", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsCodesNearlyUsed(ctx, dbq.NewsCodesNearlyUsedParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			line := fmt.Sprintf("A code is nearly used up: %s, %d of %d uses", r.Code, r.Used, r.MaxUses)
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: line, At: r.At})
		}
		return out, err
	}},
	{name: "creator_code_used", perm: auth.PermPriceChange, tab: "/discounts", part: "uses", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsCreatorCodesUsed(ctx, dbq.NewsCreatorCodesUsedParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			line := fmt.Sprintf("A creator's code was used: %s, %s's, on %s", r.Code, r.Creator, r.ItemKey)
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: line, At: r.At})
		}
		return out, err
	}},
	// Phase 6c: owners and admins hear when a customer deletes their account, so nothing about them is used after.
	{name: "people_forgotten", perm: auth.PermPeopleManage, tab: "/people", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsPeopleForgotten(ctx, dbq.NewsPeopleForgottenParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			// The time tells two requests apart; nothing else about the person is known any more.
			when := r.At.In(ist).Format("2 Jan, 3:04\u00a0PM") // the time never splits from its PM
			line := "A customer asked to be forgotten on " + when + ": their account and details were removed"
			if r.Outcome == "anonymised" {
				line = "A customer asked to be forgotten on " + when + ": their details were removed, their orders stay for GST"
			}
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: line, At: r.At})
		}
		return out, err
	}},
	{name: "list_joins", perm: auth.PermPeopleView, tab: "/lists", part: "joins", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsListJoins(ctx, dbq.NewsListJoinsParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			list := "a list"
			if r.Name != "" {
				list = "the list for " + r.Name
			}
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: fmt.Sprintf("%d joined %s", r.People, list), At: r.At})
		}
		return out, err
	}},
	{name: "share_opened", perm: auth.PermCatalogManage, tab: "/share-links", part: "openings", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsShareOpened(ctx, dbq.NewsShareOpenedParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			line := "A shared link was opened: " + r.Name
			if r.Openings > 1 {
				line = fmt.Sprintf("A shared link was opened %d times: %s", r.Openings, r.Name)
			}
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: line, At: r.At})
		}
		return out, err
	}},
	// Phase 18: an app connected to a member's account by MCP, and one disconnected because its sign in was copied.
	// Owners and admins, on the member's row in Team.
	{name: "app_connected", perm: auth.PermTeamView, tab: "/team", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsAppConnected(ctx, dbq.NewsAppConnectedParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			kind := "Look only"
			if r.CanChange {
				kind = "Look and change"
			}
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: fmt.Sprintf("%s was connected to %s's account, %s", r.AppName, r.FullName, kind), At: r.At})
		}
		return out, err
	}},
	{name: "app_blocked", perm: auth.PermTeamView, tab: "/team", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsAppBlocked(ctx, dbq.NewsAppBlockedParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: fmt.Sprintf("%s on %s's account was disconnected: its sign in was used twice", r.AppName, r.FullName), At: r.At})
		}
		return out, err
	}},
	{name: "gst_due", perm: auth.PermInvoicesView, tab: "/invoices/gst-returns", part: "return", loud: true, read: gstDue},
	// Phase 10: something in Razorpay's payouts needs a look (a row the store does not know, an amount that differs, a
	// payment not paid out, a failed payout, an adjustment, Razorpay not answering). Loud: money may be missing.
	{name: "settlement_mismatch", perm: auth.PermMoneyView, tab: "/payouts", loud: true, read: settlementMismatch},
	// Phase 13a1: a worker job failed, one item per job per day, on its row of System's Jobs card. Loud for the jobs
	// that touch money or the backups, quiet for clean ups (loudness is per kind, hence two). Owners and admins.
	{name: "job_failed", perm: auth.PermAuditView, tab: "/system", part: "jobs", loud: true, read: withBackupMissing(jobsFailed("job_failed", true))},
	{name: "job_failed_quiet", perm: auth.PermAuditView, tab: "/system", part: "jobs", read: jobsFailed("job_failed_quiet", false)},
	// No tick for over an hour where a scheduler is expected: worked out on read, as a stopped worker cannot say so.
	{name: "scheduler_stopped", perm: auth.PermAuditView, tab: "/system", part: "jobs", loud: true, read: schedulerStopped},
}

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
	keys := make([]string, len(items))
	for i, it := range items {
		keys[i] = it.Key
	}
	seen, err := q.NewsSeenOf(ctx, dbq.NewsSeenOfParams{StaffID: a.staffID, Kind: "gst_due", ItemKeys: keys})
	if err != nil {
		return nil, err
	}
	out := items[:0]
	for _, it := range items {
		if !slices.Contains(seen, it.Key) {
			out = append(out, it)
		}
	}
	return out, nil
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

// Service reads and marks news.
type Service struct {
	q         *dbq.Queries
	withTest  bool
	now       func() time.Time
	scheduled bool
	backups   bool
}

// WithScheduler says a scheduler starts the worker's tick here (staging and production), so a stopped one is news.
func (s *Service) WithScheduler(on bool) *Service { s.scheduled = on; return s }

// WithBackups says the database backup runs against this database (production), for a backup gone missing (14d).
func (s *Service) WithBackups(on bool) *Service { s.backups = on; return s }

// NewService answers news from the database. withTest counts test orders, everywhere but production, so the dots
// can be checked before a real order exists.
func NewService(d auth.DB, withTest bool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{q: dbq.New(d), withTest: withTest, now: now}
}

// Person is who asks: their staff id and current role.
type Person struct {
	StaffID string
	Role    string
	// Partner adds the expenses permissions whatever the role (Phase 9), as the menu and search read them.
	Partner bool
}

// Feed answers the person's unseen news for every kind their role may open, newest first.
func (s *Service) Feed(ctx context.Context, p Person) (Feed, error) {
	since, err := s.since(ctx, p.StaffID)
	if err != nil {
		return Feed{}, err
	}
	out := Feed{Items: []Item{}, Looked: map[string]time.Time{}}
	a := ask{staffID: p.StaffID, since: since, withTest: s.withTest, now: s.now(), allExpenses: auth.Can(p.Role, auth.PermExpensesManage), scheduled: s.scheduled, backups: s.backups}
	for _, k := range kinds {
		if !auth.Allowed(p.Role, p.Partner, k.perm) {
			continue
		}
		items, err := k.read(ctx, s.q, a)
		if err != nil {
			return Feed{}, fmt.Errorf("read %s news: %w", k.name, err)
		}
		for _, it := range items {
			it.Kind, it.Tab, it.Part, it.Loud = k.name, k.tab, k.part, k.loud
			out.Items = append(out.Items, it)
		}
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].At.After(out.Items[j].At) })
	looked, err := s.q.NewsLooked(ctx, p.StaffID)
	if err != nil {
		return Feed{}, fmt.Errorf("read looked: %w", err)
	}
	for _, l := range looked {
		out.Looked[l.Tab] = l.LookedAt
	}
	return out, nil
}

// since is the start of the person's news: the later of Window ago and the day they joined.
func (s *Service) since(ctx context.Context, staffID string) (time.Time, error) {
	joined, err := s.q.StaffJoinedAt(ctx, staffID)
	if err != nil {
		return time.Time{}, fmt.Errorf("read when the person joined: %w", err)
	}
	from := s.now().Add(-Window)
	if joined.After(from) {
		from = joined
	}
	return from, nil
}

var keyRe = regexp.MustCompile(`^[0-9a-zA-Z-]{1,64}$`)

// Seen marks items of one kind seen by this person only. The kind must be one their role may open.
func (s *Service) Seen(ctx context.Context, p Person, kindName string, keys []string) error {
	k, err := kindFor(kindName, p.Role, p.Partner)
	if err != nil {
		return err
	}
	if len(keys) == 0 || len(keys) > MaxKeys {
		return field("keys", fmt.Sprintf("Send between 1 and %d items.", MaxKeys))
	}
	for _, key := range keys {
		if !keyRe.MatchString(key) {
			return field("keys", "One of the items is not one Mission Control knows.")
		}
	}
	if err := s.q.MarkNewsSeen(ctx, dbq.MarkNewsSeenParams{StaffID: p.StaffID, Kind: k.name, ItemKeys: keys}); err != nil {
		return fmt.Errorf("mark news seen: %w", err)
	}
	return nil
}

// Looked notes that the person looked at a tab's list, so its dots stop blinking and stay until opened.
func (s *Service) Looked(ctx context.Context, p Person, tab string) error {
	if !tabFor(tab, p.Role, p.Partner) {
		return field("tab", "That list has no news for your role.")
	}
	if err := s.q.MarkNewsLooked(ctx, dbq.MarkNewsLookedParams{StaffID: p.StaffID, Tab: tab}); err != nil {
		return fmt.Errorf("mark news looked: %w", err)
	}
	return nil
}

// SeenAll marks everything new on one tab seen by this person (Mark all seen). Answers how many.
func (s *Service) SeenAll(ctx context.Context, p Person, tab string) (int, error) {
	if !tabFor(tab, p.Role, p.Partner) {
		return 0, field("tab", "That list has no news for your role.")
	}
	// Each kind answers its newest 100, so after days away the next 100 surface once these are seen: go round until
	// the tab is empty, at most seenAllRounds times.
	n := 0
	for range seenAllRounds {
		f, err := s.Feed(ctx, p)
		if err != nil {
			return n, err
		}
		byKind := map[string][]string{}
		for _, it := range f.Items {
			if it.Tab == tab {
				byKind[it.Kind] = append(byKind[it.Kind], it.Key)
			}
		}
		if len(byKind) == 0 {
			return n, nil
		}
		for name, keys := range byKind {
			for start := 0; start < len(keys); start += MaxKeys {
				end := min(start+MaxKeys, len(keys))
				if err := s.Seen(ctx, p, name, keys[start:end]); err != nil {
					return n, err
				}
				n += end - start
			}
		}
	}
	return n, nil
}

// seenAllRounds bounds Mark all seen: 20 rounds of 100 per kind covers a month of a busy store.
const seenAllRounds = 20

// Forget clears this person's own seen and looked marks, so every dot comes back (development only, to try Blinking
// Dot again; the route is not registered anywhere else).
func (s *Service) Forget(ctx context.Context, p Person) error {
	if err := s.q.ForgetMySeenNews(ctx, p.StaffID); err != nil {
		return fmt.Errorf("forget seen news: %w", err)
	}
	if err := s.q.ForgetMyLookedNews(ctx, p.StaffID); err != nil {
		return fmt.Errorf("forget looked news: %w", err)
	}
	return nil
}

// Purge removes seen rows older than twice the window (the daily clean up).
func (s *Service) Purge(ctx context.Context) (int64, error) {
	return s.q.PurgeNewsSeen(ctx)
}

func kindFor(name, role string, partner bool) (kind, error) {
	for _, k := range kinds {
		if k.name == name {
			if !auth.Allowed(role, partner, k.perm) {
				return kind{}, &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Your role cannot open this."}
			}
			return k, nil
		}
	}
	return kind{}, field("kind", "That kind of news is not one Mission Control knows.")
}

func tabFor(tab, role string, partner bool) bool {
	for _, k := range kinds {
		if k.tab == tab && auth.Allowed(role, partner, k.perm) {
			return true
		}
	}
	return false
}

func field(name, msg string) error {
	return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "Please check the request.", Fields: map[string]string{name: msg}}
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
	keys := make([]string, len(items))
	for i, it := range items {
		keys[i] = it.Key
	}
	seen, err := q.NewsSeenOf(ctx, dbq.NewsSeenOfParams{StaffID: a.staffID, Kind: "settlement_mismatch", ItemKeys: keys})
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
