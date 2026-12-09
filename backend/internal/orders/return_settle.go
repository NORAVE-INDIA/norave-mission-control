package orders

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Settle a return (5b5, PHASE-5B-RETURNS-PLAN.md). Once every piece is checked in, each piece of the request gets
// its outcome: refunded, sent in the size held for it on an exchange order (nothing to pay), or, when it did not come
// back fine, sent back to the shopper at NORAVÉ's cost with the reason. The store does it all in one save, refunds
// only those pieces and emails the shopper; Mission Control then credits the refunded and exchanged pieces on the
// order's invoice. Settling again finishes what did not go through, never twice. Who may: the people who pack and
// send settle without a refund; a refund is for owners and admins with a fresh code, like every refund.

// MaxSendBackReason is the most letters the reason a piece is sent back takes (the store's limit).
const MaxSendBackReason = 500

// SettleInput is each piece's outcome (refund, new_size or send_back) and, for a piece sent back, why.
type SettleInput struct {
	Lines          []SettlePiece `json:"lines" validate:"required,min=1,max=10,dive"`
	SendBackReason string        `json:"send_back_reason" validate:"max=2000"` // letters are counted here
}

// SettlePiece is one piece of the request, by its line, and what happens to it.
type SettlePiece struct {
	Line    string `json:"line" validate:"required"`
	Outcome string `json:"outcome" validate:"required,oneof=refund new_size send_back"`
}

// ReturnSettled is what settling says: the request's step, the refund and its step, the exchange order and the
// credit note ("" when there is none, as for a test order).
type ReturnSettled struct {
	State          string `json:"state"`
	RefundPaise    int64  `json:"refund_paise"`
	Refund         string `json:"refund"`
	ExchangeNumber string `json:"exchange_number"`
	CreditNote     string `json:"credit_note"`
}

// settleRule is why a piece cannot have this outcome, in plain words, or "" when it can. Every piece is checked in
// first; a new size goes out only for a piece that asked for one and came back fine; a piece sent back is one that
// did not come back fine. Refunding is always possible.
func settleRule(r dbq.ReturnToSettleRow, outcome string) string {
	name := strings.TrimSuffix(v(r.ProductName)+", "+v(r.Size), ", ")
	n := v(r.Quantity)
	switch {
	case r.Checked < n:
		return "Check in every piece of " + name + " first."
	case outcome == "new_size" && (v(r.Reason) != "size" || r.NewSize == ""):
		return name + " did not ask for another size. Refund it or send it back."
	case outcome == "new_size" && r.Fine < n:
		return name + " did not come back fine, so no new size goes out for it. Refund it or send it back."
	case outcome == "send_back" && r.Fine > 0:
		return name + " came back fine, so it is not sent back. Refund it or send the new size."
	}
	return ""
}

// creditWhy is the reason printed on a settled return's credit note.
func creditWhy(number string, lines []SettlePiece) string {
	refund, size := false, false
	for _, l := range lines {
		refund = refund || l.Outcome == "refund"
		size = size || l.Outcome == "new_size"
	}
	switch {
	case refund && size:
		return "Return " + number + ": pieces given back, refunded and exchanged for another size"
	case size:
		return "Return " + number + ": exchanged for another size"
	default:
		return "Return " + number + ": pieces given back and refunded"
	}
}

// storeCode is the error code in the store's answer, or "".
func storeCode(reply []byte) string {
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(reply, &e)
	return e.Error.Code
}

// SettleReturn settles a request that is back and checked in. mayRefund says the person may refund (orders.refund
// with a fresh code): without it a refunded piece is refused.
func (s *Service) SettleReturn(ctx context.Context, a Actor, id, number string, in SettleInput, mayRefund bool) (ReturnSettled, error) {
	number, reason := strings.ToUpper(strings.TrimSpace(number)), strings.TrimSpace(in.SendBackReason)
	if !uuidRe.MatchString(id) || !returnNumberRe.MatchString(number) {
		return ReturnSettled{}, notFound()
	}
	rows, err := s.q.ReturnToSettle(ctx, dbq.ReturnToSettleParams{OrderID: id, Number: number})
	if err != nil {
		return ReturnSettled{}, fmt.Errorf("read the request: %w", err)
	}
	if len(rows) == 0 {
		return ReturnSettled{}, notFound()
	}
	switch v(rows[0].State) {
	case "arrived", "refunded", "exchanged", "settled": // settled already: asked again, it finishes
	default:
		return ReturnSettled{}, problem(http.StatusConflict, "NOT_BACK", "This request is not back with us yet. It is settled once its pieces are checked in.")
	}
	byLine := map[string]dbq.ReturnToSettleRow{}
	for _, r := range rows {
		byLine[r.LineID] = r
	}
	bad, seen := map[string]string{}, map[string]bool{}
	refund, sendBack := false, false
	for _, l := range in.Lines {
		r, ok := byLine[l.Line]
		if !ok || seen[l.Line] {
			bad["lines"] = "Settle each piece of the request once."
			continue
		}
		seen[l.Line] = true
		if msg := settleRule(r, l.Outcome); msg != "" {
			bad[l.Line] = msg
		}
		refund = refund || l.Outcome == "refund"
		sendBack = sendBack || l.Outcome == "send_back"
	}
	if len(seen) != len(rows) && bad["lines"] == "" {
		bad["lines"] = "Settle every piece of the request together."
	}
	if !sendBack {
		reason = ""
	} else if n := utf8.RuneCountInString(reason); n < 3 || n > MaxSendBackReason {
		bad["send_back_reason"] = fmt.Sprintf("Say why it is sent back, in 3 to %d letters the shopper reads.", MaxSendBackReason)
	}
	if len(bad) > 0 {
		return ReturnSettled{}, fieldProblem(bad)
	}
	// Settled already with its refund through, asking again only finishes its credit note, so the people who settle
	// may do it. A refund not through yet is sent again by the store, so that asks for the people who refund.
	if refund && !mayRefund && (v(rows[0].State) == "arrived" || rows[0].RefundStatus != "processed") {
		return ReturnSettled{}, problem(http.StatusForbidden, "REFUND_NOT_ALLOWED", "Only owners and admins refund. Ask one of them, or send the new size or send it back.")
	}
	if s.post == nil {
		return ReturnSettled{}, problem(http.StatusServiceUnavailable, "STORE_NOT_SET_UP", "Mission Control cannot reach the store yet, so the request cannot be settled here.")
	}
	order := v(rows[0].OrderNumber)
	out, err := s.storeSettle(ctx, a, id, number, order, in.Lines, reason)
	if err != nil {
		return ReturnSettled{}, err
	}
	// The pieces refunded or exchanged reduce the supply invoiced at packing. The store's own record decides, so a
	// retry credits what was settled, whatever the form said.
	var picks []invoice.CreditPick
	for _, l := range out.Lines {
		if r, ok := byLine[l.Line]; ok && (l.Outcome == "refund" || l.Outcome == "new_size") && r.VariantID != "" {
			picks = append(picks, invoice.CreditPick{VariantID: r.VariantID, Quantity: int(v(r.Quantity))})
		}
	}
	res := ReturnSettled{State: out.State, RefundPaise: out.RefundPaise, Refund: out.Refund, ExchangeNumber: out.ExchangeNumber}
	if s.inv != nil && len(picks) > 0 {
		err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
			var err error
			res.CreditNote, err = s.inv.CreditLines(ctx, dbq.New(tx), invoiceActor(a), order, number, creditWhy(number, out.Lines), picks)
			return err
		})
		if err != nil {
			slog.ErrorContext(ctx, "Return settled but its credit note was not made", "order", order, "return", number, "error", err)
			return res, problem(http.StatusServiceUnavailable, "CREDIT_NOTE_NOT_MADE", "The request is settled, but its credit note was not made. Settle it again to finish. Nothing is refunded or sent twice.")
		}
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionReturnSettled, Entity: "order", EntityID: id,
		Before: map[string]any{"number": order, "return": number},
		After: map[string]any{"number": order, "return": number, "state": out.State, "lines": out.Lines, "send_back_reason": reason,
			"refund": out.Refund, "refund_paise": out.RefundPaise, "exchange": out.ExchangeNumber, "credit_note": res.CreditNote, "retry": out.Again}}); err != nil {
		// Settled with the store and cannot be taken back; a missing audit row is logged loudly rather than reported as a failure.
		slog.ErrorContext(ctx, "Return settled but its audit row was not written", "order", order, "return", number, "error", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Return %s on %s settled by %s", number, order, a.Name), "state", out.State,
		"refund_paise", out.RefundPaise, "exchange", out.ExchangeNumber, "credit_note", res.CreditNote, "retry", out.Again)
	return res, nil
}

// storeSettled is the store's answer to a settle.
type storeSettled struct {
	State          string        `json:"state"`
	RefundPaise    int64         `json:"refund_paise"`
	Refund         string        `json:"refund"`
	ExchangeNumber string        `json:"exchange_number"`
	Lines          []SettlePiece `json:"lines"`
	Again          bool          `json:"again"`
}

// storeSettle asks the store to settle the request and reads its answer, each refusal in plain words.
func (s *Service) storeSettle(ctx context.Context, a Actor, id, number, order string, lines []SettlePiece, reason string) (storeSettled, error) {
	body, err := json.Marshal(map[string]any{"actor": "mc:" + strings.ToLower(a.ID), "lines": lines, "send_back_reason": reason})
	if err != nil {
		return storeSettled{}, err
	}
	code, reply, err := s.post(ctx, "/internal/v1/orders/"+id+"/returns/"+number+"/settle", body)
	if err != nil && code == 0 {
		slog.WarnContext(ctx, "The store did not answer a return settle", "order", order, "return", number, "error", err)
		return storeSettled{}, problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store did not answer. Try again, a request is never settled twice.")
	}
	switch code {
	case http.StatusOK:
	case http.StatusNotFound:
		return storeSettled{}, notFound()
	case http.StatusConflict:
		switch storeCode(reply) {
		case "SIZE_GONE":
			return storeSettled{}, problem(http.StatusConflict, "SIZE_GONE", "The size held for the exchange is no longer there. Refund the piece instead.")
		case "SETTLE_CLASH":
			return storeSettled{}, problem(http.StatusConflict, "SETTLE_CLASH", "A new size and a piece sent back are the same size, so they cannot go out on one order. Settle one of them another way.")
		case "REFUND_TOO_MUCH":
			return storeSettled{}, problem(http.StatusConflict, "REFUND_TOO_MUCH", "This refund would give back more than was paid for the order. Check the order's earlier refunds.")
		case "CANNOT_REFUND":
			return storeSettled{}, problem(http.StatusConflict, "CANNOT_REFUND", "The store could not refund this order. Open it again to see where it is.")
		default:
			return storeSettled{}, problem(http.StatusConflict, "RETURN_MOVED", "This request is not waiting to be settled. It may have been settled a moment ago, so open the order again.")
		}
	case http.StatusUnauthorized, http.StatusBadRequest:
		// A setup fault or a rule the form should have caught: trying again will not help.
		slog.ErrorContext(ctx, "The store refused a return settle", "order", order, "return", number, "status", code, "code", storeCode(reply))
		return storeSettled{}, problem(http.StatusBadGateway, "STORE_REFUSED", "The store refused this. Open the order again, and if it happens again check the store connection in Integrations.")
	default:
		slog.WarnContext(ctx, "The store could not settle a return", "order", order, "return", number, "status", code)
		return storeSettled{}, problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store could not settle the request just now. Try again, a request is never settled twice.")
	}
	var out storeSettled
	if err := json.Unmarshal(reply, &out); err != nil || out.State == "" {
		// Settled, but the answer was cut short: settling again reads it.
		slog.WarnContext(ctx, "The store settled a return but its answer could not be read", "order", order, "return", number)
		return storeSettled{}, problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store settled the request but its answer was cut short. Settle it again to finish, nothing happens twice.")
	}
	return out, nil
}
