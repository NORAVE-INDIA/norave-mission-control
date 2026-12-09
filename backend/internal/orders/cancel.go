package orders

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// StorePost makes one signed call to the store's internal routes (outbox.Client.Post).
type StorePost func(ctx context.Context, path string, body []byte) (int, []byte, error)

// WithStore lets the service cancel and refund orders through the store, which holds the payment keys.
func (s *Service) WithStore(post StorePost) *Service {
	s.post = post
	return s
}

// WithOutbox sets the dispatcher that tells the store at once about a saved order step (dispatched, delivered, a new
// address or tracking number), so the shopper's email goes now instead of at the next scheduled tick.
func (s *Service) WithOutbox(d *outbox.Dispatcher) *Service {
	s.out = d
	return s
}

// sendNow sends the notices a committed change queued. It never fails the request: a notice not sent stays queued
// for the tick. An empty id is a notice queued before (the same step twice), so there is nothing new to send.
func (s *Service) sendNow(ctx context.Context, id string) {
	if id != "" {
		s.out.Dispatch(ctx, []string{id})
	}
}

// Actor is the person doing it, for the audit log and the order's timeline.
type Actor struct {
	ID   string
	Name string
}

// Cancelled is what Cancel answers: the refund the store made, "processed" once the money is on its way back and
// "pending" while the payment engine still has it.
type Cancelled struct {
	RefundStatus string `json:"refund_status"`
}

func problem(status int, code, msg string) error {
	return &httpapi.Problem{Status: status, Code: code, Message: msg}
}

// canCancel says whether Mission Control may ask for a cancel and refund: a paid order (the store checks again that
// it is not packed, under the order's lock), or a cancelled one whose money came in and whose refund has not gone
// through yet (a retry). captured says whether a payment was received.
func canCancel(status string, captured bool, refunds []Refund) error {
	if !captured {
		return problem(http.StatusConflict, "NOT_PAID", "No money was received for this order, so there is nothing to refund.")
	}
	switch status {
	case "paid", "packed":
		return nil
	case "cancelled":
		for _, r := range refunds {
			if r.Status == "processed" {
				return problem(http.StatusConflict, "ALREADY_REFUNDED", "This order is already refunded.")
			}
		}
		return nil
	case "refunded":
		return problem(http.StatusConflict, "ALREADY_REFUNDED", "This order is already refunded.")
	}
	return problem(http.StatusConflict, "CANNOT_CANCEL", "Only an order that has not left us can be cancelled here.")
}

// Cancel cancels a paid order that is not packed yet and refunds it in full. The store frees its batch pieces or
// returns its stock, writes the timeline and emails the shopper; asking again never refunds twice.
func (s *Service) Cancel(ctx context.Context, a Actor, id, reason string) (Cancelled, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 300 {
		return Cancelled{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the reason.",
			Fields: map[string]string{"reason": "Say why, in up to 300 letters."}}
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
	rows, err := s.q.OrderRefunds(ctx, id)
	if err != nil {
		return Cancelled{}, fmt.Errorf("order refunds: %w", err)
	}
	refunds := make([]Refund, 0, len(rows))
	for _, r := range rows {
		refunds = append(refunds, Refund{Status: v(r.Status)})
	}
	pays, err := s.q.OrderPayments(ctx, id)
	if err != nil {
		return Cancelled{}, fmt.Errorf("order payments: %w", err)
	}
	captured := false
	for _, p := range pays {
		captured = captured || v(p.Status) == "captured"
	}
	if err := canCancel(v(o.Status), captured, refunds); err != nil {
		return Cancelled{}, err
	}
	// A packed order has not left us: Mission Control cancels it first (its pieces go back to stock or the batch),
	// then the store refunds it as a cancelled order. If the refund does not go through, asking again finishes it.
	if v(o.Status) == "packed" {
		err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
			q := dbq.New(tx)
			if _, err := q.CancelPackedOrder(ctx, dbq.CancelPackedOrderParams{OrderID: id, Actor: actorOf(a), Note: reason, ExpectedVersion: v(o.Version)}); err != nil {
				return err
			}
			after := map[string]any{"number": v(o.Number), "status": "cancelled", "reason": reason}
			// Its invoice was issued at packing; nothing has left us, so it is cancelled with the order (13c-1).
			if s.inv != nil {
				number, err := s.inv.CancelForOrder(ctx, q, invoiceActor(a), v(o.Number), "Order cancelled before it left us: "+reason)
				if err != nil {
					return err
				}
				if number != "" {
					after["invoice_cancelled"] = number
				}
			}
			return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionPackedCancelled, Entity: "order", EntityID: id,
				Before: map[string]any{"number": v(o.Number), "status": "packed"}, After: after})
		})
		if err != nil {
			return Cancelled{}, moveErr(err)
		}
	}
	refund, err := s.storeRefund(ctx, a, id, v(o.Number), map[string]string{"reason": reason},
		problem(http.StatusConflict, "CANNOT_CANCEL", "This order can no longer be cancelled here. It may be packed already."))
	if err != nil {
		return Cancelled{}, err
	}
	retry := v(o.Status) == "cancelled"
	if err := audit.Record(ctx, s.q, audit.Entry{
		ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrderCancelled, Entity: "order", EntityID: id,
		Before: map[string]any{"number": v(o.Number), "status": v(o.Status)},
		After:  map[string]any{"number": v(o.Number), "status": "cancelled", "refund": refund, "reason": reason, "amount_paise": v(o.TotalPaise), "retry": retry},
	}); err != nil {
		// The refund is made and cannot be taken back; a missing audit row is logged loudly rather than reported as a failure.
		slog.ErrorContext(ctx, "Order refunded but its audit row was not written", "order", v(o.Number), "error", err)
	}
	slog.InfoContext(ctx, "Order cancelled and refunded", "order", v(o.Number), "by", a.Name, "amount_paise", v(o.TotalPaise), "refund", refund)
	return Cancelled{RefundStatus: refund}, nil
}

// storeRefund asks the store to refund the order in full (body carries the reason and, for an order that left us,
// after) and answers the refund's status. conflict is the answer when the store says the order cannot be refunded.
func (s *Service) storeRefund(ctx context.Context, a Actor, id, number string, body map[string]string, conflict error) (string, error) {
	body["actor"] = "mc:" + strings.ToLower(a.ID)
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	code, reply, err := s.post(ctx, "/internal/v1/orders/"+id+"/refund", raw)
	if err != nil && code == 0 {
		slog.WarnContext(ctx, "The store did not answer a refund", "order", number, "error", err)
		return "", problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store did not answer. Try again, an order is never refunded twice.")
	}
	switch code {
	case http.StatusOK:
	case http.StatusConflict:
		return "", conflict
	case http.StatusNotFound:
		return "", notFound()
	default:
		slog.WarnContext(ctx, "The store refused a refund", "order", number, "status", code)
		return "", problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store could not make the refund just now. Try again, an order is never refunded twice.")
	}
	var out struct {
		Status string `json:"status"`
	}
	// The store said yes; a reply cut short still means the refund is made, so it is shown as on its way.
	if json.Unmarshal(reply, &out) != nil || out.Status == "" {
		out.Status = "pending"
	}
	return out.Status, nil
}
