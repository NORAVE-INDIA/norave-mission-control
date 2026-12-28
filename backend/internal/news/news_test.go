package news

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Every kind can be stored (the table's checks), names a permission the owner has, and is listed once.
func TestKindsRegistry(t *testing.T) {
	nameRe, tabRe := regexp.MustCompile(`^[a-z_]{1,40}$`), regexp.MustCompile(`^/[a-z/-]{1,60}$`)
	seen := map[string]bool{}
	for _, k := range kinds {
		if !nameRe.MatchString(k.name) || !tabRe.MatchString(k.tab) {
			t.Errorf("%q on %q does not fit the news tables", k.name, k.tab)
		}
		if seen[k.name] {
			t.Errorf("%s is listed twice", k.name)
		}
		seen[k.name] = true
		if !auth.Can(auth.RoleOwner, k.perm) {
			t.Errorf("%s needs %q, which the owner does not have", k.name, k.perm)
		}
		if k.read == nil {
			t.Errorf("%s cannot be read", k.name)
		}
	}
}

// A role only reaches the news its screens show: complaints are for owners, admins, operations and finance.
func TestNewsFollowsTheRole(t *testing.T) {
	for _, c := range []struct {
		role            string
		orders, tickets bool
	}{
		{auth.RoleOwner, true, true}, {auth.RoleAdmin, true, true}, {auth.RoleOperations, true, true},
		{auth.RoleFinance, true, true}, {auth.RoleEditor, true, false}, {auth.RoleViewer, true, false},
	} {
		if got := tabFor("/orders", c.role, false); got != c.orders {
			t.Errorf("%s orders tab = %v, want %v", c.role, got, c.orders)
		}
		if got := tabFor("/complaints", c.role, false); got != c.tickets {
			t.Errorf("%s complaints tab = %v, want %v", c.role, got, c.tickets)
		}
		_, err := kindFor("ticket_opened", c.role, false)
		if forbidden := status(err) == http.StatusForbidden; forbidden == c.tickets {
			t.Errorf("%s ticket_opened: %v", c.role, err)
		}
	}
	if tabFor("/vault", auth.RoleOwner, false) {
		t.Error("a tab without news is accepted")
	}
}

// Marking seen refuses a kind nobody knows, no items, too many and items that are not ids, before touching the
// database (the service has none here).
func TestSeenChecksItsInput(t *testing.T) {
	s := &Service{}
	owner := Person{StaffID: "x", Role: auth.RoleOwner}
	for name, c := range map[string]struct {
		kind string
		keys []string
	}{
		"unknown kind": {"vault_opened", []string{"a"}},
		"no items":     {"order_paid", nil},
		"too many":     {"order_paid", make([]string, MaxKeys+1)},
		"not an id":    {"order_paid", []string{"a'; drop"}},
	} {
		err := s.Seen(context.Background(), owner, c.kind, c.keys)
		if status(err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: %v, want a 422", name, err)
		}
	}
	if err := s.Seen(context.Background(), Person{Role: auth.RoleViewer}, "shopper_wrote", []string{"1"}); status(err) != http.StatusForbidden {
		t.Errorf("viewer marking a ticket: %v, want 403", err)
	}
	if err := s.Looked(context.Background(), owner, "/vault"); err == nil || !strings.Contains(err.Error(), "VALIDATION") {
		t.Errorf("looked at a tab without news: %v", err)
	}
}

func status(err error) int {
	var p *httpapi.Problem
	if errors.As(err, &p) {
		return p.Status
	}
	return 0
}

// Each role gets the BD-3 kinds of the screens it may open, and nothing it cannot act on or see.
func TestEveryRoleGetsItsKinds(t *testing.T) {
	want := map[string][]string{
		auth.RoleOperations: {"return_asked", "ticket_clock", "parcel_problem", "parcel_long", "parcel_back", "address_check", "pickup_failed", "return_arrived", "stock_low", "batch_milestone", "batch_clock", "amazon_difference", "list_joins", "po_late", "task_assigned", "campaign_live", "campaign_email_sent", "campaigns_held", "store_design", "season_look", "womens_side"},
		auth.RoleFinance:    {"ticket_clock", "parcel_problem", "parcel_long", "parcel_back", "stock_low", "batch_milestone", "batch_clock", "refund_made", "refund_failed", "amazon_difference", "gst_due", "settlement_mismatch", "po_late", "bis_expiry", "task_assigned", "store_design", "season_look", "womens_side"},
		auth.RoleEditor:     {"parcel_problem", "parcel_long", "parcel_back", "stock_low", "batch_milestone", "batch_clock", "amazon_difference", "task_assigned", "share_opened", "campaign_live", "campaign_email_sent", "campaigns_held", "store_design", "season_look", "womens_side", "review_new", "live_no_category"},
		auth.RoleViewer:     {"parcel_problem", "parcel_long", "parcel_back", "stock_low", "batch_milestone", "batch_clock", "amazon_difference", "task_assigned", "campaign_live", "campaign_email_sent", "campaigns_held", "store_design", "season_look", "womens_side"},
	}
	bd3 := []string{"season_stays", "return_asked", "ticket_clock", "parcel_problem", "parcel_long", "parcel_back", "stock_low", "batch_milestone", "batch_clock", "refund_made", "refund_failed", "store_call_failed", "amazon_difference", "list_joins", "gst_due", "sign_in_locked", "people_forgotten", "code_nearly_used", "creator_code_used", "settlement_mismatch", "po_late", "bis_expiry", "task_assigned", "job_failed", "job_failed_quiet", "scheduler_stopped", "share_opened", "app_connected", "app_blocked", "campaign_live", "campaign_email_sent", "campaigns_held", "campaigns_stopped", "store_design", "season_look", "womens_side", "address_check", "pickup_failed", "return_arrived", "review_new", "live_no_category", "waiting_by_phone"}
	for role, kindsWanted := range want {
		for _, name := range bd3 {
			_, err := kindFor(name, role, false)
			if got, wanted := err == nil, slices.Contains(kindsWanted, name); got != wanted {
				t.Errorf("%s gets %s = %v, want %v", role, name, got, wanted)
			}
		}
	}
	for _, name := range bd3 {
		if _, err := kindFor(name, auth.RoleOwner, false); err != nil {
			t.Errorf("owner cannot get %s: %v", name, err)
		}
	}
	// A look left on past its time is for the people who can take it down (W6).
	if _, err := kindFor("season_stays", auth.RoleAdmin, false); err != nil {
		t.Errorf("admin cannot get season_stays: %v", err)
	}
	// A locked sign in is for the people who manage the team (opening check 2, S14b).
	if _, err := kindFor("sign_in_locked", auth.RoleAdmin, false); err != nil {
		t.Errorf("admin cannot get sign_in_locked: %v", err)
	}
	// Apps connected by MCP, and one cut off for a copied sign in, are for the people who see the team (Phase 18).
	for _, k := range []string{"app_connected", "app_blocked"} {
		if _, err := kindFor(k, auth.RoleAdmin, false); err != nil {
			t.Errorf("admin cannot get %s: %v", k, err)
		}
	}
	// Codes nearly used up and creators' codes used are for the people who change codes (Phase 7e).
	for _, k := range []string{"code_nearly_used", "creator_code_used"} {
		if _, err := kindFor(k, auth.RoleAdmin, false); err != nil {
			t.Errorf("admin cannot get %s: %v", k, err)
		}
	}
	// Worker jobs that failed and a stopped scheduler are for owners and admins (Phase 13a1).
	for _, k := range []string{"job_failed", "job_failed_quiet", "scheduler_stopped"} {
		if _, err := kindFor(k, auth.RoleAdmin, false); err != nil {
			t.Errorf("admin cannot get %s: %v", k, err)
		}
	}
	// A shared link opened is for the people who make links: owners, admins and editors (Phase 17c).
	if _, err := kindFor("share_opened", auth.RoleAdmin, false); err != nil {
		t.Errorf("admin cannot get share_opened: %v", err)
	}
	// Campaign emails stopped (a refused key) is for the people who send them: owners and admins (15f).
	if _, err := kindFor("campaigns_stopped", auth.RoleAdmin, false); err != nil {
		t.Errorf("admin cannot get campaigns_stopped: %v", err)
	}
	// A customer asked to be forgotten is for owners and admins only (Phase 6c): operations sees People, not this.
	if _, err := kindFor("people_forgotten", auth.RoleAdmin, false); err != nil {
		t.Errorf("admin cannot get people_forgotten: %v", err)
	}
}

// Last month's returns are news from five days before each due day to the day, keyed by return and month.
func TestDueReturns(t *testing.T) {
	at := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 10, 0, 0, 0, ist) }
	long := at(time.January, 1)
	for name, c := range map[string]struct {
		now  time.Time
		keys []string
	}{
		"too early":         {at(time.December, 6), nil},
		"GSTR-1 window":     {at(time.December, 7), []string{"gstr1-2026-11"}},
		"GSTR-1 due day":    {at(time.December, 12), []string{"gstr1-2026-11"}},
		"between":           {at(time.December, 13), nil},
		"GSTR-3B window":    {at(time.December, 15), []string{"gstr3b-2026-11"}},
		"after both":        {at(time.December, 21), nil},
		"January, December": {at(time.January, 20).AddDate(1, 0, 0), []string{"gstr3b-2026-12"}},
	} {
		got := []string{}
		for _, it := range dueReturns(c.now, long) {
			got = append(got, it.Key)
			if !keyRe.MatchString(it.Key) || strings.Contains(it.Line, "—") {
				t.Errorf("%s: %q / %q cannot be stored or shown", name, it.Key, it.Line)
			}
		}
		if !slices.Equal(got, c.keys) && (len(got) != 0 || len(c.keys) != 0) {
			t.Errorf("%s: %v, want %v", name, got, c.keys)
		}
	}
	if it := dueReturns(at(time.December, 7), long); it[0].Line != "GSTR-1 for November is due by 12 Dec" || it[0].Row != "2026-11" {
		t.Errorf("line %q row %q", it[0].Line, it[0].Row)
	}
	if got := dueReturns(at(time.December, 9), at(time.December, 9)); len(got) != 1 || got[0].Key != "gstr1-2026-11" {
		t.Errorf("a member who joined inside the window should still get the return falling due: %v", got)
	}
	if len(dueReturns(at(time.December, 15), at(time.December, 13))) != 1 {
		t.Error("joined after GSTR-1 was due: only GSTR-3B is news")
	}
}

// Phase 9d: expense shares are for whoever may see expenses: owner, admin and finance by role, any other role only
// as a partner (the query then finds only the person's own shares).
func TestExpenseShareKind(t *testing.T) {
	for _, c := range []struct {
		role    string
		partner bool
		want    bool
	}{
		{auth.RoleOwner, false, true}, {auth.RoleFinance, false, true}, {auth.RoleEditor, false, false},
		{auth.RoleEditor, true, true}, {auth.RoleViewer, false, false}, {auth.RoleViewer, true, true},
	} {
		// Phase 11c: the recurring kinds go to the same people (the queries then keep a partner to their own).
		for _, k := range []string{"expense_share", "recurring_added", "recurring_paused"} {
			if _, err := kindFor(k, c.role, c.partner); (err == nil) != c.want {
				t.Errorf("%s partner %v gets %s = %v, want %v", c.role, c.partner, k, err == nil, c.want)
			}
		}
		if got := tabFor("/expenses", c.role, c.partner); got != c.want {
			t.Errorf("%s partner %v sees the Expenses tab's news = %v, want %v", c.role, c.partner, got, c.want)
		}
	}
}

// Phase 19a: the line names which store people now see and who published it, in plain words.
func TestStoreDesignLine(t *testing.T) {
	for _, c := range []struct{ design, who, want string }{
		{"team", "Simran", "Team devices now see the new store, published by Simran"},
		{"everyone", "", "Everyone now sees the new store"},
		{"current", "Harman", "Everyone sees today's store again, published by Harman"},
	} {
		if got := storeDesignLine(c.design, c.who); got != c.want || strings.Contains(got, "—") {
			t.Errorf("storeDesignLine(%q, %q) = %q", c.design, c.who, got)
		}
	}
	if _, err := kindFor("store_design", auth.RoleAdmin, false); err != nil {
		t.Errorf("admin cannot get store_design: %v", err)
	}
}

// H2: the line names who sees the women's side and who published it.
func TestWomensSideLine(t *testing.T) {
	for _, c := range []struct{ state, who, want string }{
		{"team", "Simran", "Team devices now see the women's side, published by Simran"},
		{"everyone", "", "The women's side is open to everyone"},
		{"off", "Harman", "The women's side is closed, published by Harman"},
	} {
		if got := womensSideLine(c.state, c.who); got != c.want {
			t.Errorf("womensSideLine(%q, %q) = %q", c.state, c.who, got)
		}
	}
}

// W2: the line says what the season now does and who published it, in plain words.
func TestSeasonLookLine(t *testing.T) {
	for _, c := range []struct {
		look      string
		onlyDates bool
		who, want string
	}{
		{"christmas", false, "Simran", "The Christmas look is switched on, published by Simran"},
		{"new_year", false, "", "The New Year look is switched on"},
		{"dates", false, "Harman", "The store's Christmas and New Year looks now follow their dates, published by Harman"},
		{"dates", true, "Harman", "The season's dates moved, published by Harman"},
		{"off", false, "Simran", "The season's look is off and the everyday store is back, published by Simran"},
	} {
		if got := seasonLookLine(c.look, c.onlyDates, c.who); got != c.want {
			t.Errorf("seasonLookLine(%q, %v, %q) = %q", c.look, c.onlyDates, c.who, got)
		}
	}
}

func TestPaidLine(t *testing.T) {
	for _, tt := range []struct {
		reserved, gift bool
		want           string
	}{
		{false, false, "New order NRV-1042"},
		{true, false, "New reservation NRV-1042"},
		{false, true, "New order NRV-1042, a gift"},
		{true, true, "New reservation NRV-1042, a gift"},
	} {
		if got := paidLine("NRV-1042", tt.reserved, tt.gift); got != tt.want {
			t.Errorf("%v %v: %q, want %q", tt.reserved, tt.gift, got, tt.want)
		}
	}
}
