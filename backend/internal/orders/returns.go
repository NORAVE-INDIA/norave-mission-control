package orders

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Returns and exchanges (Phase 5b2, PHASE-5B-RETURNS-PLAN.md). On a delivered order, within 7 days, the shopper asks
// on the store to return a damaged or wrong piece (with photos) or to exchange a piece for another size, which the
// store holds at once. Mission Control:
//   - lists every order with a request in progress under Orders, Returns, those waiting for an answer first;
//   - shows the request on the order: pieces, reasons, the size asked for and the photos (photos only for people who
//     may see the shopper's details, like the packing photo);
//   - lets the people who pack and send approve it, or refuse it with words the shopper reads and is emailed; the
//     store lets a held size go in the same step. The pickup (5b3), arrival (5b4) and refund or new size (5b5) follow.

// MaxRefuseReason is the most letters a refusal's reason takes (the store's limit).
const MaxRefuseReason = 500

var returnNumberRe = regexp.MustCompile(`^R-[0-9]{1,9}$`)

// ReturnRequest is one return or exchange on an order, as the team sees it.
type ReturnRequest struct {
	Number string `json:"number"`
	// State is asked, approved, refused, pickup_booked, on_its_way, arrived, refunded, exchanged, settled (some pieces
	// refunded or sent back, others exchanged) or called_off.
	State string `json:"state"`
	// Exchange says a piece changes size, so the store holds that size.
	Exchange     bool       `json:"exchange"`
	RefuseReason string     `json:"refuse_reason"`
	AskedAt      time.Time  `json:"asked_at"`
	ClosedAt     *time.Time `json:"closed_at"`
	DecidedAt    *time.Time `json:"decided_at"`
	// DecidedBy is the team member who approved or refused, by name.
	DecidedBy string `json:"decided_by"`
	// Photos is how many photos came with it; GET .../returns/{number}/photos/{n} shows each.
	Photos int32         `json:"photos"`
	Pieces []ReturnPiece `json:"pieces"`
	// Pickup is the return's pickup once one is booked or being booked (5b3), nil before.
	Pickup *ReturnPickupView `json:"pickup"`
	// Once settled (5b5): who settled it, why pieces were sent back, the exchange order (new sizes and pieces sent
	// back go out on it) and the request's own refund (status "" when nothing was refunded).
	SettledBy       string `json:"settled_by"`
	SendBackReason  string `json:"send_back_reason"`
	ExchangeOrderID string `json:"exchange_order_id"`
	ExchangeNumber  string `json:"exchange_number"`
	Refund          string `json:"refund"`
	RefundPaise     int64  `json:"refund_paise"`
}

// ReturnPickupView is a return's pickup on its order: what the store keeps (the courier, its tracking number and the
// day it comes) and, when it was booked with Shiprocket, whether the pickup itself was booked and who booked it.
type ReturnPickupView struct {
	ReturnPickup
	Shiprocket bool   `json:"shiprocket"`
	By         string `json:"by"`
	Busy       bool   `json:"busy"` // someone is booking it now
}

// ReturnPiece is one piece of a request: the piece as bought, how many, why, and the size asked for; once it is
// back, how many are still to check and the checks made (5b4).
type ReturnPiece struct {
	Line     string `json:"line"`
	Name     string `json:"name"`
	Size     string `json:"size"`
	Colour   string `json:"colour"`
	Quantity int32  `json:"quantity"`
	// Reason is damaged, wrong or size.
	Reason  string `json:"reason"`
	NewSize string `json:"new_size"`
	// Left is how many are still to check in; Checks are the checks made, the oldest first.
	Left   int32         `json:"left"`
	Checks []ReturnCheck `json:"checks"`
	// Outcome is refund, new_size or send_back once settled (5b5), "" before; RefundPaise is what its refund gave back.
	Outcome     string `json:"outcome"`
	RefundPaise int64  `json:"refund_paise"`
}

// returns adds the order's return and exchange requests, the newest first.
func (s *Service) returns(ctx context.Context, d *Detail) error {
	rows, err := s.q.OrderReturnRequests(ctx, d.ID)
	if err != nil {
		return fmt.Errorf("order returns: %w", err)
	}
	d.Returns = make([]ReturnRequest, 0, len(rows))
	if len(rows) == 0 {
		return nil
	}
	pieces, err := s.q.OrderReturnPieces(ctx, d.ID)
	if err != nil {
		return fmt.Errorf("order return pieces: %w", err)
	}
	bookings, err := s.q.OrderReturnBookings(ctx, d.ID)
	if err != nil {
		return fmt.Errorf("order return bookings: %w", err)
	}
	checks, err := s.q.OrderReturnChecks(ctx, d.ID)
	if err != nil {
		return fmt.Errorf("order return checks: %w", err)
	}
	for _, r := range rows {
		req := ReturnRequest{Number: v(r.Number), State: v(r.State), Exchange: r.Exchange, RefuseReason: v(r.RefuseReason),
			AskedAt: at(r.AskedAt), ClosedAt: atOrNil(r.ClosedAt), DecidedAt: atOrNil(r.DecidedAt),
			DecidedBy: deciderName(v(r.DecidedBy), r.DecidedByName), Photos: r.Photos, Pieces: []ReturnPiece{},
			SettledBy: r.SettledByName, SendBackReason: v(r.SendBackReason), ExchangeOrderID: r.ExchangeOrderID, ExchangeNumber: r.ExchangeNumber,
			Refund: r.RefundStatus, RefundPaise: r.RefundPaise}
		for _, p := range pieces {
			if v(p.Number) == req.Number {
				req.Pieces = append(req.Pieces, piece(p, checks))
			}
		}
		req.Pickup = pickupView(r, bookings)
		d.Returns = append(d.Returns, req)
	}
	return nil
}

// ReturnPhoto is one photo of a request (1 to 4), as the shopper sent it: a JPEG the store checked.
func (s *Service) ReturnPhoto(ctx context.Context, id, number string, n int) ([]byte, error) {
	number = strings.ToUpper(strings.TrimSpace(number))
	if !uuidRe.MatchString(id) || !returnNumberRe.MatchString(number) || n < 1 || n > 4 {
		return nil, notFound()
	}
	img, err := s.q.ReturnPhoto(ctx, dbq.ReturnPhotoParams{OrderID: id, Number: number, Position: int16(n)}) //nolint:gosec // 1 to 4
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, problem(http.StatusNotFound, "NOT_FOUND", "This photo is not there.")
	}
	if err != nil {
		return nil, fmt.Errorf("read return photo: %w", err)
	}
	// Sent as image/jpeg: anything that does not start like a JPEG is never sent at all.
	if !bytes.HasPrefix(img, []byte{0xFF, 0xD8, 0xFF}) {
		slog.WarnContext(ctx, "A return photo is not a JPEG, it is not shown", "return", number)
		return nil, problem(http.StatusNotFound, "NOT_FOUND", "This photo is not there.")
	}
	return img, nil
}

// ReturnAnswer is what the team sends: approve, or refuse with words the shopper reads.
type ReturnAnswer struct {
	Action string `json:"action" validate:"required,oneof=approve refuse"`
	Reason string `json:"reason" validate:"max=2000"` // letters are counted here (MaxRefuseReason)
}

// Answered is what AnswerReturn says: the request's new step.
type Answered struct {
	State string `json:"state"`
}

// AnswerReturn approves a waiting request, or refuses one that waits or is approved with no pickup booked yet. The
// store writes it, lets a held size go on a refusal and emails the shopper the reason. Who may: orders.fulfil (the
// people who pack and send: owners, admins and operations).
func (s *Service) AnswerReturn(ctx context.Context, a Actor, id, number string, in ReturnAnswer) (Answered, error) {
	number, reason := strings.ToUpper(strings.TrimSpace(number)), strings.TrimSpace(in.Reason)
	if !uuidRe.MatchString(id) || !returnNumberRe.MatchString(number) {
		return Answered{}, notFound()
	}
	state := "approved"
	switch in.Action {
	case "approve":
		reason = ""
	case "refuse":
		state = "refused"
		if reason == "" {
			return Answered{}, fieldProblem(map[string]string{"reason": "Say why, in words the shopper reads."})
		}
		if utf8.RuneCountInString(reason) > MaxRefuseReason {
			return Answered{}, fieldProblem(map[string]string{"reason": fmt.Sprintf("Write up to %d letters.", MaxRefuseReason)})
		}
	default:
		return Answered{}, fieldProblem(map[string]string{"action": "Choose approve or refuse."})
	}
	if s.post == nil {
		return Answered{}, problem(http.StatusServiceUnavailable, "STORE_NOT_SET_UP", "Mission Control cannot reach the store yet, so the request cannot be answered here.")
	}
	o, err := s.q.OrderReturnNumber(ctx, dbq.OrderReturnNumberParams{OrderID: id, Number: number})
	if err != nil || !o.Found {
		return Answered{}, notFound()
	}
	body, err := json.Marshal(map[string]string{"actor": "mc:" + strings.ToLower(a.ID), "reason": reason})
	if err != nil {
		return Answered{}, err
	}
	code, _, err := s.post(ctx, "/internal/v1/orders/"+id+"/returns/"+number+"/"+in.Action, body)
	if err != nil && code == 0 {
		slog.WarnContext(ctx, "The store did not answer a return decision", "order", v(o.Number), "return", number, "error", err)
		return Answered{}, problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store did not answer. Try again.")
	}
	switch code {
	case http.StatusOK:
	case http.StatusConflict:
		return Answered{}, problem(http.StatusConflict, "RETURN_MOVED", "This request no longer waits for an answer. It may have been answered or called off a moment ago.")
	case http.StatusUnauthorized, http.StatusBadRequest:
		// A setup fault, not a passing one: trying again will not help.
		slog.ErrorContext(ctx, "The store refused a return decision", "order", v(o.Number), "return", number, "status", code)
		return Answered{}, problem(http.StatusBadGateway, "STORE_REFUSED", "The store refused this. Check the store connection in Integrations, then try again.")
	default:
		slog.WarnContext(ctx, "The store could not answer a return", "order", v(o.Number), "return", number, "status", code)
		return Answered{}, problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store could not answer the request just now. Try again.")
	}
	action := audit.ActionReturnApproved
	if state == "refused" {
		action = audit.ActionReturnRefused
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: action, Entity: "order", EntityID: id,
		Before: map[string]any{"number": v(o.Number), "return": number},
		After:  map[string]any{"number": v(o.Number), "return": number, "state": state, "reason": reason}}); err != nil {
		slog.ErrorContext(ctx, "Return answered but its audit row was not written", "order", v(o.Number), "return", number, "error", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Return %s on %s %s by %s", number, v(o.Number), state, a.Name))
	return Answered{State: state}, nil
}

// pickupView is a request's pickup: the store's when it has one, else a Shiprocket booking the store has not heard of
// yet (it stopped half way and is booked again to finish), nil when there is neither.
func pickupView(r dbq.OrderReturnRequestsRow, bookings []dbq.OrderReturnBookingsRow) *ReturnPickupView {
	var out *ReturnPickupView
	for _, b := range bookings {
		if b.RequestID != r.RequestID {
			continue
		}
		busy := b.ClaimedAt != nil && time.Since(*b.ClaimedAt) < 2*time.Minute
		if b.SrShipmentID == nil && !busy {
			break // refused before Shiprocket got anything
		}
		out = &ReturnPickupView{ReturnPickup: ReturnPickup{Courier: v(b.CourierName), Tracking: v(b.Awb), PickupError: v(b.PickupError)},
			Shiprocket: true, By: b.BookedByName, Busy: busy}
		if b.PickupOn.Valid {
			out.PickupOn = b.PickupOn.Time.Format(time.DateOnly)
		}
	}
	if r.PickupAwb == nil {
		return out
	}
	if out == nil || !strings.EqualFold(out.Tracking, *r.PickupAwb) {
		out = &ReturnPickupView{} // booked by hand: the store's words only
	}
	out.Courier, out.Tracking = v(r.PickupCourier), *r.PickupAwb
	if r.PickupOn.Valid {
		out.PickupOn = r.PickupOn.Time.Format(time.DateOnly)
	}
	if v(r.State) != "pickup_booked" {
		out.PickupError = "" // collected: a failed ask no longer matters
	}
	return out
}
