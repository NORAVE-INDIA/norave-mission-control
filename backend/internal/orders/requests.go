package orders

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// Cancellation requests (S10a1-2, owner choice 2 Dec 2026). A shopper asks to cancel a paid order that is not packed
// yet on the store; the store keeps the request and emails the shopper, and Mission Control:
//   - alerts the team by email (the order alerts job, to the people who get order alerts);
//   - lists the order under Cancellation requests and leaves it out of To pack; Pack refuses it;
//   - lets an owner or admin accept it with Cancel and refund (the store closes the request as it refunds), or mark
//     that the shopper kept the order after speaking with them (Keep below), which emails the shopper.
// A request nobody settles is accepted after AcceptAfter (by the store on a paid order, here on a packed one, see
// AcceptDuePacked), so a full refund before dispatch always holds.

// AcceptAfter is how long the store waits before it accepts a request by itself (the store's checkout.AcceptAfter).
const AcceptAfter = 24 * time.Hour

// CancelRequest is one request to cancel on an order, as the team sees it.
type CancelRequest struct {
	State       string     `json:"state"` // open, accepted or kept
	Reason      string     `json:"reason"`
	RequestedAt time.Time  `json:"requested_at"`
	DecidedAt   *time.Time `json:"decided_at"`
	// DecidedBy is who settled it in words: a team member's name, "The shopper", or the store after a day.
	DecidedBy string `json:"decided_by"`
	Note      string `json:"note"`
	// AcceptBy is when the store accepts an open request by itself.
	AcceptBy *time.Time `json:"accept_by,omitempty"`
}

// deciderName says who settled a request.
func deciderName(actor, name string) string {
	switch {
	case name != "":
		return name
	case actor == "shopper":
		return "The shopper"
	case actor == "store":
		return "The store, after a day"
	case strings.HasPrefix(actor, "mc:"):
		return "A former team member"
	}
	return ""
}

// requests adds the order's requests to cancel, the newest first.
func (s *Service) requests(ctx context.Context, d *Detail) error {
	rows, err := s.q.OrderCancelRequests(ctx, d.ID)
	if err != nil {
		return fmt.Errorf("order cancel requests: %w", err)
	}
	d.CancelRequests = make([]CancelRequest, 0, len(rows))
	for _, r := range rows {
		c := CancelRequest{State: v(r.State), Reason: v(r.Reason), RequestedAt: at(r.RequestedAt), DecidedAt: atOrNil(r.DecidedAt),
			DecidedBy: deciderName(r.DecidedBy, r.DecidedByName), Note: v(r.Note)}
		if c.State == "open" {
			by := c.RequestedAt.Add(AcceptAfter)
			c.AcceptBy = &by
		}
		d.CancelRequests = append(d.CancelRequests, c)
	}
	return nil
}

// askedToCancel refuses packing or dispatching an order the shopper asked to cancel (step says which). It runs inside
// that step's transaction after taking the store's own lock on the order, so a request and the step never pass.
func askedToCancel(ctx context.Context, q *dbq.Queries, id, step string) error {
	if err := q.LockOrderStep(ctx, id); err != nil {
		return fmt.Errorf("lock order: %w", err)
	}
	asked, err := q.OrderCancelAsked(ctx, id)
	if err != nil {
		return fmt.Errorf("read cancel request: %w", err)
	}
	if asked {
		return problem(http.StatusConflict, "CANCEL_REQUESTED", "The shopper asked to cancel this order. Accept it with Cancel and refund, or mark that they kept the order, before "+step+".")
	}
	return nil
}

// Kept is what Keep answers: whether an open request was closed.
type Kept struct {
	Kept bool `json:"kept"`
}

// Keep marks that the shopper kept the order after the team spoke with them: the store closes the request and emails
// the shopper that their order goes ahead. note says what was agreed. Who may: orders.refund (owners and admins).
func (s *Service) Keep(ctx context.Context, a Actor, id, note string) (Kept, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 300 {
		return Kept{}, invalid("note", "Write up to 300 letters.")
	}
	if !uuidRe.MatchString(id) {
		return Kept{}, notFound()
	}
	if s.post == nil {
		return Kept{}, problem(http.StatusServiceUnavailable, "STORE_NOT_SET_UP", "Mission Control cannot reach the store yet, so the request cannot be closed here.")
	}
	o, err := s.q.OrderGet(ctx, id)
	if err != nil {
		return Kept{}, notFound()
	}
	body, err := json.Marshal(map[string]string{"actor": "mc:" + strings.ToLower(a.ID), "note": note})
	if err != nil {
		return Kept{}, err
	}
	code, reply, err := s.post(ctx, "/internal/v1/orders/"+id+"/keep", body)
	if err != nil && code == 0 {
		slog.WarnContext(ctx, "The store did not answer a kept order", "order", v(o.Number), "error", err)
		return Kept{}, problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store did not answer. Try again.")
	}
	switch code {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusBadRequest:
		// A setup fault, not a passing one: trying again will not help.
		slog.ErrorContext(ctx, "The store refused a kept order", "order", v(o.Number), "status", code)
		return Kept{}, problem(http.StatusBadGateway, "STORE_REFUSED", "The store refused this. Check the store connection in Integrations, then try again.")
	default:
		slog.WarnContext(ctx, "The store could not close a request", "order", v(o.Number), "status", code)
		return Kept{}, problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store could not close the request just now. Try again.")
	}
	var out Kept
	if json.Unmarshal(reply, &out) != nil {
		out.Kept = true // the store said yes; a reply cut short still means the request is closed
	}
	if !out.Kept {
		return out, problem(http.StatusConflict, "NO_REQUEST", "This order has no open request to cancel any more. It may have been settled a moment ago.")
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionCancelRequestKept, Entity: "order", EntityID: id,
		Before: map[string]any{"number": v(o.Number), "cancel_request": "open"},
		After:  map[string]any{"number": v(o.Number), "cancel_request": "kept", "note": note}}); err != nil {
		slog.ErrorContext(ctx, "Request closed but its audit row was not written", "order", v(o.Number), "error", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Order %s goes ahead: %s marked that the shopper kept it", v(o.Number), a.Name))
	return out, nil
}

// SendCancelAlerts emails the people who get order alerts about each new request to cancel, once per request, the
// same way as SendAlerts. Answers how many requests it alerted.
func (s *Service) SendCancelAlerts(ctx context.Context, sender mail.Sender, from, base string) (int, error) {
	if sender == nil {
		return 0, errors.New("email is not set up: add Gmail or Resend in Integrations")
	}
	due, err := s.q.CancelRequestAlertsDue(ctx)
	if err != nil || len(due) == 0 {
		return 0, err
	}
	people, err := s.q.OrderAlertRecipients(ctx)
	if err != nil {
		return 0, fmt.Errorf("read who gets order alerts: %w", err)
	}
	sent := 0
	var errs []error
	for _, r := range due {
		if ctx.Err() != nil {
			break
		}
		if n, err := s.q.ClaimCancelRequestAlert(ctx, r.ID); err != nil || n == 0 {
			if err != nil {
				errs = append(errs, fmt.Errorf("claim the request alert of %s: %w", v(r.Number), err))
			}
			continue
		}
		if mail.NoMailbox(r.ShopperEmail) && !s.alertTests {
			// A test's order (its shopper's address can never get email): claimed and told to no one.
			if err := s.q.SetCancelRequestAlertSent(ctx, dbq.SetCancelRequestAlertSentParams{RequestID: r.ID, SentTo: 0}); err != nil {
				slog.WarnContext(ctx, "Cancel request alert of a test order not set aside", "order", v(r.Number), "error", err)
			}
			continue
		}
		ok := 0
		for _, p := range people {
			msg := CancelAlertMessage(r, p.FullName, base)
			msg.From, msg.To = from, p.Email
			if _, err := sender.Send(ctx, msg); err != nil {
				if errors.Is(err, mail.ErrNoMailbox) {
					continue // a test account (qa.invalid): nothing to tell, nothing to warn about
				}
				slog.WarnContext(ctx, "Cancel request alert not sent", "order", v(r.Number), "to", p.FullName, "error", err)
				continue
			}
			ok++
		}
		if ok == 0 && len(people) > 0 {
			if err := s.q.ReleaseCancelRequestAlert(ctx, r.ID); err != nil {
				slog.WarnContext(ctx, "Cancel request alert could not be let go for a retry", "order", v(r.Number), "error", err)
			}
			continue
		}
		if err := s.q.SetCancelRequestAlertSent(ctx, dbq.SetCancelRequestAlertSentParams{RequestID: r.ID, SentTo: int32(ok)}); err != nil { //nolint:gosec // a team of a few people
			slog.WarnContext(ctx, "Cancel request alert sent but not counted", "order", v(r.Number), "error", err)
		}
		slog.InfoContext(ctx, fmt.Sprintf("Cancel request alert for %s emailed to %d people", v(r.Number), ok))
		sent++
	}
	return sent, errors.Join(errs...)
}

// CancelAlertMessage is the email of one request to cancel to one person, without From and To.
func CancelAlertMessage(r dbq.CancelRequestAlertsDueRow, name, base string) mail.Message {
	number := v(r.Number)
	asked := r.RequestedAt.Time.In(alertZone)
	by := asked.Add(AcceptAfter)
	title := "A shopper asked to cancel."
	if first := strings.Fields(name); len(first) > 0 {
		title = "A shopper asked to cancel, " + first[0] + "."
	}
	lines := []string{number + " was asked to be cancelled at " + asked.Format("3:04 PM") + " IST on " + asked.Format("2 Jan 2006") + "."}
	if reason := v(r.Reason); reason != "" {
		lines = append(lines, "Their reason: "+reason+".")
	}
	lines = append(lines,
		"It cannot be packed while the request is open. Call the shopper if you like, then accept it with Cancel and refund, or mark that they kept the order.",
		"If nobody acts, it is cancelled and refunded in full at "+by.Format("3:04 PM")+" IST on "+by.Format("2 Jan 2006")+".")
	if v(r.IsTest) {
		lines = append(lines, "This is a test order: no real money was taken.")
	}
	b := mail.Branded{
		Preheader: "Order " + number + ": the shopper asked to cancel.",
		Title:     title,
		Lines:     lines,
		Button:    "Open the order",
		URL:       strings.TrimRight(base, "/") + "/orders?open=" + r.OrderID,
		Footer:    "You get these emails because order alerts are on in Your account in Mission Control. Switch them off there at any time.",
	}
	html, err := b.HTML()
	if err != nil {
		html = ""
	}
	return mail.Message{Subject: "Asked to cancel: " + number, Text: b.Text(), HTML: html}
}

// AfterADay is who accepts a request nobody settled: the audit and the store's timeline name it.
var AfterADay = Actor{ID: "00000000-0000-4000-8000-000000000c42", Name: "Accepted after 24 hours"}

// AcceptDuePacked accepts the requests to cancel a packed order that nobody settled within AcceptAfter: the order and
// its invoice are cancelled, its pieces go back, and the store refunds it in full, as Cancel does. Paid orders are the
// store's own sweep. Answers how many it accepted; one that fails is tried again on the next run.
func (s *Service) AcceptDuePacked(ctx context.Context, now time.Time) (int, error) {
	due, err := s.q.DuePackedCancelRequests(ctx, now.Add(-AcceptAfter))
	if err != nil || len(due) == 0 {
		return 0, err
	}
	n := 0
	var errs []error
	for _, d := range due {
		if ctx.Err() != nil {
			break
		}
		reason := "Cancelled at the shopper's request, accepted after 24 hours"
		if r := v(d.Reason); r != "" {
			reason += ": " + r
		}
		if utf8.RuneCountInString(reason) > 300 {
			reason = string([]rune(reason)[:300])
		}
		if _, err := s.Cancel(ctx, AfterADay, d.ID, reason); err != nil {
			errs = append(errs, fmt.Errorf("accept the request on %s: %w", v(d.Number), err))
			continue
		}
		n++
	}
	return n, errors.Join(errs...)
}
