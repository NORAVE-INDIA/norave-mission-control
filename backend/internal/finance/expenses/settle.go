package expenses

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Balances and settling up (Phase 9, step 9d). Only expenses a partner paid move balances: the payer is owed what the
// others' shares came to; the company paying leaves nobody owing. A payment from one partner to another evens them
// out. Everything is summed on each read, never stored, so a deleted expense or payment leaves the balances at once.

// Balance is one partner's standing: paid for expenses, their share of the expenses partners paid, payments sent and
// received, and the net (above 0 they are owed, below 0 they owe).
type Balance struct {
	PartnerID     string `json:"partner_id"`
	Name          string `json:"name"`
	Active        bool   `json:"active"`
	Me            bool   `json:"me"`
	PaidPaise     int64  `json:"paid_paise"`
	SharePaise    int64  `json:"share_paise"`
	SentPaise     int64  `json:"sent_paise"`
	ReceivedPaise int64  `json:"received_paise"`
	NetPaise      int64  `json:"net_paise"`
}

// Payment is one payment that evens the partners out: From pays To.
type Payment struct {
	FromID      string `json:"from_id"`
	FromName    string `json:"from_name"`
	ToID        string `json:"to_id"`
	ToName      string `json:"to_name"`
	AmountPaise int64  `json:"amount_paise"`
}

// Settlement is a payment recorded between partners.
type Settlement struct {
	ID            string    `json:"id"`
	Status        string    `json:"status"`
	FromID        string    `json:"from_id"`
	FromName      string    `json:"from_name"`
	ToID          string    `json:"to_id"`
	ToName        string    `json:"to_name"`
	AmountPaise   int64     `json:"amount_paise"`
	PaidOn        string    `json:"paid_on"`
	PaymentMode   string    `json:"payment_mode"`
	Note          string    `json:"note"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
	DeletedByName string    `json:"deleted_by_name,omitempty"`
	DeleteReason  string    `json:"delete_reason,omitempty"`
	CanDelete     bool      `json:"can_delete"`
}

// Standing is the Balances view: everyone's balance (the asking partner first), the fewest payments that even them
// out, the payments made, and whether the person asking may record any payment or only their own.
type Standing struct {
	Balances    []Balance    `json:"balances"`
	Payments    []Payment    `json:"payments"`
	Settlements []Settlement `json:"settlements"`
	RecordAny   bool         `json:"record_any"`
}

// SettleInput is a payment as typed.
type SettleInput struct {
	FromID      string `json:"from_id" validate:"max=40"`
	ToID        string `json:"to_id" validate:"max=40"`
	AmountPaise int64  `json:"amount_paise"`
	PaidOn      string `json:"paid_on" validate:"max=10"`
	PaymentMode string `json:"payment_mode" validate:"max=10"`
	Note        string `json:"note" validate:"max=2000"`
}

// fewestPayments evens the partners out with as few payments as this simple rule finds: the one who owes most pays
// the one owed most, as much as either needs, and again until everyone is square. With a handful of partners it is
// at most one payment fewer than the partners. Ties go in the order given, so the same balances give the same list.
func fewestPayments(bs []Balance) []Payment {
	type side struct {
		i int
		v int64
	}
	var owe, owed []side
	for i, b := range bs {
		switch {
		case b.NetPaise < 0:
			owe = append(owe, side{i, -b.NetPaise})
		case b.NetPaise > 0:
			owed = append(owed, side{i, b.NetPaise})
		}
	}
	sort.SliceStable(owe, func(a, b int) bool { return owe[a].v > owe[b].v })
	sort.SliceStable(owed, func(a, b int) bool { return owed[a].v > owed[b].v })
	out := []Payment{}
	for x, y := 0, 0; x < len(owe) && y < len(owed); {
		n := min(owe[x].v, owed[y].v)
		f, t := bs[owe[x].i], bs[owed[y].i]
		out = append(out, Payment{FromID: f.PartnerID, FromName: f.Name, ToID: t.PartnerID, ToName: t.Name, AmountPaise: n})
		owe[x].v -= n
		owed[y].v -= n
		if owe[x].v == 0 {
			x++
		}
		if owed[y].v == 0 {
			y++
		}
	}
	return out
}

// Balances answers where every partner stands, the fewest payments to even them out, and the payments made.
func (s *Service) Balances(ctx context.Context, a Actor) (Standing, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesView) {
		return Standing{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	rows, err := s.q.PartnerBalances(ctx)
	if err != nil {
		return Standing{}, fmt.Errorf("balances: %w", err)
	}
	mine := s.myPartner(ctx, s.q, a)
	out := Standing{Balances: []Balance{}, Settlements: []Settlement{}, RecordAny: mayManage(a)}
	for _, r := range rows {
		b := Balance{PartnerID: r.ID, Name: r.Name, Active: r.Active, Me: r.ID == mine, PaidPaise: r.PaidPaise, SharePaise: r.SharePaise,
			SentPaise: r.SentPaise, ReceivedPaise: r.ReceivedPaise}
		b.NetPaise = b.PaidPaise - b.SharePaise + b.SentPaise - b.ReceivedPaise
		// A partner who left and is square has nothing to show.
		if !b.Active && b.NetPaise == 0 {
			continue
		}
		out.Balances = append(out.Balances, b)
	}
	out.Payments = fewestPayments(out.Balances)
	// The asking partner first, the rest as the owner ordered them.
	sort.SliceStable(out.Balances, func(i, j int) bool { return out.Balances[i].Me && !out.Balances[j].Me })
	recent, err := s.q.RecentSettlements(ctx)
	if err != nil {
		return Standing{}, fmt.Errorf("payments: %w", err)
	}
	for _, r := range recent {
		st := Settlement{ID: r.ID, Status: r.Status, FromID: r.FromPartner, FromName: r.FromName, ToID: r.ToPartner, ToName: r.ToName,
			AmountPaise: r.AmountPaise, PaidOn: dayText(r.PaidOn), PaymentMode: r.PaymentMode, Note: r.Note, CreatedByName: r.CreatedByName,
			CreatedAt: r.CreatedAt}
		if r.DeletedByName != nil {
			st.DeletedByName = *r.DeletedByName
		}
		if r.DeleteReason != nil {
			st.DeleteReason = *r.DeleteReason
		}
		st.CanDelete = r.Status == "recorded" && (mayManage(a) || (a.ID != "" && a.ID == r.CreatedBy))
		out.Settlements = append(out.Settlements, st)
	}
	return out, nil
}

// cleanSettle checks a typed payment, with the problem per field.
func cleanSettle(in SettleInput, now time.Time) (SettleInput, map[string]string) {
	bad := map[string]string{}
	in.Note = strings.TrimSpace(in.Note)
	if !auth.IsUUID(in.FromID) {
		bad["from_id"] = "Choose who paid."
	}
	if !auth.IsUUID(in.ToID) {
		bad["to_id"] = "Choose who was paid."
	} else if in.ToID == in.FromID {
		bad["to_id"] = "Choose two different partners."
	}
	if in.AmountPaise <= 0 || in.AmountPaise > MaxTotalPaise {
		bad["amount_paise"] = "Give the amount paid."
	}
	if d, ok := parseDay(in.PaidOn); !ok {
		bad["paid_on"] = "Choose the day it was paid."
	} else if d.After(now.AddDate(0, 0, 1)) {
		bad["paid_on"] = "That day has not come yet."
	}
	if !payModes[in.PaymentMode] {
		bad["payment_mode"] = "Choose how it was paid."
	}
	if len([]rune(in.Note)) > 300 {
		bad["note"] = "Keep it to 300 letters."
	}
	return in, bad
}

// RecordSettlement records a payment from one partner to another. Owners, admins and finance record any; a partner
// without money rights records only one they paid or received.
func (s *Service) RecordSettlement(ctx context.Context, a Actor, in SettleInput) (Settlement, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesManage) {
		return Settlement{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	in, bad := cleanSettle(in, s.now())
	if len(bad) > 0 {
		return Settlement{}, fieldsProblem(bad)
	}
	var out Settlement
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		from, err := q.SettlementPartner(ctx, in.FromID)
		if noRows(err) {
			return fieldsProblem(map[string]string{"from_id": "Choose a partner from the list."})
		} else if err != nil {
			return err
		}
		to, err := q.SettlementPartner(ctx, in.ToID)
		if noRows(err) {
			return fieldsProblem(map[string]string{"to_id": "Choose a partner from the list."})
		} else if err != nil {
			return err
		}
		if mine := s.myPartner(ctx, q, a); !mayManage(a) && mine != in.FromID && mine != in.ToID {
			return problem(http.StatusForbidden, "FORBIDDEN", "You record only payments you made or received. The owner, admin or finance record the others.", nil)
		}
		paid, _ := parseDay(in.PaidOn)
		var by *string
		if auth.IsUUID(a.ID) {
			by = &a.ID
		}
		id, err := q.InsertSettlement(ctx, dbq.InsertSettlementParams{FromPartner: in.FromID, ToPartner: in.ToID, AmountPaise: in.AmountPaise,
			PaidOn: day(paid), PaymentMode: in.PaymentMode, Note: in.Note, CreatedBy: by, ByName: a.Name})
		if err != nil {
			return fmt.Errorf("record payment: %w", err)
		}
		out = Settlement{ID: id, Status: "recorded", FromID: in.FromID, FromName: from.Name, ToID: in.ToID, ToName: to.Name, AmountPaise: in.AmountPaise,
			PaidOn: in.PaidOn, PaymentMode: in.PaymentMode, Note: in.Note, CreatedByName: a.Name, CreatedAt: s.now(), CanDelete: true}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionSettlementRecorded, Entity: audit.EntitySettlement,
			EntityID: id, After: map[string]any{"from": from.Name, "to": to.Name, "amount": rupees(in.AmountPaise), "paid_on": in.PaidOn, "how": in.PaymentMode}})
	})
	if err != nil {
		return Settlement{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Payment recorded by %s: %s paid %s %s", a.Name, out.FromName, out.ToName, rupees(out.AmountPaise)), "settlement", out.ID)
	return out, nil
}

// DeleteSettlement marks a payment deleted with a reason; it leaves the balances and stays in the audit log. Owners,
// admins and finance delete any; anyone else only one they recorded.
func (s *Service) DeleteSettlement(ctx context.Context, a Actor, id, reason string) error {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesManage) {
		return problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	reason = strings.TrimSpace(reason)
	if n := len([]rune(reason)); n == 0 || n > maxReason {
		return fieldsProblem(map[string]string{"reason": "Say in a few words why it is deleted."})
	}
	if !auth.IsUUID(id) {
		return problem(http.StatusNotFound, "NOT_FOUND", "That payment is not here.", nil)
	}
	var label string
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		old, err := q.LockSettlement(ctx, id)
		if noRows(err) {
			return problem(http.StatusNotFound, "NOT_FOUND", "That payment is not here.", nil)
		} else if err != nil {
			return err
		}
		if !mayManage(a) && (a.ID == "" || a.ID != old.CreatedBy) {
			return problem(http.StatusForbidden, "FORBIDDEN", "Only the person who recorded it, or the owner, admin or finance, deletes this payment.", nil)
		}
		if old.Status != "recorded" {
			return nil // a second tap changes nothing
		}
		if err := q.DeleteSettlement(ctx, dbq.DeleteSettlementParams{ByName: a.Name, Reason: reason, ID: id}); err != nil {
			return fmt.Errorf("delete payment: %w", err)
		}
		label = fmt.Sprintf("%s paid %s %s", old.FromName, old.ToName, rupees(old.AmountPaise))
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionSettlementDeleted, Entity: audit.EntitySettlement,
			EntityID: id, After: map[string]any{"payment": label, "reason": reason}})
	})
	if err == nil && label != "" {
		slog.InfoContext(ctx, fmt.Sprintf("Payment deleted by %s: %s", a.Name, label), "settlement", id)
	}
	return err
}
