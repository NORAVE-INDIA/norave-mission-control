package expenses

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Recurring costs (Phase 11, step 11c): a cost that comes every month, added as an expense by itself on its day.
// Plan: norave-workspace/08-strategy/tech/PHASE-11-COSTS-PLAN.md.

// recurringTag marks an expense the worker adds: its recurring cost and the month (first day) it is for.
type recurringTag struct {
	id    string
	month time.Time
}

func (t *recurringTag) costID() *string {
	if t == nil {
		return nil
	}
	return &t.id
}

func (t *recurringTag) monthDay() pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	return day(t.month)
}

// RecurringInput is a recurring cost as typed. Version is the one the editor read (0 for a new one). EndsOn may be empty.
type RecurringInput struct {
	Version       int    `json:"version" validate:"min=0,max=1000000"`
	VendorName    string `json:"vendor_name" validate:"max=500"`
	VendorGSTIN   string `json:"vendor_gstin" validate:"max=40"`
	VendorID      string `json:"vendor_id" validate:"max=40"`
	CategoryID    string `json:"category_id" validate:"max=40"`
	Description   string `json:"description" validate:"max=2000"`
	PaymentMode   string `json:"payment_mode" validate:"max=10"`
	PaidBy        string `json:"paid_by" validate:"max=10"`
	PaidByPartner string `json:"paid_by_partner" validate:"max=40"`
	TaxablePaise  int64  `json:"taxable_paise"`
	CGSTPaise     int64  `json:"cgst_paise"`
	SGSTPaise     int64  `json:"sgst_paise"`
	IGSTPaise     int64  `json:"igst_paise"`
	CessPaise     int64  `json:"cess_paise"`
	TotalPaise    int64  `json:"total_paise"`
	DayOfMonth    int    `json:"day_of_month"`
	StartsOn      string `json:"starts_on" validate:"max=10"`
	EndsOn        string `json:"ends_on" validate:"max=10"`
}

// Recurring is one recurring cost as the list shows it. State is active, paused or ended; PauseReason is set when it
// paused itself. LastMonth is the last month added (2026-12), empty before the first.
type Recurring struct {
	ID            string     `json:"id"`
	VendorName    string     `json:"vendor_name"`
	VendorGSTIN   string     `json:"vendor_gstin"`
	VendorID      string     `json:"vendor_id"`
	CategoryID    string     `json:"category_id"`
	CategoryName  string     `json:"category_name"`
	Description   string     `json:"description"`
	PaymentMode   string     `json:"payment_mode"`
	PaidBy        string     `json:"paid_by"`
	PaidByPartner string     `json:"paid_by_partner"`
	PaidByName    string     `json:"paid_by_name"`
	TaxablePaise  int64      `json:"taxable_paise"`
	CGSTPaise     int64      `json:"cgst_paise"`
	SGSTPaise     int64      `json:"sgst_paise"`
	IGSTPaise     int64      `json:"igst_paise"`
	CessPaise     int64      `json:"cess_paise"`
	TotalPaise    int64      `json:"total_paise"`
	DayOfMonth    int        `json:"day_of_month"`
	StartsOn      string     `json:"starts_on"`
	EndsOn        string     `json:"ends_on"`
	NextDue       string     `json:"next_due"`
	State         string     `json:"state"`
	PausedAt      *time.Time `json:"paused_at"`
	PauseReason   string     `json:"pause_reason"`
	LastMonth     string     `json:"last_month"`
	Version       int        `json:"version"`
	UpdatedByName string     `json:"updated_by_name"`
	UpdatedAt     time.Time  `json:"updated_at"`
	// CanChange says whether the person asking may change, pause or end it.
	CanChange bool `json:"can_change"`
}

// RecurringList is every recurring cost.
type RecurringList struct {
	Items []Recurring `json:"items"`
}

// recurringActor is who adds the months: the expense says it was made by "Recurring".
var recurringActor = Actor{Name: "Recurring"}

// dueIn is the day a cost paid on day dom falls in a month: the month's last day when the month is shorter.
func dueIn(y int, m time.Month, dom int) time.Time {
	if last := time.Date(y, m+1, 0, 0, 0, 0, 0, gst.IST).Day(); dom > last {
		dom = last
	}
	return time.Date(y, m, dom, 0, 0, 0, 0, gst.IST)
}

// firstDue is the first due day on or after from.
func firstDue(from time.Time, dom int) time.Time {
	if d := dueIn(from.Year(), from.Month(), dom); !d.Before(from) {
		return d
	}
	return dueIn(from.Year(), from.Month()+1, dom)
}

// nextDue is the first due day on or after the later of today and the start, or nil when that is past the end: a start
// in the past begins from the next due day and never adds the months before.
func nextDue(today, starts time.Time, ends *time.Time, dom int) *time.Time {
	from := today
	if starts.After(today) {
		from = starts
	}
	d := firstDue(from, dom)
	if ends != nil && d.After(*ends) {
		return nil
	}
	return &d
}

func dateOf(p *time.Time) pgtype.Date {
	if p == nil {
		return pgtype.Date{}
	}
	return day(*p)
}

func (s *Service) today() time.Time {
	t := s.now().In(gst.IST)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, gst.IST)
}

// cleanRecurring checks a typed recurring cost with the expense rules (who was paid, GSTIN, amounts, category, who
// pays) and its own (the day of the month, from and until).
func cleanRecurring(in RecurringInput, now time.Time) (RecurringInput, time.Time, *time.Time, map[string]string) {
	asExpense, bad := clean(Input{ExpenseDate: now.In(gst.IST).Format(time.DateOnly), VendorName: in.VendorName, VendorGSTIN: in.VendorGSTIN,
		VendorID: in.VendorID, CategoryID: in.CategoryID, Description: in.Description, PaymentMode: in.PaymentMode, PaidBy: in.PaidBy,
		PaidByPartner: in.PaidByPartner, TaxablePaise: in.TaxablePaise, CGSTPaise: in.CGSTPaise, SGSTPaise: in.SGSTPaise, IGSTPaise: in.IGSTPaise,
		CessPaise: in.CessPaise, TotalPaise: in.TotalPaise, SplitMode: "shares"}, now)
	out := in
	out.VendorName, out.VendorGSTIN, out.VendorID = asExpense.VendorName, asExpense.VendorGSTIN, asExpense.VendorID
	out.Description, out.PaidByPartner = asExpense.Description, asExpense.PaidByPartner
	if in.DayOfMonth < 1 || in.DayOfMonth > 31 {
		bad["day_of_month"] = "Choose the day of the month it is paid."
	}
	starts, ok := parseDay(strings.TrimSpace(in.StartsOn))
	if !ok {
		bad["starts_on"] = "Choose the day it starts."
	}
	var ends *time.Time
	if e := strings.TrimSpace(in.EndsOn); e != "" {
		if d, ok := parseDay(e); !ok || (bad["starts_on"] == "" && d.Before(starts)) {
			bad["ends_on"] = "Choose a last day on or after the first, or leave it empty."
		} else {
			ends = &d
		}
	}
	return out, starts, ends, bad
}

// mayHaveRecurring is the expense rule for recurring costs: owners, admins and finance have every one; a partner
// without those rights adds and changes only the ones they pay themselves.
func mayHaveRecurring(a Actor, myPartner, paidBy, paidByPartner string) bool {
	return mayManage(a) || (paidBy == "partner" && myPartner != "" && paidByPartner == myPartner)
}

var errNoRecurring = problem(http.StatusNotFound, "NOT_FOUND", "That recurring cost is not here.", nil)

func recurringRefused() error {
	return problem(http.StatusForbidden, "FORBIDDEN", "Partners add and change only the recurring costs they pay. Owners, admins and finance look after the company's.", nil)
}

// RecurringCosts lists every recurring cost, each saying whether the person asking may change it.
func (s *Service) RecurringCosts(ctx context.Context, a Actor) (RecurringList, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesView) {
		return RecurringList{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	rows, err := s.q.ListRecurring(ctx)
	if err != nil {
		return RecurringList{}, fmt.Errorf("read recurring costs: %w", err)
	}
	mine := s.myPartner(ctx, s.q, a)
	out := RecurringList{Items: make([]Recurring, 0, len(rows))}
	for _, r := range rows {
		state := "active"
		switch {
		case r.NextDue == "":
			state = "ended"
		case r.PausedAt != nil:
			state = "paused"
		}
		out.Items = append(out.Items, Recurring{ID: r.ID, VendorName: r.VendorName, VendorGSTIN: r.VendorGstin, VendorID: r.VendorID,
			CategoryID: r.CategoryID, CategoryName: r.CategoryName, Description: r.Description, PaymentMode: r.PaymentMode, PaidBy: r.PaidBy,
			PaidByPartner: r.PaidByPartner, PaidByName: r.PaidByName, TaxablePaise: r.TaxablePaise, CGSTPaise: r.CgstPaise, SGSTPaise: r.SgstPaise,
			IGSTPaise: r.IgstPaise, CessPaise: r.CessPaise, TotalPaise: r.TotalPaise, DayOfMonth: int(r.DayOfMonth), StartsOn: r.StartsOn,
			EndsOn: r.EndsOn, NextDue: r.NextDue, State: state, PausedAt: r.PausedAt, PauseReason: r.PauseReason, LastMonth: r.LastMonth,
			Version: int(r.Version), UpdatedByName: r.UpdatedByName, UpdatedAt: r.UpdatedAt.UTC(),
			CanChange: state != "ended" && mayHaveRecurring(a, mine, r.PaidBy, r.PaidByPartner)})
	}
	return out, nil
}

// SaveRecurring adds a recurring cost (id "") or saves over one. Its next due day is worked out again from today, so a
// change applies to the months to come and never to an expense already added; a paused one stays paused.
func (s *Service) SaveRecurring(ctx context.Context, a Actor, id string, raw RecurringInput) (RecurringList, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesManage) {
		return RecurringList{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	if id != "" && !auth.IsUUID(id) {
		return RecurringList{}, errNoRecurring
	}
	in, starts, ends, bad := cleanRecurring(raw, s.now())
	if len(bad) > 0 {
		return RecurringList{}, fieldsProblem(bad)
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		mine := s.myPartner(ctx, q, a)
		if !mayHaveRecurring(a, mine, in.PaidBy, in.PaidByPartner) {
			return recurringRefused()
		}
		cat, err := q.ExpenseCategory(ctx, in.CategoryID)
		if noRows(err) || !auth.IsUUID(in.CategoryID) || (err == nil && cat.Archived) {
			return fieldsProblem(map[string]string{"category_id": "Choose a category."})
		}
		if err != nil {
			return err
		}
		if in.PaidBy == "partner" {
			p, err := q.ExpensePartner(ctx, in.PaidByPartner)
			if noRows(err) || !auth.IsUUID(in.PaidByPartner) || (err == nil && !p.Active) {
				return fieldsProblem(map[string]string{"paid_by_partner": "Choose a partner from the list."})
			}
			if err != nil {
				return err
			}
		}
		if in.VendorID != "" {
			v, err := q.ExpenseVendor(ctx, in.VendorID)
			if noRows(err) || !auth.IsUUID(in.VendorID) || (err == nil && !v.Active) {
				return fieldsProblem(map[string]string{"vendor_id": "Choose a vendor from the list, or leave it empty."})
			}
			if err != nil {
				return err
			}
		}
		dom := int16(in.DayOfMonth) //nolint:gosec // 1 to 31, checked above
		after := map[string]any{"vendor": in.VendorName, "total_paise": in.TotalPaise, "day_of_month": in.DayOfMonth, "starts_on": in.StartsOn, "ends_on": in.EndsOn}
		if id == "" {
			var createdBy *string
			if auth.IsUUID(a.ID) {
				createdBy = &a.ID
			}
			due := nextDue(s.today(), starts, ends, in.DayOfMonth)
			newID, err := q.InsertRecurring(ctx, dbq.InsertRecurringParams{VendorName: in.VendorName, VendorGstin: optional(in.VendorGSTIN),
				VendorID: optional(in.VendorID), CategoryID: in.CategoryID, Description: in.Description, PaymentMode: in.PaymentMode, PaidBy: in.PaidBy,
				PaidByPartner: optional(in.PaidByPartner), TaxablePaise: in.TaxablePaise, CgstPaise: in.CGSTPaise, SgstPaise: in.SGSTPaise,
				IgstPaise: in.IGSTPaise, CessPaise: in.CessPaise, TotalPaise: in.TotalPaise, DayOfMonth: dom, StartsOn: day(starts),
				EndsOn: dateOf(ends), NextDue: dateOf(due), CreatedBy: createdBy, ByName: a.Name})
			if err != nil {
				return fmt.Errorf("add recurring cost: %w", err)
			}
			return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionRecurringAdded, Entity: audit.EntityRecurring,
				EntityID: newID, After: after})
		}
		old, err := q.LockRecurring(ctx, id)
		if noRows(err) {
			return errNoRecurring
		}
		if err != nil {
			return err
		}
		if !mayHaveRecurring(a, mine, old.PaidBy, old.PaidByPartner) {
			return recurringRefused()
		}
		if old.NextDue == "" {
			return problem(http.StatusConflict, "ENDED", "This recurring cost has ended. Add a new one instead.", nil)
		}
		// A month already due and not yet added (the worker runs every half hour) is kept, never skipped by the edit.
		from := s.today()
		if d, ok := parseDay(old.NextDue); ok && d.Before(from) {
			from = d
		}
		due := nextDue(from, starts, ends, in.DayOfMonth)
		if _, err := q.UpdateRecurring(ctx, dbq.UpdateRecurringParams{ID: id, Version: int32(in.Version), VendorName: in.VendorName, //nolint:gosec // a version is small
			VendorGstin: optional(in.VendorGSTIN), VendorID: optional(in.VendorID), CategoryID: in.CategoryID, Description: in.Description,
			PaymentMode: in.PaymentMode, PaidBy: in.PaidBy, PaidByPartner: optional(in.PaidByPartner), TaxablePaise: in.TaxablePaise,
			CgstPaise: in.CGSTPaise, SgstPaise: in.SGSTPaise, IgstPaise: in.IGSTPaise, CessPaise: in.CessPaise, TotalPaise: in.TotalPaise,
			DayOfMonth: dom, StartsOn: day(starts), EndsOn: dateOf(ends), NextDue: dateOf(due), ByName: a.Name}); err != nil {
			if noRows(err) {
				return problem(http.StatusConflict, "STALE_VERSION", "Someone changed this recurring cost since you opened it. Close it and open it again to see their changes.", nil)
			}
			return fmt.Errorf("save recurring cost: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionRecurringChanged, Entity: audit.EntityRecurring,
			EntityID: id, Before: map[string]any{"vendor": old.VendorName, "total_paise": old.TotalPaise, "day_of_month": old.DayOfMonth}, After: after})
	})
	if err != nil {
		return RecurringList{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Recurring cost saved by %s: %s to %s on day %d", a.Name, rupees(in.TotalPaise), in.VendorName, in.DayOfMonth))
	return s.RecurringCosts(ctx, a)
}

// SetRecurringState pauses (the next due day is kept), resumes (the next due day from today, so paused months are never
// added) or ends (no more months; it stays in the list) a recurring cost, over the version the screen read.
func (s *Service) SetRecurringState(ctx context.Context, a Actor, id, action string, version int) (RecurringList, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesManage) {
		return RecurringList{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	if !auth.IsUUID(id) {
		return RecurringList{}, errNoRecurring
	}
	if action != "pause" && action != "resume" && action != "end" {
		return RecurringList{}, fieldsProblem(map[string]string{"action": "Choose pause, resume or end."})
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		old, err := q.LockRecurring(ctx, id)
		if noRows(err) {
			return errNoRecurring
		}
		if err != nil {
			return err
		}
		if !mayHaveRecurring(a, s.myPartner(ctx, q, a), old.PaidBy, old.PaidByPartner) {
			return recurringRefused()
		}
		if old.NextDue == "" {
			return problem(http.StatusConflict, "ENDED", "This recurring cost has ended.", nil)
		}
		// Already as asked (a second tap, or two people at once): nothing changes, and it is not an error.
		if (action == "pause" && old.PausedAt != nil) || (action == "resume" && old.PausedAt == nil) {
			return nil
		}
		if int(old.Version) != version {
			return problem(http.StatusConflict, "STALE_VERSION", "Someone changed this recurring cost since you opened it. Look again and try once more.", nil)
		}
		starts, _ := parseDay(old.StartsOn)
		var ends *time.Time
		if e, ok := parseDay(old.EndsOn); ok {
			ends = &e
		}
		params := dbq.SetRecurringStateParams{ID: id, Version: old.Version, NextDue: dateOf(nextDueText(old.NextDue)), EndsOn: dateOf(ends), ByName: a.Name}
		act := audit.ActionRecurringPaused
		switch action {
		case "pause":
			now := s.now()
			params.PausedAt = &now
		case "resume":
			params.NextDue, act = dateOf(nextDue(s.today(), starts, ends, int(old.DayOfMonth))), audit.ActionRecurringResumed
		case "end":
			end := s.today()
			if end.Before(starts) {
				end = starts
			}
			params.EndsOn, params.NextDue, act = day(end), pgtype.Date{}, audit.ActionRecurringEnded
		}
		if _, err := q.SetRecurringState(ctx, params); err != nil {
			return fmt.Errorf("set recurring state: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: act, Entity: audit.EntityRecurring, EntityID: id,
			After: map[string]any{"vendor": old.VendorName, "total_paise": old.TotalPaise}})
	})
	if err != nil {
		return RecurringList{}, err
	}
	return s.RecurringCosts(ctx, a)
}

func nextDueText(s string) *time.Time {
	d, ok := parseDay(s)
	if !ok {
		return nil
	}
	return &d
}

// AddDue adds every month that has come for every active recurring cost, as an expense made by "Recurring", split by
// the partners' shares today. A month already added is never added again (the cost and month are unique). A refusal
// (the paying partner left, no partners, an archived category or a switched off vendor) pauses the cost by itself with
// the reason, instead of failing every run. Safe to run twice and from two workers at once.
func (s *Service) AddDue(ctx context.Context) (added, paused int, err error) {
	today := s.today()
	ids, err := s.q.DueRecurring(ctx, day(today))
	if err != nil {
		return 0, 0, fmt.Errorf("read due recurring costs: %w", err)
	}
	var first error
	for _, id := range ids {
		// A cost behind by several months (the worker was down) is caught up one month at a time; 24 at most a run.
		for range 24 {
			res, err := s.addOneMonth(ctx, id, today)
			if err != nil {
				// One cost failing never holds back the others; the run still reports it.
				slog.ErrorContext(ctx, "A recurring cost could not be added", "recurring", id, "error", err)
				if first == nil {
					first = err
				}
				break
			}
			added += res.added
			paused += res.paused
			if !res.more {
				break
			}
		}
	}
	return added, paused, first
}

type monthResult struct {
	added, paused int
	more          bool // another month is due already
}

func (s *Service) addOneMonth(ctx context.Context, id string, today time.Time) (monthResult, error) {
	var res monthResult
	var label string
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		r, err := q.LockDueRecurring(ctx, dbq.LockDueRecurringParams{ID: id, Today: day(today)})
		if noRows(err) {
			return nil // paused, ended or moved since, or another worker has it
		}
		if err != nil {
			return err
		}
		due, _ := parseDay(r.NextDue)
		month := time.Date(due.Year(), due.Month(), 1, 0, 0, 0, 0, gst.IST)
		in := Input{ExpenseDate: r.NextDue, VendorName: r.VendorName, VendorGSTIN: r.VendorGstin, VendorID: r.VendorID, CategoryID: r.CategoryID,
			Description: r.Description, PaymentMode: r.PaymentMode, PaidBy: r.PaidBy, PaidByPartner: r.PaidByPartner, TaxablePaise: r.TaxablePaise,
			CGSTPaise: r.CgstPaise, SGSTPaise: r.SgstPaise, IGSTPaise: r.IgstPaise, CessPaise: r.CessPaise, TotalPaise: r.TotalPaise,
			SplitMode: "shares", Notes: "Added by itself from a recurring cost.", recurring: &recurringTag{id: id, month: month}}
		// The expense is written inside this transaction (a savepoint), so the month and the next due day move together.
		inner := &Service{db: tx, q: q, now: s.now}
		_, werr := inner.write(ctx, recurringActor, "", in)
		var p *httpapi.Problem
		var pg *pgconn.PgError
		switch {
		case werr == nil:
			res.added, label = 1, fmt.Sprintf("%s to %s for %s", rupees(r.TotalPaise), r.VendorName, month.Format("Jan 2006"))
		case errors.As(werr, &pg) && pg.Code == "23505" && pg.ConstraintName == "expenses_recurring_month_key":
			// That month is there already (added before the worker stopped, or by a run at the same moment).
		case errors.As(werr, &p):
			res.paused, label = 1, r.VendorName
			reason := pauseReason(p)
			if err := q.PauseRecurringItself(ctx, dbq.PauseRecurringItselfParams{ID: id, Reason: reason}); err != nil {
				return err
			}
			return audit.Record(ctx, q, audit.Entry{ActorLabel: recurringActor.Name, Action: audit.ActionRecurringPaused, Entity: audit.EntityRecurring,
				EntityID: id, After: map[string]any{"vendor": r.VendorName, "total_paise": r.TotalPaise, "reason": reason}})
		default:
			return werr
		}
		var ends *time.Time
		if e, ok := parseDay(r.EndsOn); ok {
			ends = &e
		}
		next := dueIn(due.Year(), due.Month()+1, int(r.DayOfMonth))
		var nextDate pgtype.Date
		if ends == nil || !next.After(*ends) {
			nextDate = day(next)
			res.more = !next.After(today)
		}
		return q.AdvanceRecurring(ctx, dbq.AdvanceRecurringParams{ID: id, NextDue: nextDate})
	})
	if err != nil {
		return monthResult{}, fmt.Errorf("add recurring month: %w", err)
	}
	switch {
	case res.added > 0:
		slog.InfoContext(ctx, "Recurring cost added: "+label, "recurring", id)
	case res.paused > 0:
		slog.WarnContext(ctx, "Recurring cost paused itself: "+label, "recurring", id)
	}
	return res, nil
}

// pauseReason says in plain words why a month could not be added.
func pauseReason(p *httpapi.Problem) string {
	switch {
	case p.Fields["paid_by_partner"] != "":
		return "The partner who pays it is no longer a partner."
	case p.Fields["split"] != "":
		return "There are no partners to split it between."
	case p.Fields["category_id"] != "":
		return "Its category was archived."
	case p.Fields["vendor_id"] != "":
		return "Its vendor was switched off."
	}
	return "A month could not be added. Open it, check it and resume."
}
