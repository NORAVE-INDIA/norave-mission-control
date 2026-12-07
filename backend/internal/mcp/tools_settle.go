package mcp

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/expenses"
)

// Recurring costs, settling up between partners and deleting expenses (Phase 18, F6b3a), through the Expenses
// screen's own routes. Each asks the person first.

// errChangedSince refuses a change to a record someone saved after the person read it.
var errChangedSince = plainError("Someone saved this since it was read; read it again and ask the person about the change as it now stands.")

// versionOf reads the version the person read, refused when missing or when someone saved since.
func versionOf(args map[string]any, now int, read string) (int, error) {
	v, ok := intArg(args, "version")
	if !ok {
		return 0, plainError("Send version, the one " + read + " gave, so a change made since is not overwritten.")
	}
	if v != now {
		return 0, errChangedSince
	}
	return v, nil
}

// recurringNow is one recurring cost as the list shows it, kept whole to lay a change over.
type recurringNow struct {
	raw        json.RawMessage
	VendorName string `json:"vendor_name"`
	TotalPaise int64  `json:"total_paise"`
	DayOfMonth int    `json:"day_of_month"`
	Version    int    `json:"version"`
	CanChange  bool   `json:"can_change"`
}

func (r recurringNow) what() string {
	return "the recurring cost of " + rupees(r.TotalPaise) + " to " + r.VendorName + " on day " + strconv.Itoa(r.DayOfMonth) + " of each month"
}

// readRecurring finds one recurring cost the person may change (the list is the only route that reads one).
func readRecurring(ctx context.Context, s *Server, args map[string]any) (string, recurringNow, error) {
	var r recurringNow
	id, err := idArg(args, "id", "recurring cost")
	if err != nil {
		return "", r, err
	}
	raw, err := s.get(ctx, "/expenses/recurring", nil)
	if err != nil {
		return "", r, err
	}
	var l struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &l); err != nil {
		return "", r, err
	}
	for _, it := range l.Items {
		var head struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(it, &head) == nil && head.ID == id {
			if err := json.Unmarshal(it, &r); err != nil {
				return "", r, err
			}
			if !r.CanChange {
				return "", r, plainError("Only the person who set it up, or owners, admins and finance, change this recurring cost.")
			}
			r.raw = it
			return id, r, nil
		}
	}
	return "", r, plainError("No recurring cost has this id; get_expenses recurring lists them.")
}

var recurringFields = map[string]any{"type": "object", "description": "The recurring cost's fields, named as get_expenses recurring names them: vendor_name, vendor_gstin, vendor_id, category_id, description, payment_mode (upi, bank, card, cash or other), paid_by (company or partner) and paid_by_partner, taxable_paise, cgst_paise, sgst_paise, igst_paise, cess_paise, total_paise, day_of_month (1 to 31; a shorter month uses its last day), starts_on and ends_on (YYYY-MM-DD, ends_on may be empty). Amounts in paise."}

// recurringForm is a new recurring cost's fields, or the saved one with only the changes laid over it.
func recurringForm(ctx context.Context, s *Server, args map[string]any) (string, recurringNow, expenses.RecurringInput, error) {
	var now recurringNow
	fields, _ := args["fields"].(map[string]any)
	if len(fields) == 0 {
		return "", now, expenses.RecurringInput{}, plainError("Send fields: the recurring cost's form for a new one, or only what changes.")
	}
	if _, ok := fields["version"]; ok {
		return "", now, expenses.RecurringInput{}, plainError("version is set by this tool; leave it out of fields.")
	}
	merged := maps.Clone(fields)
	id := ""
	if argString(args, "id") != "" {
		var err error
		if id, now, err = readRecurring(ctx, s, args); err != nil {
			return "", now, expenses.RecurringInput{}, err
		}
		var was expenses.RecurringInput
		if err := json.Unmarshal(now.raw, &was); err != nil {
			return "", now, expenses.RecurringInput{}, err
		}
		if merged, err = asMap(was); err != nil {
			return "", now, expenses.RecurringInput{}, err
		}
		maps.Copy(merged, fields)
		if merged["version"], err = versionOf(args, now.Version, "get_expenses recurring"); err != nil {
			return "", now, expenses.RecurringInput{}, err
		}
	}
	in, err := strictForm[expenses.RecurringInput](merged, "recurring cost form")
	return id, now, in, err
}

var saveRecurringExpenseCard = Card{
	Name: "save_recurring_expense", Title: "Set up or change a recurring cost", Part: "Expenses", Kind: Confirm, Perm: auth.PermExpensesManage,
	Does:    "Sets up a cost paid every month (rent, a subscription), added as an expense on its day each month, or saves changes to one.",
	When:    "New: fields with the form. A change: id and version from get_expenses recurring and only the fields that change. Months already added stay as they are.",
	Returns: "the recurring costs as they now stand, with each one's next due day.",
	Rules:   "Amounts in paise. Each month's expense splits by the partners' shares on the day it is added.",
	Next:    "Say when the next month is added.",
	Screen:  "Expenses, Recurring, Add a recurring cost, or open one and Edit.",
	Input: object([]string{"fields"}, map[string]any{
		"id":      text("A change: the recurring cost's id.", 36),
		"version": map[string]any{"type": "integer", "minimum": 1, "description": "A change: the version get_expenses recurring gave."},
		"fields":  recurringFields,
	}),
	Covers: []string{"GET /expenses/recurring", "POST /expenses/recurring", "PUT /expenses/recurring/{id}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, now, in, err := recurringForm(ctx, s, args)
		if err != nil {
			return "", err
		}
		will := rupees(in.TotalPaise) + " to " + in.VendorName + " on day " + strconv.Itoa(in.DayOfMonth) + " of each month from " + dayWords(in.StartsOn)
		if in.EndsOn != "" {
			will += " to " + dayWords(in.EndsOn)
		}
		if id == "" {
			return "Set up a recurring cost of " + will + ". Each month is added as an expense on its day.", nil
		}
		return "Change " + now.what() + " to " + will + ". Months already added stay as they are.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, _, in, err := recurringForm(ctx, s, args)
		if err != nil {
			return nil, err
		}
		if id == "" {
			return s.call(ctx, http.MethodPost, "/expenses/recurring", nil, in)
		}
		return s.call(ctx, http.MethodPut, "/expenses/recurring/"+id, nil, in)
	},
}

var recurringEffects = map[string]string{
	"pause":  "no month is added until it is resumed.",
	"resume": "months are added again from the next due day.",
	"end":    "no month is added again; months already added stay.",
}

var setRecurringStateCard = Card{
	Name: "set_recurring_state", Title: "Pause, resume or end a recurring cost", Part: "Expenses", Kind: Confirm, Perm: auth.PermExpensesManage,
	Does:    "Pauses a recurring cost, resumes it, or ends it for good.",
	When:    "get_expenses recurring gives its id, version and state.",
	Returns: "the recurring costs as they now stand.",
	Screen:  "Expenses, Recurring, the cost's Pause, Resume or End.",
	Input: object([]string{"id", "version", "action"}, map[string]any{
		"id":      text("The recurring cost's id.", 36),
		"version": map[string]any{"type": "integer", "minimum": 1, "description": "The version get_expenses recurring gave."},
		"action":  map[string]any{"type": "string", "enum": slices.Sorted(maps.Keys(recurringEffects)), "description": "What to do."},
	}),
	Covers: []string{"GET /expenses/recurring", "POST /expenses/recurring/{id}/state"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		action := trimmed(args, "action")
		effect, ok := recurringEffects[action]
		if !ok {
			return "", plainError("action is pause, resume or end.")
		}
		_, now, err := readRecurring(ctx, s, args)
		if err != nil {
			return "", err
		}
		if _, err := versionOf(args, now.Version, "get_expenses recurring"); err != nil {
			return "", err
		}
		return strings.ToUpper(action[:1]) + action[1:] + " " + now.what() + ": " + effect, nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "recurring cost")
		if err != nil {
			return nil, err
		}
		v, ok := intArg(args, "version")
		if !ok {
			return nil, plainError("Send version, the one get_expenses recurring gave.")
		}
		return s.call(ctx, http.MethodPost, "/expenses/recurring/"+id+"/state", nil, map[string]any{"action": trimmed(args, "action"), "version": v})
	},
}

// balancesNow is the Balances screen: each partner's name, and the payments recorded between them.
type balancesNow struct {
	Balances []struct {
		PartnerID string `json:"partner_id"`
		Name      string `json:"name"`
	} `json:"balances"`
	Settlements []struct {
		ID          string `json:"id"`
		FromName    string `json:"from_name"`
		ToName      string `json:"to_name"`
		AmountPaise int64  `json:"amount_paise"`
		PaidOn      string `json:"paid_on"`
		DeletedBy   string `json:"deleted_by_name"`
		CanDelete   bool   `json:"can_delete"`
	} `json:"settlements"`
}

func readBalances(ctx context.Context, s *Server) (balancesNow, error) {
	var b balancesNow
	raw, err := s.get(ctx, "/expenses/balances", nil)
	if err != nil {
		return b, err
	}
	return b, json.Unmarshal(raw, &b)
}

func (b balancesNow) name(id string) (string, bool) {
	for _, p := range b.Balances {
		if p.PartnerID == id {
			return p.Name, true
		}
	}
	return "", false
}

func settleInput(args map[string]any) (expenses.SettleInput, error) {
	in := expenses.SettleInput{FromID: trimmed(args, "from_id"), ToID: trimmed(args, "to_id"), PaidOn: trimmed(args, "paid_on"),
		PaymentMode: trimmed(args, "payment_mode"), Note: trimmed(args, "note")}
	n, ok := intArg(args, "amount_paise")
	if !ok || n <= 0 {
		return in, plainError("amount_paise is what was paid, in paise (₹5,000 is 500000).")
	}
	in.AmountPaise = int64(n)
	return in, nil
}

var saveSettlementCard = Card{
	Name: "save_settlement", Title: "Record a payment between partners", Part: "Expenses", Kind: Confirm, Perm: auth.PermExpensesManage,
	Does:    "Records that one partner paid another to even out what they spent for the company.",
	When:    "After the money really moved. get_expenses balances suggests the payments that even everyone out, with the partners' ids.",
	Returns: "the payment as recorded; the balances change at once.",
	Rules:   "Amounts in paise. delete_expense kind settlement takes back one recorded by mistake.",
	Screen:  "Expenses, Balances, Record a payment.",
	Input: object([]string{"from_id", "to_id", "amount_paise", "paid_on", "payment_mode"}, map[string]any{
		"from_id":      text("The partner who paid (their partner id).", 36),
		"to_id":        text("The partner who was paid.", 36),
		"amount_paise": map[string]any{"type": "integer", "minimum": 1, "description": "What was paid, in paise."},
		"paid_on":      text("The day it was paid, like 2026-12-07.", 10),
		"payment_mode": map[string]any{"type": "string", "enum": []string{"upi", "bank", "card", "cash", "other"}, "description": "How it was paid."},
		"note":         text("A short note.", 2000),
	}),
	Covers: []string{"GET /expenses/balances", "POST /settlements"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		in, err := settleInput(args)
		if err != nil {
			return "", err
		}
		b, err := readBalances(ctx, s)
		if err != nil {
			return "", err
		}
		from, ok1 := b.name(in.FromID)
		to, ok2 := b.name(in.ToID)
		if !ok1 || !ok2 {
			return "", plainError("from_id and to_id are partners' ids from get_expenses balances or get_partners.")
		}
		return "Record that " + from + " paid " + to + " " + rupees(in.AmountPaise) + " on " + dayWords(in.PaidOn) + " by " + in.PaymentMode + ". The balances change at once.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		in, err := settleInput(args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/settlements", nil, in)
	},
}

// deleteTarget reads what delete_expense would delete: its route and the words for a preview.
func deleteTarget(ctx context.Context, s *Server, args map[string]any) (string, string, error) {
	if r := trimmed(args, "reason"); r == "" || len([]rune(r)) > 2000 {
		return "", "", plainError("Send reason: in a few words, why it is deleted.")
	}
	switch argString(args, "kind") {
	case "expense":
		id, err := idArg(args, "id", "expense")
		if err != nil {
			return "", "", err
		}
		e, _, err := readExpense(ctx, s, id)
		if err != nil {
			return "", "", err
		}
		return "/expenses/" + id + "/delete", "Delete " + e.what() + ": it leaves the totals and the balances; its bills are kept.", nil
	case "settlement":
		id, err := idArg(args, "id", "payment")
		if err != nil {
			return "", "", err
		}
		b, err := readBalances(ctx, s)
		if err != nil {
			return "", "", err
		}
		for _, p := range b.Settlements {
			if p.ID != id {
				continue
			}
			if p.DeletedBy != "" || !p.CanDelete {
				return "", "", plainError("This payment is already deleted, or only the person who recorded it, owners, admins and finance delete it.")
			}
			return "/settlements/" + id + "/delete", "Delete the payment of " + rupees(p.AmountPaise) + " from " + p.FromName + " to " + p.ToName + " on " + dayWords(p.PaidOn) + ": the balances go back as they were.", nil
		}
		return "", "", plainError("No payment has this id; get_expenses balances lists them.")
	}
	return "", "", plainError("kind is expense or settlement.")
}

var deleteExpenseCard = Card{
	Name: "delete_expense", Title: "Delete an expense or a partner payment", Part: "Expenses", Kind: Confirm, Perm: auth.PermExpensesManage,
	Does:    "Deletes an expense, or a payment recorded between partners, with the reason. It stays in the history with who deleted it and why.",
	When:    "For one added by mistake or twice. get_expenses gives the id (balances for a payment).",
	Returns: "that it is deleted.",
	Rules:   "A partner without money rights deletes only what they added or paid. A deleted expense's bills are kept, as tax records.",
	Screen:  "Expenses, open the expense, Delete; Balances, the payment's Delete.",
	Input: object([]string{"kind", "id", "reason"}, map[string]any{
		"kind":   map[string]any{"type": "string", "enum": []string{"expense", "settlement"}, "description": "An expense, or a payment between partners."},
		"id":     text("Its id.", 36),
		"reason": text("Why it is deleted, in a few words.", 2000),
	}),
	Covers: []string{"GET /expenses/{id}", "POST /expenses/{id}/delete", "GET /expenses/balances", "POST /settlements/{id}/delete"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		_, words, err := deleteTarget(ctx, s, args)
		return words, err
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		path, _, err := deleteTarget(ctx, s, args)
		if err != nil {
			return nil, err
		}
		return done(s.call(ctx, http.MethodPost, path, nil, map[string]any{"reason": trimmed(args, "reason")}))
	},
}
