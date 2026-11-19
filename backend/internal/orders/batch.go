package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// roundBudget is how long one round keeps starting refunds; the screen asks again until none are left.
// shortcut: one slow payment engine answer can still carry a round past the request's time limit; the refund is then
// made anyway and the next round sees it, so a round per order is the upgrade if live refunds turn out slow.
const roundBudget = 5 * time.Second

// BatchRefunds is one round of refunding a batch's orders before it is called off.
type BatchRefunds struct {
	Refunded int            `json:"refunded"`
	Left     int            `json:"left"`
	Failed   []FailedRefund `json:"failed"`
}

// FailedRefund is an order that could not be refunded this round, with the reason in words.
type FailedRefund struct {
	Number  string `json:"number"`
	Message string `json:"message"`
}

// callableOff are the batch states a batch can still be called off from.
var callableOff = map[string]bool{"planned": true, "open": true, "closed": true, "being_made": true}

// RefundBatch cancels and refunds, one by one, the paid orders holding pieces of a batch that is being called off,
// for about roundBudget, then says how many are left. Each order gets its own timeline, email and audit row.
func (s *Service) RefundBatch(ctx context.Context, a Actor, batchID, reason string) (BatchRefunds, error) {
	why := batchReason(reason)
	if why == "" {
		return BatchRefunds{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the reason.",
			Fields: map[string]string{"reason": "Say why the batch is called off, in a few words."}}
	}
	if !uuidRe.MatchString(batchID) {
		return BatchRefunds{}, batchNotFound()
	}
	state, err := s.q.BatchState(ctx, batchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return BatchRefunds{}, batchNotFound()
	}
	if err != nil {
		return BatchRefunds{}, fmt.Errorf("batch state: %w", err)
	}
	if !callableOff[state] {
		return BatchRefunds{}, problem(http.StatusConflict, "CANNOT_CALL_OFF", "This batch can no longer be called off, so its orders stay as they are.")
	}
	rows, err := s.q.BatchOrdersToRefund(ctx, batchID)
	if err != nil {
		return BatchRefunds{}, fmt.Errorf("batch orders to refund: %w", err)
	}
	todo := make([]Row, 0, len(rows))
	for _, r := range rows {
		todo = append(todo, Row{ID: r.ID, Number: v(r.Number)})
	}
	out := refundRound(todo, time.Now, roundBudget, func() bool { return ctx.Err() != nil }, func(id string) error {
		_, err := s.Cancel(ctx, a, id, why)
		return err
	})
	left, err := s.q.BatchHeldOrders(ctx, batchID)
	if err != nil {
		return out, fmt.Errorf("count orders left: %w", err)
	}
	out.Left = int(left)
	slog.InfoContext(ctx, "Batch orders refunded for a call off", "by", a.Name, "refunded", out.Refunded, "failed", len(out.Failed), "left", out.Left)
	return out, nil
}

// refundRound refunds the orders in turn until the budget is spent or the person has gone. A failed order is noted
// and the rest go on.
func refundRound(todo []Row, now func() time.Time, budget time.Duration, gone func() bool, refund func(id string) error) BatchRefunds {
	out := BatchRefunds{Failed: []FailedRefund{}}
	stop := now().Add(budget)
	for _, o := range todo {
		if now().After(stop) || gone() {
			break
		}
		if err := refund(o.ID); err != nil {
			msg := "The refund did not go through. Try again, an order is never refunded twice."
			var p *httpapi.Problem
			if errors.As(err, &p) {
				msg = p.Message
			}
			out.Failed = append(out.Failed, FailedRefund{Number: o.Number, Message: msg})
			continue
		}
		out.Refunded++
	}
	return out
}

// batchReason is the reason each order's timeline shows, kept inside the 300 letters an order's reason may have.
func batchReason(reason string) string {
	why := strings.TrimSpace(reason)
	if len([]rune(why)) < 3 {
		return ""
	}
	r := []rune("Batch called off: " + why)
	if len(r) > 300 {
		r = r[:300]
	}
	return strings.TrimSpace(string(r))
}

func batchNotFound() error {
	return &httpapi.Problem{Status: http.StatusNotFound, Code: "BATCH_NOT_FOUND", Message: "That batch is not here."}
}
