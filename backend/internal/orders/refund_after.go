package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Refund after it left us (13b-3d): an order on its way whose parcel came back to us, or that the courier lost, is
// refunded in full from its page. In one save the order is returned (the store's rule puts Ready to ship pieces back
// in stock), the stock is corrected for what that rule leaves out, the invoice is credited in full and the came back
// mark is settled. Then the store refunds and emails the shopper. Asking again finishes a refund that did not go through.

// afterWords is what happened, as the order's timeline, the stock note and the audit log say it.
var afterWords = map[string]string{"came_back": "Came back to us", "lost": "Lost by the courier"}

// RefundAfterInput is the Refund form: what happened and why the refund is made (printed on the credit note).
type RefundAfterInput struct {
	After  string `json:"after" validate:"max=20"`
	Reason string `json:"reason" validate:"max=1200"`
}

// RefundAfterLeft refunds in full an order that left us and came back, or was lost.
func (s *Service) RefundAfterLeft(ctx context.Context, a Actor, id string, in RefundAfterInput) (Cancelled, error) {
	words, ok := afterWords[in.After]
	reason := strings.TrimSpace(in.Reason)
	bad := map[string]string{}
	if !ok {
		bad["after"] = "Choose whether it came back or was lost."
	}
	// 250 letters, so "Lost by the courier: " and the reason fit the store's 300 (clipped below all the same).
	if n := utf8.RuneCountInString(reason); n < 3 || n > 250 {
		bad["reason"] = "Say why, in 3 to 250 letters."
	}
	if len(bad) > 0 {
		return Cancelled{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the form.", Fields: bad}
	}
	if !uuidRe.MatchString(id) {
		return Cancelled{}, notFound()
	}
	if s.post == nil {
		return Cancelled{}, problem(http.StatusServiceUnavailable, "STORE_NOT_SET_UP", "Mission Control cannot reach the store yet, so orders cannot be refunded here.")
	}
	o, err := s.q.OrderGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Cancelled{}, notFound()
	}
	if err != nil {
		return Cancelled{}, fmt.Errorf("get order: %w", err)
	}
	if o.ExchangeOf != "" {
		// Nothing was paid on an exchange order (5b5): its pieces are settled on the return of the first order.
		return Cancelled{}, problem(http.StatusConflict, "EXCHANGE_ORDER", "This is an exchange for order "+o.ExchangeOf+", so nothing was paid on it to refund.")
	}
	if err := s.refundable(ctx, id); err != nil {
		return Cancelled{}, err
	}
	number, credit := v(o.Number), ""
	switch v(o.Status) {
	case "returned":
		// Moved already and the refund did not go through: ask the store again. What happened is read from the
		// order (a mark settled as refunded is come back), so the shopper's email is right whatever the form said.
		here, err := s.q.ReturnedHere(ctx, id)
		if err != nil {
			return Cancelled{}, err
		}
		if !here.Ours {
			return Cancelled{}, problem(http.StatusConflict, "NOT_RETURNED_HERE", "This order was not returned with Refund, so it is not refunded here.")
		}
		in.After = map[bool]string{true: "came_back", false: "lost"}[here.Back]
		words = afterWords[in.After]
	case "shipped":
		if credit, err = s.returnOrder(ctx, a, id, in.After, words+": "+reason); err != nil {
			return Cancelled{}, err
		}
	default:
		return Cancelled{}, problem(http.StatusConflict, "NOT_ON_ITS_WAY", "Only an order on its way can be refunded as come back or lost.")
	}
	refund, err := s.storeRefund(ctx, a, id, number, map[string]string{"reason": clip(words+": "+reason, 300), "after": in.After},
		problem(http.StatusConflict, "CANNOT_REFUND", "The store could not refund this order. Open it again to see where it is."))
	if err != nil {
		return Cancelled{}, err
	}
	// The money's outcome, after the store answered (a retry too), as Cancel records it.
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionReturnRefunded, Entity: "order", EntityID: id,
		After: map[string]any{"number": number, "after": in.After, "refund": refund, "amount_paise": v(o.TotalPaise), "retry": v(o.Status) == "returned"}}); err != nil {
		// The refund is made and cannot be taken back; a missing audit row is logged loudly rather than reported as a failure.
		slog.ErrorContext(ctx, "Order refunded but its audit row was not written", "order", number, "error", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Order %s refunded after it left us, %s", number, strings.ToLower(words)), "by", a.Name,
		"amount_paise", v(o.TotalPaise), "refund", refund, "credit_note", credit)
	return Cancelled{RefundStatus: refund}, nil
}

// refundable refuses an order whose money never came in, or that is refunded already.
func (s *Service) refundable(ctx context.Context, id string) error {
	pays, err := s.q.OrderPayments(ctx, id)
	if err != nil {
		return fmt.Errorf("order payments: %w", err)
	}
	captured := false
	for _, p := range pays {
		captured = captured || v(p.Status) == "captured"
	}
	if !captured {
		return problem(http.StatusConflict, "NOT_PAID", "No money was received for this order, so there is nothing to refund.")
	}
	refunds, err := s.q.OrderRefunds(ctx, id)
	if err != nil {
		return fmt.Errorf("order refunds: %w", err)
	}
	for _, r := range refunds {
		if v(r.Status) == "processed" {
			return problem(http.StatusConflict, "ALREADY_REFUNDED", "This order is already refunded.")
		}
	}
	return nil
}

// returnOrder is the one save: the order returned, its stock corrected, its invoice credited and its mark settled,
// audited. It answers the credit note's number ("" for a test order or one without an invoice).
func (s *Service) returnOrder(ctx context.Context, a Actor, id, after, note string) (string, error) {
	actor := "mc:" + strings.ToLower(a.ID)
	var credit string
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := q.LockOrderStep(ctx, id); err != nil {
			return err
		}
		o, err := q.OrderGet(ctx, id)
		if err != nil {
			return err
		}
		if v(o.Status) != "shipped" {
			return problem(http.StatusConflict, "NOT_ON_ITS_WAY", "This order changed while you were here. Open it again.")
		}
		// A parcel back with us is refunded as come back, never as lost: its pieces are here.
		_, openErr := q.OpenParcelReturn(ctx, id)
		back := openErr == nil
		if openErr != nil && !errors.Is(openErr, pgx.ErrNoRows) {
			return openErr
		}
		if after == "came_back" && !back {
			return problem(http.StatusConflict, "NOT_BACK", "Mark the parcel as come back to us first.")
		}
		if after == "lost" && back {
			return problem(http.StatusConflict, "BACK_WITH_US", "This parcel is back with us. Refund it as come back to us.")
		}
		if _, err := q.ReturnOrder(ctx, dbq.ReturnOrderParams{OrderID: id, Actor: actor, Note: note, ExpectedVersion: v(o.Version)}); err != nil {
			return moveErr(err)
		}
		stock := dbq.ReturnedLinesStockParams{OrderID: id, Actor: nameOf(a), Mode: "add", PreOrder: true,
			Note: "Came back to us, order " + v(o.Number) + ": a pre-order piece now ready to ship"}
		if after == "lost" {
			stock = dbq.ReturnedLinesStockParams{OrderID: id, Actor: nameOf(a), Mode: "remove", PreOrder: false,
				Note: "Lost by the courier, order " + v(o.Number) + ": claim it from the courier"}
		}
		moved, err := q.ReturnedLinesStock(ctx, stock)
		if err != nil {
			return err
		}
		if s.inv != nil {
			if credit, err = s.inv.CreditForOrder(ctx, q, invoiceActor(a), v(o.Number), note); err != nil {
				return err
			}
		}
		if back {
			if _, err := q.SettleParcelReturn(ctx, dbq.SettleParcelReturnParams{OrderID: id, How: "refunded", ByName: nameOf(a)}); err != nil {
				return err
			}
		}
		pieces := make([]string, 0, len(moved))
		for _, m := range moved {
			pieces = append(pieces, fmt.Sprintf("%s %+d", v(m.Sku), m.Delta))
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrderReturned, Entity: "order", EntityID: id,
			Before: map[string]any{"number": v(o.Number), "status": "shipped"},
			After:  map[string]any{"number": v(o.Number), "status": "returned", "after": after, "reason": note, "credit_note": credit, "stock": pieces}})
	})
	return credit, err
}

// clip keeps s to at most n bytes without cutting a letter in two (the store counts bytes).
func clip(s string, n int) string {
	for len(s) > n {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}
