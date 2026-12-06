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
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/split"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Service reads and changes expenses. It keeps no state.
type Service struct {
	db  auth.DB
	q   *dbq.Queries
	now func() time.Time
	// files and bucket keep the bills (9c); nil until storage is set up.
	files  Files
	bucket string
	// reader reads bill photos for Scan a bill (9e2); nil until the app gives it one.
	reader BillReader
}

// NewService builds the service.
func NewService(d auth.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), now: now}
}

func problem(status int, code, msg string, fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: msg, Fields: fields}
}

func fieldsProblem(bad map[string]string) error {
	return problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", bad)
}

var errNotFound = problem(http.StatusNotFound, "NOT_FOUND", "That expense is not here.", nil)

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func day(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

func dayText(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(time.DateOnly)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// mayManage is full rights over every expense (owners, admins, finance); a partner without them changes only the
// expenses they added or paid.
func mayManage(a Actor) bool { return auth.Can(a.Role, auth.PermExpensesManage) }

func (s *Service) myPartner(ctx context.Context, q *dbq.Queries, a Actor) string {
	if !a.Partner || !auth.IsUUID(a.ID) {
		return ""
	}
	id, err := q.StaffPartner(ctx, a.ID)
	if err != nil {
		return ""
	}
	return id
}

func canChange(a Actor, myPartner, createdBy, paidBy string) bool {
	return mayManage(a) || (a.ID != "" && a.ID == createdBy) || (myPartner != "" && myPartner == paidBy)
}

// ref is a partner taking part in a split: who, in what order, and their weight when split by shares.
type ref struct {
	id     string
	name   string
	weight int
}

// splitOf works out each partner's amount by the mode: by shares (the weights given), by typed percents (basis points
// adding to 100 percent), or by typed amounts (adding to the total). The parts always add up to the total.
func splitOf(total int64, mode string, partners []ref, typed []Part) ([]int64, []int64, map[string]string) {
	weights := make([]int64, len(partners))
	switch mode {
	case "shares":
		ws := make([]int, len(partners))
		for i, p := range partners {
			ws[i], weights[i] = p.weight, int64(p.weight)
		}
		out, err := split.ByShares(total, ws)
		if err != nil {
			return nil, nil, map[string]string{"split": "The partners' shares cannot split this amount."}
		}
		return out, weights, nil
	case "percent", "amount":
		given := map[string]int64{}
		for _, t := range typed {
			if _, twice := given[t.PartnerID]; twice || t.Value < 0 {
				return nil, nil, map[string]string{"split": "Give each partner one share, 0 or more."}
			}
			// No one part is more than the whole, so the parts' sum can never wrap past int64 and pass by accident.
			if (mode == "percent" && t.Value > split.Whole) || (mode == "amount" && t.Value > total) {
				return nil, nil, map[string]string{"split": "No one part can be more than the whole."}
			}
			given[t.PartnerID] = t.Value
		}
		var sum int64
		for i, p := range partners {
			v, ok := given[p.id]
			if !ok {
				return nil, nil, map[string]string{"split": "Give a share for every partner, 0 where they share nothing."}
			}
			weights[i] = v
			sum += v
		}
		if len(given) != len(partners) {
			return nil, nil, map[string]string{"split": "Split it only between the partners listed."}
		}
		if mode == "amount" {
			if sum != total {
				return nil, nil, map[string]string{"split": fmt.Sprintf("The amounts add to %s, not %s.", rupees(sum), rupees(total))}
			}
			return weights, weights, nil
		}
		if sum != split.Whole {
			return nil, nil, map[string]string{"split": "The percents must add to 100%."}
		}
		ws := make([]int, len(weights))
		for i, w := range weights {
			ws[i] = int(w)
		}
		out, err := split.ByShares(total, ws)
		if err != nil {
			return nil, nil, map[string]string{"split": "These percents cannot split this amount."}
		}
		return out, weights, nil
	}
	return nil, nil, map[string]string{"split_mode": "Choose how to split it."}
}

// Save adds an expense (id "") or saves over one. A new one splits between the partners as they are now, refused if
// they changed since the form opened; an edit splits again over the expense's own partners, so later partner changes
// never move it. The same bill entered twice asks first.
func (s *Service) Save(ctx context.Context, a Actor, id string, in Input) (Expense, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesManage) {
		return Expense{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	saved, err := s.write(ctx, a, id, in)
	if err != nil {
		return Expense{}, err
	}
	verb := "added"
	if id != "" {
		verb = "changed"
	}
	slog.InfoContext(ctx, fmt.Sprintf("Expense %s by %s: %s to %s", verb, a.Name, rupees(in.TotalPaise), in.VendorName), "expense", saved)
	return s.Get(ctx, a, saved)
}

// write checks and saves an expense, with its split, bills and audit row, and answers its id. Save checks the
// permission first; the recurring costs worker (11c) calls it as "Recurring" with the expense's cost and month.
func (s *Service) write(ctx context.Context, a Actor, id string, in Input) (string, error) {
	in, bad := clean(in, s.now())
	if len(bad) > 0 {
		return "", fieldsProblem(bad)
	}
	if id != "" && !auth.IsUUID(id) {
		return "", errNotFound
	}
	saved := id
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		cat, err := q.ExpenseCategory(ctx, in.CategoryID)
		if noRows(err) || !auth.IsUUID(in.CategoryID) {
			return fieldsProblem(map[string]string{"category_id": "Choose a category."})
		}
		if err != nil {
			return err
		}
		credit := in.InputCredit
		if credit == "" {
			credit = cat.InputCredit
		}
		var before *withOwner
		var partners []ref
		// A new expense reads the partners FOR SHARE, so the owner cannot change them under it; an edit keeps its own.
		var set dbq.PartnerSetForSaveRow
		if id == "" {
			if set, err = q.PartnerSetForSave(ctx); err != nil {
				return fmt.Errorf("read the partners: %w", err)
			}
			// A recurring month splits by the shares of the day it is added (there is no share history).
			if in.recurring == nil && in.PartnerRevision != int(set.Revision) {
				return problem(http.StatusConflict, "PARTNERS_CHANGED", "The partners' shares changed, check the split.", nil)
			}
			rows, err := q.ActivePartners(ctx)
			if err != nil {
				return err
			}
			for _, r := range rows {
				w := int(r.ShareBp)
				if set.Equal {
					w = 1
				}
				partners = append(partners, ref{id: r.ID, name: r.Name, weight: w})
			}
			if len(partners) == 0 {
				return fieldsProblem(map[string]string{"split": "Choose the partners first, on Partners."})
			}
		} else {
			old, err := q.LockExpense(ctx, id)
			if noRows(err) {
				return errNotFound
			}
			if err != nil {
				return err
			}
			if old.Status != "recorded" {
				return problem(http.StatusConflict, "DELETED", "This expense was deleted.", nil)
			}
			if !canChange(a, s.myPartner(ctx, q, a), old.CreatedBy, old.PaidByPartner) {
				return problem(http.StatusForbidden, "FORBIDDEN", "Only the person who added or paid it, or the owner, admin or finance, changes this expense.", nil)
			}
			was, err := readOne(ctx, q, id)
			if err != nil {
				return err
			}
			before = &was
			for _, sh := range was.Shares {
				partners = append(partners, ref{id: sh.PartnerID, name: sh.Name, weight: int(sh.Weight)})
			}
			// An expense first split by typed amounts re-splits by its stored amounts' proportions when edited by shares.
			if was.SplitMode == "amount" && in.SplitMode == "shares" {
				amounts := make([]int64, len(was.Shares))
				for i, sh := range was.Shares {
					amounts[i] = sh.Weight
				}
				for i, w := range amountWeights(amounts) {
					partners[i].weight = w
				}
			}
		}
		if in.PaidBy == "partner" {
			p, err := q.ExpensePartner(ctx, in.PaidByPartner)
			if noRows(err) || !auth.IsUUID(in.PaidByPartner) || (err == nil && !p.Active && (before == nil || before.PaidByPartner != in.PaidByPartner)) {
				return fieldsProblem(map[string]string{"paid_by_partner": "Choose a partner from the list."})
			}
			if err != nil {
				return err
			}
		}
		// A vendor switched off since stays on its old expenses; nothing new names it (11a).
		if in.VendorID != "" {
			v, err := q.ExpenseVendor(ctx, in.VendorID)
			if noRows(err) || !auth.IsUUID(in.VendorID) || (err == nil && !v.Active && (before == nil || before.VendorID != in.VendorID)) {
				return fieldsProblem(map[string]string{"vendor_id": "Choose a vendor from the list, or leave it empty."})
			}
			if err != nil {
				return err
			}
		}
		// A category archived since keeps its old expenses editable; nothing new goes into it.
		if cat.Archived && (before == nil || before.CategoryID != in.CategoryID) {
			return fieldsProblem(map[string]string{"category_id": "Choose a category."})
		}
		amounts, weights, bad := splitOf(in.TotalPaise, in.SplitMode, partners, in.Split)
		if len(bad) > 0 {
			return fieldsProblem(bad)
		}
		// An edit that keeps its bill is not asked about again (it was saved knowing, or was the first).
		sameAsBefore := before != nil && before.VendorGSTIN == in.VendorGSTIN && strings.EqualFold(before.BillNumber, in.BillNumber)
		if in.VendorGSTIN != "" && in.BillNumber != "" && !in.ConfirmDuplicate && !sameAsBefore {
			// Two people saving the same bill at once: the second waits here, then finds the first.
			if err := q.LockBill(ctx, in.VendorGSTIN+"/"+strings.ToUpper(in.BillNumber)); err != nil {
				return err
			}
			self := id
			if self == "" {
				self = "00000000-0000-0000-0000-000000000000"
			}
			other, err := q.SameBill(ctx, dbq.SameBillParams{Gstin: in.VendorGSTIN, BillNumber: in.BillNumber, Self: self})
			if err == nil {
				return problem(http.StatusConflict, "DUPLICATE_BILL", "This bill is already in Expenses (the same GSTIN and bill number). Save it again anyway?",
					map[string]string{"other_id": other})
			}
			if !noRows(err) {
				return err
			}
		}
		// The order it pays (12b2): set only by people who see purchase orders; anyone else keeps what the expense had.
		poID, part := "", ""
		if before != nil {
			poID, part = before.PurchaseOrderID, before.PurchasePart
		}
		if auth.Can(a.Role, auth.PermPurchasesView) && in.PurchaseOrderID != nil {
			poID, part = *in.PurchaseOrderID, *in.PurchasePart
			// A newly named order must be live; one cancelled after it was named stays on the expense.
			if poID != "" && (before == nil || before.PurchaseOrderID != poID) {
				st, err := q.PurchaseOrderState(ctx, poID)
				if noRows(err) || (err == nil && st == "cancelled") {
					return fieldsProblem(map[string]string{"purchase_order_id": "Choose an order from the list, or none."})
				}
				if err != nil {
					return fmt.Errorf("read the purchase order: %w", err)
				}
			}
		}
		expDay, _ := parseDay(in.ExpenseDate)
		var billDay pgtype.Date
		if d, ok := parseDay(in.BillDate); ok {
			billDay = day(d)
		}
		var createdBy *string
		if auth.IsUUID(a.ID) {
			createdBy = &a.ID
		}
		if id == "" {
			saved, err = q.InsertExpense(ctx, dbq.InsertExpenseParams{ExpenseDate: day(expDay), BillDate: billDay, VendorName: in.VendorName,
				VendorGstin: optional(in.VendorGSTIN), BillNumber: optional(in.BillNumber), CategoryID: in.CategoryID, Description: in.Description,
				PaymentMode: in.PaymentMode, PaidBy: in.PaidBy, PaidByPartner: optional(in.PaidByPartner), TaxablePaise: in.TaxablePaise,
				CgstPaise: in.CGSTPaise, SgstPaise: in.SGSTPaise, IgstPaise: in.IGSTPaise, CessPaise: in.CessPaise, TotalPaise: in.TotalPaise,
				PlaceOfSupply: optional(in.PlaceOfSupply), ReverseCharge: in.ReverseCharge, InputCredit: credit, SplitMode: in.SplitMode,
				PartnerRevision: set.Revision, Notes: in.Notes, CreatedBy: createdBy, ByName: a.Name, VendorID: optional(in.VendorID),
				RecurringID: in.recurring.costID(), RecurringMonth: in.recurring.monthDay(), PurchaseOrderID: optional(poID), PurchasePart: optional(part)})
			if err != nil {
				return fmt.Errorf("add expense: %w", err)
			}
		} else {
			_, err = q.UpdateExpense(ctx, dbq.UpdateExpenseParams{ID: id, Version: int32(in.Version), ExpenseDate: day(expDay), BillDate: billDay, //nolint:gosec // a version is small
				VendorName: in.VendorName, VendorGstin: optional(in.VendorGSTIN), BillNumber: optional(in.BillNumber), CategoryID: in.CategoryID,
				Description: in.Description, PaymentMode: in.PaymentMode, PaidBy: in.PaidBy, PaidByPartner: optional(in.PaidByPartner),
				TaxablePaise: in.TaxablePaise, CgstPaise: in.CGSTPaise, SgstPaise: in.SGSTPaise, IgstPaise: in.IGSTPaise, CessPaise: in.CessPaise,
				TotalPaise: in.TotalPaise, PlaceOfSupply: optional(in.PlaceOfSupply), ReverseCharge: in.ReverseCharge, InputCredit: credit,
				SplitMode: in.SplitMode, PartnerRevision: int32(before.PartnerRevision), Notes: in.Notes, ByName: a.Name, //nolint:gosec // a revision is small
				VendorID: optional(in.VendorID), PurchaseOrderID: optional(poID), PurchasePart: optional(part)})
			if noRows(err) {
				return problem(http.StatusConflict, "STALE_VERSION", "Someone changed this expense since you opened it. Close it and open it again to see their changes.", nil)
			}
			if err != nil {
				return fmt.Errorf("save expense: %w", err)
			}
			if err := q.ClearExpenseShares(ctx, id); err != nil {
				return err
			}
			// A mark set by hand (11d) was for the bill as it was: a changed bill goes back to its own state, said in the audit row.
			if before.Credit.ByHand && creditKey(before.VendorGSTIN, before.BillNumber, before.BillDate, before.ExpenseDate, gstSum(before.Expense), before.InputCredit, before.ReverseCharge) !=
				creditKey(in.VendorGSTIN, in.BillNumber, in.BillDate, in.ExpenseDate, in.CGSTPaise+in.SGSTPaise+in.IGSTPaise+in.CessPaise, credit, in.ReverseCharge) {
				if err := q.ClearExpenseCredit(ctx, id); err != nil {
					return fmt.Errorf("clear the credit mark: %w", err)
				}
			}
		}
		for i, p := range partners {
			if err := q.AddExpenseShare(ctx, dbq.AddExpenseShareParams{ExpenseID: saved, PartnerID: p.id, Position: int32(i), //nolint:gosec // a few partners
				Weight: weights[i], AmountPaise: amounts[i]}); err != nil {
				return fmt.Errorf("save the split: %w", err)
			}
		}
		// Bills go on and off with the save, so its audit row names them (9c).
		if err := attachBills(ctx, q, a, saved, in.AddBills, in.RemoveBills); err != nil {
			return err
		}
		after, err := readOne(ctx, q, saved)
		if err != nil {
			return err
		}
		action := audit.ActionExpenseAdded
		var prev any
		if before != nil {
			action, prev = audit.ActionExpenseEdited, auditOf(*before)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: action, Entity: audit.EntityExpense, EntityID: saved,
			Before: prev, After: auditOf(after)})
	})
	return saved, err
}

// Delete marks an expense deleted with a reason: it leaves the balances and stays in the audit log, never removed.
func (s *Service) Delete(ctx context.Context, a Actor, id, reason string) error {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesManage) {
		return problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	reason = strings.TrimSpace(reason)
	if n := len([]rune(reason)); n == 0 || n > maxReason {
		return fieldsProblem(map[string]string{"reason": "Say in a few words why it is deleted."})
	}
	if !auth.IsUUID(id) {
		return errNotFound
	}
	var label string
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		old, err := q.LockExpense(ctx, id)
		if noRows(err) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if !canChange(a, s.myPartner(ctx, q, a), old.CreatedBy, old.PaidByPartner) {
			return problem(http.StatusForbidden, "FORBIDDEN", "Only the person who added or paid it, or the owner, admin or finance, changes this expense.", nil)
		}
		if old.Status != "recorded" {
			return nil // a second tap changes nothing and writes no second audit row
		}
		if err := q.DeleteExpense(ctx, dbq.DeleteExpenseParams{ID: id, ByName: &a.Name, Reason: &reason}); err != nil {
			return fmt.Errorf("delete expense: %w", err)
		}
		label = fmt.Sprintf("%s to %s", rupees(old.TotalPaise), old.VendorName)
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionExpenseDeleted, Entity: audit.EntityExpense,
			EntityID: id, After: map[string]any{"expense": label, "reason": reason}})
	})
	if err == nil && label != "" {
		slog.InfoContext(ctx, fmt.Sprintf("Expense deleted by %s: %s", a.Name, label), "expense", id)
	}
	return err
}

// Get answers one expense with its split, and whether the person asking may change it.
func (s *Service) Get(ctx context.Context, a Actor, id string) (Expense, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesView) {
		return Expense{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	if !auth.IsUUID(id) {
		return Expense{}, errNotFound
	}
	e, err := readOne(ctx, s.q, id)
	if err != nil {
		return Expense{}, err
	}
	e.CanChange = e.Status == "recorded" && auth.Allowed(a.Role, a.Partner, auth.PermExpensesManage) &&
		canChange(a, s.myPartner(ctx, s.q, a), e.createdBy, e.PaidByPartner)
	return e.Expense, nil
}

type withOwner struct {
	Expense
	createdBy string
}

func readOne(ctx context.Context, q *dbq.Queries, id string) (withOwner, error) {
	r, err := q.GetExpense(ctx, id)
	if noRows(err) {
		return withOwner{}, errNotFound
	}
	if err != nil {
		return withOwner{}, fmt.Errorf("read expense: %w", err)
	}
	e := Expense{ID: r.ID, Status: r.Status, ExpenseDate: dayText(r.ExpenseDate), BillDate: dayText(r.BillDate), VendorName: r.VendorName, VendorID: r.VendorID,
		VendorGSTIN: r.VendorGstin, BillNumber: r.BillNumber, CategoryID: r.CategoryID, CategoryName: r.CategoryName, Description: r.Description,
		PaymentMode: r.PaymentMode, PaidBy: r.PaidBy, PaidByPartner: r.PaidByPartner, PaidByName: r.PaidByName, TaxablePaise: r.TaxablePaise,
		CGSTPaise: r.CgstPaise, SGSTPaise: r.SgstPaise, IGSTPaise: r.IgstPaise, CessPaise: r.CessPaise, TotalPaise: r.TotalPaise,
		PlaceOfSupply: r.PlaceOfSupply, ReverseCharge: r.ReverseCharge, InputCredit: r.InputCredit, SplitMode: r.SplitMode,
		PartnerRevision: int(r.PartnerRevision), Notes: r.Notes, Version: int(r.Version), CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt,
		UpdatedByName: r.UpdatedByName, UpdatedAt: r.UpdatedAt, DeletedByName: r.DeletedByName, DeleteReason: r.DeleteReason, Shares: []Share{},
		PurchaseOrderID: r.PurchaseOrderID, PurchasePart: r.PurchasePart,
		Credit: creditOf(creditFacts{gst: r.CgstPaise + r.SgstPaise + r.IgstPaise + r.CessPaise, eligible: r.InputCredit == "eligible", gstin: r.VendorGstin,
			bill: r.BillNumber, reverse: r.ReverseCharge, recurring: r.Recurring, mark: r.CreditState, month: r.Gstr2bMonth, by: r.CreditBy})}
	if r.DeletedAt != nil {
		e.DeletedAt = r.DeletedAt
	}
	if r.PurchaseOrderNumber > 0 {
		e.PurchaseOrderNumber = fmt.Sprintf("PO-%04d", r.PurchaseOrderNumber)
	}
	shares, err := q.ExpenseShares(ctx, []string{id})
	if err != nil {
		return withOwner{}, fmt.Errorf("read the split: %w", err)
	}
	for _, sh := range shares {
		e.Shares = append(e.Shares, Share{PartnerID: sh.PartnerID, Name: sh.Name, Weight: sh.Weight, AmountPaise: sh.AmountPaise})
	}
	if e.Bills, err = billsOf(ctx, q, id); err != nil {
		return withOwner{}, err
	}
	return withOwner{Expense: e, createdBy: r.CreatedBy}, nil
}

func auditOf(e withOwner) map[string]any {
	shares := make([]map[string]any, len(e.Shares))
	for i, sh := range e.Shares {
		shares[i] = map[string]any{"partner": sh.Name, "amount": rupees(sh.AmountPaise)}
	}
	bills := make([]string, len(e.Bills))
	for i, b := range e.Bills {
		bills[i] = b.FileName
	}
	return map[string]any{"vendor": e.VendorName, "total": rupees(e.TotalPaise), "category": e.CategoryName, "date": e.ExpenseDate,
		"paid_by": map[bool]string{true: e.PaidByName, false: "the company"}[e.PaidBy == "partner"], "split": e.SplitMode, "shares": shares,
		"bills": bills, "credit": creditWords(e.Credit), "purchase_order": strings.TrimSpace(e.PurchaseOrderNumber + " " + e.PurchasePart)}
}

// amountWeights turns the amounts an expense was first split by into weights for splitting it again by shares: the
// same proportions, scaled to a hundred million parts so a weight times any total stays far inside int64.
func amountWeights(amounts []int64) []int {
	var sum int64
	for _, a := range amounts {
		sum += a
	}
	out := make([]int, len(amounts))
	if sum <= 0 {
		return out
	}
	for i, a := range amounts {
		out[i] = int(a * 100_000_000 / sum) // a is at most MaxTotalPaise (1e10), so a times 1e8 fits
	}
	return out
}
