package expenses

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Where an expense's GST credit stands (11d). Worked out from the bill, except seen and blocked by hand, which owners,
// admins and finance set. An expense without GST has none ("").
const (
	CreditBlocked     = "blocked"        // its category, its own eligibility, or by hand (gifts, samples, food, cabs)
	CreditNoGSTIN     = "no_gstin"       // the seller's GSTIN is missing, so there is no credit
	CreditReverse     = "reverse_charge" // claimed after paying the tax ourselves
	CreditWaitingBill = "waiting_bill"   // a recurring month with no bill number yet
	CreditWaiting     = "waiting"        // provisional: not yet seen in GSTR-2B
	CreditSeen        = "seen"           // seen in a month's GSTR-2B, set by hand
)

// Credit is where one expense's GST credit stands.
type Credit struct {
	State string `json:"state"`
	// ByHand says a person set it (seen, or blocked by hand), and SetByName who.
	ByHand    bool   `json:"by_hand"`
	SetByName string `json:"set_by_name"`
	// Month is the GSTR-2B month (2026-11) the bill was seen in.
	Month string `json:"month"`
}

// creditFacts are what the state is worked out from: the bill, and the mark a person set ("", seen or blocked).
type creditFacts struct {
	gst       int64
	eligible  bool
	gstin     string
	bill      string
	reverse   bool
	recurring bool
	mark      string
	month     pgtype.Date
	by        string
}

// creditOf works out the state. What the bill says comes first, so a mark set before the bill was changed (its GSTIN
// taken off, its category blocked) never claims more than the bill allows.
func creditOf(f creditFacts) Credit {
	switch {
	case f.gst <= 0:
		return Credit{}
	case !f.eligible:
		return Credit{State: CreditBlocked}
	case f.mark == CreditBlocked:
		return Credit{State: CreditBlocked, ByHand: true, SetByName: f.by}
	case f.gstin == "":
		return Credit{State: CreditNoGSTIN}
	case f.reverse:
		return Credit{State: CreditReverse}
	case f.mark == CreditSeen && f.month.Valid:
		return Credit{State: CreditSeen, ByHand: true, SetByName: f.by, Month: f.month.Time.Format("2006-01")}
	case f.recurring && f.bill == "":
		return Credit{State: CreditWaitingBill}
	default:
		return Credit{State: CreditWaiting}
	}
}

func gstSum(e Expense) int64 { return e.CGSTPaise + e.SGSTPaise + e.IGSTPaise + e.CessPaise }

// creditKey is what a mark set by hand was checked against: the bill, its day, its GST and whether it may be claimed.
func creditKey(gstin, bill, billDate, expenseDate string, gst int64, inputCredit string, reverse bool) string {
	if billDate == "" {
		billDate = expenseDate
	}
	return fmt.Sprintf("%s|%s|%s|%d|%s|%t", gstin, strings.ToUpper(bill), billDate, gst, inputCredit, reverse)
}

// creditWords is a state as the audit log says it.
func creditWords(c Credit) string {
	switch c.State {
	case CreditBlocked:
		if c.ByHand {
			return "Blocked by hand"
		}
		return "Blocked"
	case CreditNoGSTIN:
		return "No GSTIN"
	case CreditReverse:
		return "Reverse charge"
	case CreditWaitingBill:
		return "Waiting for the bill"
	case CreditWaiting:
		return "Waiting"
	case CreditSeen:
		t, _ := time.Parse("2006-01", c.Month)
		return "Seen in GSTR-2B for " + t.Format("Jan 2006")
	}
	return "No GST"
}

// CreditInput is a mark: seen (with the GSTR-2B month, 2026-11), blocked, or "" to take the mark off.
type CreditInput struct {
	State string `json:"state" validate:"max=10"`
	Month string `json:"month" validate:"max=7"`
}

var errCreditRole = problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and finance mark input credit.", nil)

// SetCredit marks one expense's credit by hand (owners, admins, finance) and answers the expense as it is now. The same
// mark twice changes nothing and writes no second audit row.
func (s *Service) SetCredit(ctx context.Context, a Actor, id string, in CreditInput) (Expense, error) {
	if !mayManage(a) {
		return Expense{}, errCreditRole
	}
	if !auth.IsUUID(id) {
		return Expense{}, errNotFound
	}
	var month pgtype.Date
	switch in.State {
	case CreditSeen:
		t, err := time.ParseInLocation("2006-01", in.Month, gst.IST)
		if err != nil {
			return Expense{}, fieldsProblem(map[string]string{"month": "Choose the GSTR-2B month the bill was seen in."})
		}
		month = day(t)
	case CreditBlocked, "":
	default:
		return Expense{}, fieldsProblem(map[string]string{"state": "Choose seen in GSTR-2B, blocked, or neither."})
	}
	var label string
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		// Two marks at once are taken one after the other: the row is locked first, then read in a statement of its own,
		// so the second sees the first's mark (a single locking read would see the mark as it was before the wait).
		if _, err := q.LockExpense(ctx, id); noRows(err) {
			return errNotFound
		} else if err != nil {
			return err
		}
		r, err := q.ExpenseCreditFacts(ctx, id)
		if err != nil {
			return err
		}
		if r.Status != "recorded" {
			return problem(http.StatusConflict, "DELETED", "This expense was deleted, so it has no credit to mark.", nil)
		}
		facts := creditFacts{gst: r.GstPaise, eligible: r.InputCredit == "eligible", gstin: r.VendorGstin, bill: r.BillNumber,
			reverse: r.ReverseCharge, recurring: r.Recurring, mark: r.CreditState, month: r.Gstr2bMonth, by: r.CreditBy}
		before := creditOf(facts)
		if err := creditAllowed(facts, in.State, month, r.Day, s.now()); err != nil {
			return err
		}
		// Compared as dates: the stored one comes back at midnight UTC, the chosen one at midnight IST.
		if in.State == r.CreditState && (in.State != CreditSeen || dayText(r.Gstr2bMonth) == dayText(month)) {
			return nil // already so
		}
		if in.State == "" {
			err = q.ClearExpenseCredit(ctx, id)
		} else {
			err = q.SetExpenseCredit(ctx, dbq.SetExpenseCreditParams{ExpenseID: id, State: in.State, Gstr2bMonth: month, SetBy: optional(uuidOrEmpty(a.ID)), SetByName: a.Name})
		}
		if err != nil {
			return fmt.Errorf("mark credit: %w", err)
		}
		facts.mark, facts.month, facts.by = in.State, month, a.Name
		after := creditOf(facts)
		label = fmt.Sprintf("%s GST from %s, %s", rupees(r.GstPaise), r.VendorName, creditWords(after))
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionExpenseCredit, Entity: audit.EntityExpense, EntityID: id,
			Before: map[string]any{"credit": creditWords(before)},
			After:  map[string]any{"credit": creditWords(after), "expense": fmt.Sprintf("%s GST to %s", rupees(r.GstPaise), r.VendorName)}})
	})
	if err != nil {
		return Expense{}, err
	}
	if label != "" {
		slog.InfoContext(ctx, fmt.Sprintf("Input credit marked by %s: %s", a.Name, label), "expense", id)
	}
	return s.Get(ctx, a, id)
}

// creditAllowed refuses a mark the bill cannot carry: no GST, blocked by its category, a missing GSTIN or reverse charge
// (seen only), or a GSTR-2B month before the bill's or one not out yet. Taking a mark off is always allowed.
func creditAllowed(f creditFacts, state string, month, billDay pgtype.Date, now time.Time) error {
	if state == "" {
		return nil
	}
	f.mark = ""
	base := creditOf(f)
	switch {
	case base.State == "":
		return problem(http.StatusUnprocessableEntity, "NO_GST", "This expense has no GST, so there is no credit to mark.", nil)
	case base.State == CreditBlocked:
		return problem(http.StatusUnprocessableEntity, "CREDIT_BLOCKED", "Its category already blocks the credit. Change the category to claim it.", nil)
	case state == CreditBlocked:
		return nil
	case base.State == CreditNoGSTIN:
		return problem(http.StatusUnprocessableEntity, "NO_GSTIN", "Add the seller's GSTIN to the expense first. GSTR-2B lists bills by it.", nil)
	case base.State == CreditReverse:
		return problem(http.StatusUnprocessableEntity, "REVERSE_CHARGE", "A reverse charge bill is claimed after paying its tax, not from GSTR-2B.", nil)
	}
	first := time.Date(billDay.Time.Year(), billDay.Time.Month(), 1, 0, 0, 0, 0, gst.IST)
	switch {
	case month.Time.After(latest2B(now)):
		return fieldsProblem(map[string]string{"month": "That month's GSTR-2B is not out yet. It comes out on the 14th of the next month."})
	case month.Time.Before(first):
		return fieldsProblem(map[string]string{"month": "A bill shows up in the GSTR-2B of its own month or a later one."})
	}
	return nil
}

// latest2B is the first day of the newest GSTR-2B out: a month's comes out on the 14th of the next month (IST).
func latest2B(now time.Time) time.Time {
	t := now.In(gst.IST)
	back := -2
	if t.Day() >= 14 {
		back = -1
	}
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, gst.IST).AddDate(0, back, 0)
}

func uuidOrEmpty(id string) string {
	if auth.IsUUID(id) {
		return id
	}
	return ""
}

// CreditLine is one bill with GST in the month.
type CreditLine struct {
	ID           string `json:"id"`
	Day          string `json:"day"`
	VendorName   string `json:"vendor_name"`
	BillNumber   string `json:"bill_number"`
	CategoryName string `json:"category_name"`
	GSTPaise     int64  `json:"gst_paise"`
	Credit       Credit `json:"credit"`
}

// CreditMonth is a month's input credit: what may be claimed (seen in GSTR-2B), what waits, what is blocked, each bill
// with its state, and the GST on Razorpay's fees that month (one line, waiting for Razorpay's invoice).
type CreditMonth struct {
	Month          string       `json:"month"`
	ClaimablePaise int64        `json:"claimable_paise"`
	WaitingPaise   int64        `json:"waiting_paise"`
	BlockedPaise   int64        `json:"blocked_paise"`
	RazorpayPaise  int64        `json:"razorpay_paise"`
	Lines          []CreditLine `json:"lines"`
}

// CreditMonth answers a month (2026-11, this month when empty) by the bill's date. Owners, admins and finance only:
// a partner with another role sees the state on their own expenses.
func (s *Service) CreditMonth(ctx context.Context, a Actor, month string) (CreditMonth, error) {
	if !auth.Can(a.Role, auth.PermExpensesView) {
		return CreditMonth{}, problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and finance see the month's input credit.", nil)
	}
	m, from, to := monthRange(month, s.now())
	rows, err := s.q.CreditMonthLines(ctx, dbq.CreditMonthLinesParams{FromDate: day(from), ToDate: day(to)})
	if err != nil {
		return CreditMonth{}, fmt.Errorf("read the month's credit: %w", err)
	}
	out := CreditMonth{Month: m, Lines: make([]CreditLine, 0, len(rows))}
	for _, r := range rows {
		c := creditOf(creditFacts{gst: r.GstPaise, eligible: r.InputCredit == "eligible", gstin: r.VendorGstin, bill: r.BillNumber,
			reverse: r.ReverseCharge, recurring: r.Recurring, mark: r.CreditState, month: r.Gstr2bMonth, by: r.CreditBy})
		switch c.State {
		case CreditSeen:
			out.ClaimablePaise += r.GstPaise
		case CreditBlocked, CreditNoGSTIN:
			out.BlockedPaise += r.GstPaise
		default:
			out.WaitingPaise += r.GstPaise
		}
		out.Lines = append(out.Lines, CreditLine{ID: r.ID, Day: dayText(r.Day), VendorName: r.VendorName, BillNumber: r.BillNumber,
			CategoryName: r.CategoryName, GSTPaise: r.GstPaise, Credit: c})
	}
	fees, err := s.q.PayoutMonth(ctx, dbq.PayoutMonthParams{FromAt: from, ToAt: to.AddDate(0, 0, 1)})
	if err != nil {
		return CreditMonth{}, fmt.Errorf("read Razorpay's fee GST: %w", err)
	}
	out.RazorpayPaise = fees.TaxPaise
	out.WaitingPaise += fees.TaxPaise
	return out, nil
}
