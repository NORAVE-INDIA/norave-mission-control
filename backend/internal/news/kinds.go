package news

// The kinds of news: each kind's permission, tab, part, loudness and query, and the helpers that word their lines.

import (
	"context"
	"fmt"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// kinds is the registry: every feature that creates something the team should notice adds its kind here (the
// Blinking Dot rule), with its permission, tab, part and a test.
var kinds = []kind{
	{name: "order_paid", perm: auth.PermOrdersView, tab: "/orders", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsOrdersPaid(ctx, dbq.NewsOrdersPaidParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: paidLine(r.Number, r.Reserved, r.Gift), At: r.At})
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
	// A shopper asked to return or exchange pieces (5b2): for the people who answer it (owners, admins, operations).
	{name: "return_asked", perm: auth.PermOrdersFulfil, tab: "/orders", part: "return-request", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsReturnsAsked(ctx, dbq.NewsReturnsAskedParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			line := "Return asked on " + r.Number
			if r.Exchange {
				line = "Exchange asked on " + r.Number
			}
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: line, At: r.At})
		}
		return out, err
	}},
	{name: "ticket_opened", perm: auth.PermSupportView, tab: "/complaints", part: "messages", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsTicketsOpened(ctx, dbq.NewsTicketsOpenedParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			line := "Help asked, " + r.Number + " on " + r.OrderNumber
			if r.OrderNumber == "" {
				line = "Question asked, " + r.Number
			}
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: line, At: r.At})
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
	// The address check before dispatch (5a1): only the people who pack and dispatch can put it right.
	{name: "address_check", perm: auth.PermOrdersFulfil, tab: "/orders", part: "address", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsAddressChecks(ctx, dbq.NewsAddressChecksParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "Address needs a look before dispatch, " + r.Number, At: r.At})
		}
		return out, err
	}},
	// A return reached us and nobody checked a piece of it in yet (5b4): quiet, for the people who check it.
	{name: "return_arrived", perm: auth.PermOrdersFulfil, tab: "/orders", part: "return-request", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsReturnsArrived(ctx, dbq.NewsReturnsArrivedParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "A return reached us, " + r.Number, At: r.At})
		}
		return out, err
	}},
	// A review written or changed waits for the team (Phase 8b): quiet, for the people who approve, hide and reply.
	{name: "review_new", perm: auth.PermReviewsManage, tab: "/reviews", part: "review", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsReviewsWaiting(ctx, dbq.NewsReviewsWaitingParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "A review waits to be read, " + r.Number, At: r.At})
		}
		return out, err
	}},
	{name: "pickup_failed", perm: auth.PermOrdersFulfil, tab: "/orders", part: "parcel", loud: true, read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsPickupsFailed(ctx, dbq.NewsPickupsFailedParams{Since: a.since, WithTest: a.withTest, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Part: r.Part, Line: "A pickup was not booked, " + r.Number, At: r.At})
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
	// G5: a piece or size can be bought, and people who left only a number still wait to be told. Owners and admins, who
	// can read the numbers and mark the list told; loud, as nobody else will tell them. Worked out on read.
	{name: "waiting_by_phone", perm: auth.PermPeopleManage, tab: "/lists", part: "phone", loud: true, read: waitingByPhone},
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
	// A campaign went live (15b): quiet, for everyone who sees Campaigns, from its first day.
	{name: "campaign_live", perm: auth.PermCampaignsView, tab: "/campaigns", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsCampaignLive(ctx, dbq.NewsCampaignLiveParams{Now: a.now, Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "The campaign " + r.Title + " went live", At: r.At})
		}
		return out, err
	}},
	// A campaign email the store took (15d): quiet, for everyone who sees Campaigns, on the campaign's card.
	{name: "campaign_email_sent", perm: auth.PermCampaignsView, tab: "/campaigns", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsCampaignEmailSent(ctx, dbq.NewsCampaignEmailSentParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: r.RowID, Line: "The email " + r.Subject + " of " + r.Title + " started going out", At: r.At})
		}
		return out, err
	}},
	// The store's send run held (15f), on the Journeys tab's sending line: quiet for everyone who sees Campaigns when
	// the day's share is used and emails still wait; loud for owners and admins when the email service refused the key
	// or is not set up, as nothing goes until someone fixes it.
	{name: "campaigns_held", perm: auth.PermCampaignsView, tab: "/campaigns", part: SendingPart, read: campaignsHeld("campaigns_held", []string{"held: daily_share", "held: day_used_up"}, true, "Campaign emails wait for tomorrow: today's share is used")},
	{name: "campaigns_stopped", perm: auth.PermCampaignsSend, tab: "/campaigns", part: SendingPart, loud: true, read: campaignsHeld("campaigns_stopped", []string{"held: sender_down", "held: not_set_up"}, false, "Campaign emails stopped: the email service refused the key or is not set up")},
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
	// Phase 19a: the store design switch moved in a published site. Every role, on the switch in Site content.
	{name: "store_design", perm: auth.PermContentView, tab: "/site", part: "design", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsStoreDesign(ctx, dbq.NewsStoreDesignParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: "design", Line: storeDesignLine(r.Design, r.FullName), At: r.At})
		}
		return out, err
	}},
	// W2: the season's look turned on or off, or its dates moved, in a published site. Every role, on the Season part.
	{name: "season_look", perm: auth.PermContentView, tab: "/site", part: "season", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsSeasonLook(ctx, dbq.NewsSeasonLookParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: "season", Line: seasonLookLine(r.Look, r.OnlyDates, r.FullName), At: r.At})
		}
		return out, err
	}},
	// H2: the women's side opened, closed or put on for the team in a published site. Every role, on its part of the site.
	{name: "womens_side", perm: auth.PermContentView, tab: "/site", part: "women", read: func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error) {
		rows, err := q.NewsWomensSide(ctx, dbq.NewsWomensSideParams{Since: a.since, StaffID: a.staffID})
		out := make([]Item, 0, len(rows))
		for _, r := range rows {
			out = append(out, Item{Key: r.ItemKey, Row: "women", Line: womensSideLine(r.State, r.FullName), At: r.At})
		}
		return out, err
	}},
	// W6: a look put on by hand is still on past its time. Owners and admins, who take it down; loud, as every shopper
	// sees Christmas in January until someone does. Worked out on read; by its dates a look leaves by itself.
	{name: "season_stays", perm: auth.PermStoreDesign, tab: "/site", part: "season", loud: true, read: seasonStays},
	// E1d: a link on the live site leads to a page no longer on the store. Owners, admins and editors, who can fix it;
	// loud, as shoppers land on a missing page until it is fixed. Worked out on read.
	{name: "site_link_broken", perm: auth.PermContentEdit, tab: "/site", part: "links", loud: true, read: siteLinkBroken},
	// E3c: a live product in no category on the store. Owners, admins and editors, who put it in one; quiet, the
	// piece still sells by search and links. On its Where it shows panel. Worked out on read.
	{name: "live_no_category", perm: auth.PermCatalogManage, tab: "/products", part: "categories", read: liveNoCategory},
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

// storeDesignLine says which store people now see and who published it.
func storeDesignLine(design, who string) string {
	what := map[string]string{"team": "Team devices now see the new store", "everyone": "Everyone now sees the new store"}[design]
	if what == "" {
		what = "Everyone sees today's store again"
	}
	if who == "" {
		return what
	}
	return what + ", published by " + who
}

// womensSideLine says who now sees the women's side and who published it.
func womensSideLine(state, who string) string {
	what := map[string]string{"team": "Team devices now see the women's side", "everyone": "The women's side is open to everyone"}[state]
	if what == "" {
		what = "The women's side is closed"
	}
	if who == "" {
		return what
	}
	return what + ", published by " + who
}

// seasonLookLine says what the season now does on the store and who published it.
func seasonLookLine(look string, onlyDates bool, who string) string {
	what := map[string]string{"christmas": "The Christmas look is switched on", "new_year": "The New Year look is switched on",
		"dates": "The store's Christmas and New Year looks now follow their dates"}[look]
	switch {
	case onlyDates:
		what = "The season's dates moved"
	case what == "":
		what = "The season's look is off and the everyday store is back"
	}
	if who == "" {
		return what
	}
	return what + ", published by " + who
}

// paidLine is the news line of a paid order: a reservation when it holds a pre-order piece, and said to be a gift (U7).
func paidLine(number string, reserved, gift bool) string {
	line := "New order " + number
	if reserved {
		line = "New reservation " + number
	}
	if gift {
		line += ", a gift"
	}
	return line
}
