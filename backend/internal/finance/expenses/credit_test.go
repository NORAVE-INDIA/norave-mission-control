package expenses

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func TestCreditOf(t *testing.T) {
	nov := pgtype.Date{Time: d(2026, time.November, 1), Valid: true}
	ok := creditFacts{gst: 1800, eligible: true, gstin: "03ABCDE1234F1Z5", bill: "INV-1"}
	with := func(f func(*creditFacts)) creditFacts { c := ok; f(&c); return c }
	for _, c := range []struct {
		name string
		in   creditFacts
		want Credit
	}{
		{"no GST, no state", with(func(c *creditFacts) { c.gst = 0 }), Credit{}},
		{"a bill with everything waits for GSTR-2B", ok, Credit{State: CreditWaiting}},
		{"its category blocks it", with(func(c *creditFacts) { c.eligible = false; c.mark = CreditSeen; c.month = nov }), Credit{State: CreditBlocked}},
		{"blocked by hand", with(func(c *creditFacts) { c.mark = CreditBlocked; c.by = "Asha" }), Credit{State: CreditBlocked, ByHand: true, SetByName: "Asha"}},
		{"no GSTIN beats a seen mark", with(func(c *creditFacts) { c.gstin = ""; c.mark = CreditSeen; c.month = nov }), Credit{State: CreditNoGSTIN}},
		{"reverse charge", with(func(c *creditFacts) { c.reverse = true }), Credit{State: CreditReverse}},
		{"seen in November", with(func(c *creditFacts) { c.mark = CreditSeen; c.month = nov; c.by = "Asha" }),
			Credit{State: CreditSeen, ByHand: true, SetByName: "Asha", Month: "2026-11"}},
		{"a recurring month without a bill number", with(func(c *creditFacts) { c.recurring = true; c.bill = "" }), Credit{State: CreditWaitingBill}},
		{"a recurring month with its bill number waits", with(func(c *creditFacts) { c.recurring = true }), Credit{State: CreditWaiting}},
	} {
		if got := creditOf(c.in); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	if got := creditWords(Credit{State: CreditSeen, Month: "2026-11"}); got != "Seen in GSTR-2B for Nov 2026" {
		t.Errorf("words: %q", got)
	}
}

func TestCreditAllowed(t *testing.T) {
	now := d(2026, time.December, 20)
	ok := creditFacts{gst: 1800, eligible: true, gstin: "03ABCDE1234F1Z5", bill: "INV-1"}
	month := func(m time.Month) pgtype.Date { return pgtype.Date{Time: d(2026, m, 1), Valid: true} }
	billOct := pgtype.Date{Time: d(2026, time.October, 20), Valid: true}
	with := func(f func(*creditFacts)) creditFacts { c := ok; f(&c); return c }
	for _, c := range []struct {
		name  string
		f     creditFacts
		state string
		month pgtype.Date
		code  string // "" allowed; else the problem code
	}{
		{"seen in the bill's own month", ok, CreditSeen, month(time.October), ""},
		{"seen in last month after the 14th", ok, CreditSeen, month(time.November), ""},
		{"this month's GSTR-2B is not out", ok, CreditSeen, month(time.December), "VALIDATION"},
		{"before the bill's month", ok, CreditSeen, month(time.September), "VALIDATION"},
		{"no GST", with(func(c *creditFacts) { c.gst = 0 }), CreditBlocked, pgtype.Date{}, "NO_GST"},
		{"the category already blocks it", with(func(c *creditFacts) { c.eligible = false }), CreditBlocked, pgtype.Date{}, "CREDIT_BLOCKED"},
		{"block one without a GSTIN", with(func(c *creditFacts) { c.gstin = "" }), CreditBlocked, pgtype.Date{}, ""},
		{"seen needs a GSTIN", with(func(c *creditFacts) { c.gstin = "" }), CreditSeen, month(time.November), "NO_GSTIN"},
		{"reverse charge is not from GSTR-2B", with(func(c *creditFacts) { c.reverse = true }), CreditSeen, month(time.November), "REVERSE_CHARGE"},
		{"a seen mark moved to another month", with(func(c *creditFacts) { c.mark = CreditSeen; c.month = month(time.October) }), CreditSeen, month(time.November), ""},
		{"blocked by hand, then seen", with(func(c *creditFacts) { c.mark = CreditBlocked }), CreditSeen, month(time.November), ""},
		{"taking a mark off always works", with(func(c *creditFacts) { c.gst = 0 }), "", pgtype.Date{}, ""},
	} {
		err := creditAllowed(c.f, c.state, c.month, billOct, now)
		if c.name == "seen in last month after the 14th" {
			var p *httpapi.Problem
			if err := creditAllowed(c.f, c.state, c.month, billOct, d(2026, time.December, 13)); !errors.As(err, &p) || p.Fields["month"] == "" {
				t.Errorf("before the 14th last month's GSTR-2B is not out: %v", err)
			}
		}
		var p *httpapi.Problem
		switch {
		case c.code == "" && err != nil:
			t.Errorf("%s: refused: %v", c.name, err)
		case c.code != "" && (!errors.As(err, &p) || p.Code != c.code):
			t.Errorf("%s: got %v, want %s", c.name, err, c.code)
		}
	}
}
