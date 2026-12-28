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

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// Complaints, Help with this order (S10a1-3, ACCOUNT-FEATURES-PLAN item 4). Shoppers open tickets on the store; the
// team reads them here and replies, writes notes and closes them through the store's signed internal calls, so the
// store sends every email. The E-Commerce Rules give a month to settle a complaint: the clock turns amber at three
// weeks and red at four, counted in IST calendar days. Who may: support.view reads, support.reply acts.

// TopicQuestion is a question asked from the store's contact page (G4): a ticket with no order, answered by email only.
const TopicQuestion = "question"

// TicketTopics are what the shopper said happened, in words.
var TicketTopics = map[string]string{
	"not_arrived": "Not arrived", "damaged": "Damaged or wrong piece", "size": "Size exchange",
	"cancel_change": "Cancel or change", "other": "Something else", TopicQuestion: "A question",
}

// TicketRow is one ticket in the Complaints list.
type TicketRow struct {
	ID       string     `json:"id"`
	Number   string     `json:"number"`
	Topic    string     `json:"topic"`
	State    string     `json:"state"`
	OpenedAt time.Time  `json:"opened_at"`
	ClosedAt *time.Time `json:"closed_at"`
	// OrderID and OrderNumber are "" for a question, which has no order.
	OrderID     string `json:"order_id"`
	OrderNumber string `json:"order_number"`
	Shopper     string `json:"shopper"`
	IsTest      bool   `json:"is_test"`
	// Waiting says the shopper wrote last, so the team owes an answer.
	Waiting bool `json:"waiting"`
	// Days is how many IST calendar days it has been open (to closing, once closed); Clock is green, amber or red.
	Days  int    `json:"days"`
	Clock string `json:"clock"`
}

// TicketPage is one page of the Complaints list.
type TicketPage struct {
	Items []TicketRow `json:"items"`
	Total int64       `json:"total"`
	Page  int         `json:"page"`
	Size  int         `json:"size"`
}

// TicketCounts are the Complaints tabs and the dashboard tile.
type TicketCounts struct {
	Open   int32 `json:"open"`
	Amber  int32 `json:"amber"`
	Red    int32 `json:"red"`
	Closed int32 `json:"closed"`
}

// TicketMessage is one message of a ticket, the team's notes included.
type TicketMessage struct {
	Author string    `json:"author"` // shopper, team or note
	Body   string    `json:"body"`
	At     time.Time `json:"at"`
	By     string    `json:"by"`
}

// TicketDetail is one ticket with its conversation.
type TicketDetail struct {
	TicketRow
	Outcome  string          `json:"outcome"`
	Email    string          `json:"email"`
	DueBy    time.Time       `json:"due_by"`
	Messages []TicketMessage `json:"messages"`
}

// OrderTicket is one ticket on an order's sheet.
type OrderTicket struct {
	ID       string    `json:"id"`
	Number   string    `json:"number"`
	Topic    string    `json:"topic"`
	State    string    `json:"state"`
	OpenedAt time.Time `json:"opened_at"`
}

// istDay is the calendar day of a moment in IST, as a count of days, so two days compare by subtraction.
func istDay(t time.Time) int {
	y, m, d := t.In(alertZone).Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// ticketClock is how many IST calendar days a ticket has been open (to its close once closed) and its colour: amber
// from three weeks, red from four.
func ticketClock(opened time.Time, closed *time.Time, now time.Time) (int, string) {
	end := now
	if closed != nil {
		end = *closed
	}
	days := istDay(end) - istDay(opened)
	switch {
	case closed != nil:
		return days, "closed"
	case days >= 28:
		return days, "red"
	case days >= 21:
		return days, "amber"
	}
	return days, "green"
}

// Tickets is one page of the Complaints list. state is "open", "closed" or "" for all; contact adds the shopper's name.
func (s *Service) Tickets(ctx context.Context, state string, page, size int, contact bool) (TicketPage, error) {
	if state != "" && state != "open" && state != "closed" {
		return TicketPage{}, invalid("state", "Choose open or closed.")
	}
	rows, err := s.q.TicketsList(ctx, dbq.TicketsListParams{State: orNil(state), PageSize: int32(size), PageOffset: int32((page - 1) * size)}) //nolint:gosec // checked by the handler
	if err != nil {
		return TicketPage{}, fmt.Errorf("list tickets: %w", err)
	}
	now := time.Now()
	out := TicketPage{Items: make([]TicketRow, 0, len(rows)), Page: page, Size: size}
	for _, r := range rows {
		out.Total = r.TotalRows
		row := TicketRow{ID: r.ID, Number: v(r.Number), Topic: v(r.Topic), State: v(r.State), OpenedAt: at(r.OpenedAt), ClosedAt: atOrNil(r.ClosedAt),
			OrderID: r.OrderID, OrderNumber: r.OrderNumber, Shopper: hide(r.ShipName, contact), IsTest: r.IsTest,
			Waiting: v(r.State) != "closed" && r.LastAuthor == "shopper"}
		row.Days, row.Clock = ticketClock(row.OpenedAt, row.ClosedAt, now)
		out.Items = append(out.Items, row)
	}
	return out, nil
}

// TicketTotals is the Complaints tabs and the dashboard tile.
func (s *Service) TicketTotals(ctx context.Context) (TicketCounts, error) {
	c, err := s.q.TicketCounts(ctx)
	if err != nil {
		return TicketCounts{}, fmt.Errorf("count tickets: %w", err)
	}
	return TicketCounts{Open: c.Open, Amber: c.Amber, Red: c.Red, Closed: c.Closed}, nil
}

// Ticket is one ticket with its whole conversation. contact adds the shopper's name and email.
func (s *Service) Ticket(ctx context.Context, id string, contact bool) (TicketDetail, error) {
	if !uuidRe.MatchString(id) {
		return TicketDetail{}, ticketNotFound()
	}
	r, err := s.q.TicketGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return TicketDetail{}, ticketNotFound()
	}
	if err != nil {
		return TicketDetail{}, fmt.Errorf("get ticket: %w", err)
	}
	msgs, err := s.q.TicketMessages(ctx, id)
	if err != nil {
		return TicketDetail{}, fmt.Errorf("ticket messages: %w", err)
	}
	d := TicketDetail{
		TicketRow: TicketRow{ID: r.ID, Number: v(r.Number), Topic: v(r.Topic), State: v(r.State), OpenedAt: at(r.OpenedAt), ClosedAt: atOrNil(r.ClosedAt),
			OrderID: r.OrderID, OrderNumber: r.OrderNumber, Shopper: hide(r.ShipName, contact), IsTest: r.IsTest},
		Outcome: v(r.Outcome), Email: hide(r.Email, contact), DueBy: at(r.OpenedAt).AddDate(0, 1, 0), Messages: make([]TicketMessage, 0, len(msgs)),
	}
	for _, m := range msgs {
		d.Messages = append(d.Messages, TicketMessage{Author: v(m.Author), Body: v(m.Body), At: at(m.CreatedAt), By: m.ByName})
	}
	for i := len(d.Messages) - 1; i >= 0; i-- {
		if d.Messages[i].Author != "note" {
			d.Waiting = d.State != "closed" && d.Messages[i].Author == "shopper"
			break
		}
	}
	d.Days, d.Clock = ticketClock(d.OpenedAt, d.ClosedAt, time.Now())
	return d, nil
}

// AskAgain is how a shopper with a closed ticket reaches us again.
func AskAgain(topic string) string {
	if topic == TopicQuestion {
		return "They can ask again from the contact page."
	}
	return "The shopper can open a new one from their order."
}

// ticketAbout names a ticket with its order, when it has one.
func ticketAbout(number, order string) string {
	if order == "" {
		return number
	}
	return number + " on " + order
}

func ticketNotFound() error {
	return problem(http.StatusNotFound, "TICKET_NOT_FOUND", "That ticket is not here.")
}

// ticketActions are what the team can do on a ticket, with the longest text each takes.
var ticketActions = map[string]int{"reply": 2000, "note": 2000, "close": 500}

// CheckTicketText refuses a reply, note or close the store would not take: an unknown step, no words, or more than
// the step takes.
func CheckTicketText(action, text string) error {
	limit, known := ticketActions[action]
	if !known {
		return ticketNotFound()
	}
	if text = strings.TrimSpace(text); text == "" || utf8.RuneCountInString(text) > limit {
		field := map[string]string{"reply": "body", "note": "body", "close": "outcome"}[action]
		return invalid(field, fmt.Sprintf("Write up to %d letters.", limit))
	}
	return nil
}

// TicketAct is the team's reply, note or close on a ticket, through the store, which writes it down and emails the
// shopper (never for a note). text is the reply, the note or the outcome. Who may: support.reply.
func (s *Service) TicketAct(ctx context.Context, a Actor, role, id, action, text string) error {
	if !auth.Can(role, auth.PermSupportReply) {
		return problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and operations answer complaints.")
	}
	if !uuidRe.MatchString(id) {
		return ticketNotFound()
	}
	if err := CheckTicketText(action, text); err != nil {
		return err
	}
	text = strings.TrimSpace(text)
	if s.post == nil {
		return problem(http.StatusServiceUnavailable, "STORE_NOT_SET_UP", "Mission Control cannot reach the store yet, so complaints cannot be answered here.")
	}
	t, err := s.q.TicketGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ticketNotFound()
	}
	if err != nil {
		return fmt.Errorf("get ticket: %w", err)
	}
	body, err := json.Marshal(map[string]string{"actor": "mc:" + strings.ToLower(a.ID), "text": text})
	if err != nil {
		return err
	}
	code, _, err := s.post(ctx, "/internal/v1/tickets/"+id+"/"+action, body)
	switch {
	case err != nil && code == 0:
		slog.WarnContext(ctx, "The store did not answer a ticket step", "ticket", v(t.Number), "error", err)
		return problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store did not answer. Try again.")
	case code == http.StatusConflict:
		return problem(http.StatusConflict, "TICKET_CLOSED", "This ticket is closed. "+AskAgain(v(t.Topic)))
	case code == http.StatusUnauthorized || code == http.StatusBadRequest:
		slog.ErrorContext(ctx, "The store refused a ticket step", "ticket", v(t.Number), "status", code)
		return problem(http.StatusBadGateway, "STORE_REFUSED", "The store refused this. Check the store connection in Integrations, then try again.")
	case code != http.StatusOK:
		slog.WarnContext(ctx, "The store could not take a ticket step", "ticket", v(t.Number), "status", code)
		return problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store could not save this just now. Try again.")
	}
	entry := audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: "ticket." + action, Entity: "ticket", EntityID: id,
		Before: map[string]any{"number": v(t.Number), "state": v(t.State)}, After: map[string]any{"number": v(t.Number), action: text}}
	if err := audit.Record(ctx, s.q, entry); err != nil {
		slog.ErrorContext(ctx, "Ticket step saved but its audit row was not written", "ticket", v(t.Number), "error", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Ticket %s: %s by %s", ticketAbout(v(t.Number), t.OrderNumber), action, a.Name))
	return nil
}

// orderTickets adds the order's tickets to its sheet.
func (s *Service) orderTickets(ctx context.Context, d *Detail) error {
	rows, err := s.q.OrderTicketsBrief(ctx, d.ID)
	if err != nil {
		return fmt.Errorf("order tickets: %w", err)
	}
	d.Tickets = make([]OrderTicket, 0, len(rows))
	for _, r := range rows {
		d.Tickets = append(d.Tickets, OrderTicket{ID: r.ID, Number: v(r.Number), Topic: v(r.Topic), State: v(r.State), OpenedAt: at(r.OpenedAt)})
	}
	return nil
}

// SendTicketAlerts emails the people who get order alerts about each new ticket and each time the shopper writes
// again on an open one, once each, as SendAlerts does.
func (s *Service) SendTicketAlerts(ctx context.Context, sender mail.Sender, from, base string) (int, error) {
	if sender == nil {
		return 0, errors.New("email is not set up: add Gmail or Resend in Integrations")
	}
	due, err := s.q.TicketAlertsDue(ctx)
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
		if n, err := s.q.ClaimTicketAlert(ctx, dbq.ClaimTicketAlertParams{TicketID: r.ID, LastAt: r.LastAt.Time}); err != nil || n == 0 {
			if err != nil {
				errs = append(errs, fmt.Errorf("claim the alert of %s: %w", v(r.Number), err))
			}
			continue
		}
		if mail.NoMailbox(r.ShopperEmail) && !s.alertTests {
			// A test's order (its shopper's address can never get email): claimed and told to no one.
			if err := s.q.SetTicketAlertSent(ctx, dbq.SetTicketAlertSentParams{TicketID: r.ID, SentTo: 0}); err != nil {
				slog.WarnContext(ctx, "Ticket alert of a test order not set aside", "ticket", v(r.Number), "error", err)
			}
			continue
		}
		ok := 0
		for _, p := range people {
			msg := TicketAlertMessage(r, p.FullName, base)
			msg.From, msg.To = from, p.Email
			if _, err := sender.Send(ctx, msg); err != nil {
				if errors.Is(err, mail.ErrNoMailbox) {
					continue // a test account (qa.invalid): nothing to tell, nothing to warn about
				}
				slog.WarnContext(ctx, "Ticket alert not sent", "ticket", v(r.Number), "to", p.FullName, "error", err)
				continue
			}
			ok++
		}
		if ok == 0 && len(people) > 0 {
			release := func() error { return s.q.ForgetTicketAlert(ctx, r.ID) }
			if r.AlertedAt != nil {
				release = func() error {
					return s.q.ReleaseTicketAlert(ctx, dbq.ReleaseTicketAlertParams{TicketID: r.ID, AlertedAt: *r.AlertedAt})
				}
			}
			if err := release(); err != nil {
				slog.WarnContext(ctx, "Ticket alert could not be let go for a retry", "ticket", v(r.Number), "error", err)
			}
			continue
		}
		if err := s.q.SetTicketAlertSent(ctx, dbq.SetTicketAlertSentParams{TicketID: r.ID, SentTo: int32(ok)}); err != nil { //nolint:gosec // a team of a few people
			slog.WarnContext(ctx, "Ticket alert sent but not counted", "ticket", v(r.Number), "error", err)
		}
		slog.InfoContext(ctx, fmt.Sprintf("Ticket alert for %s emailed to %d people", v(r.Number), ok))
		sent++
	}
	return sent, errors.Join(errs...)
}

// TicketAlertMessage is the email of one new ticket, or of the shopper writing again, to one person, without From and To.
func TicketAlertMessage(r dbq.TicketAlertsDueRow, name, base string) mail.Message {
	opened := r.OpenedAt.Time.In(alertZone)
	wrote := r.LastAt.Time.In(alertZone)
	again := r.AlertedAt != nil
	title, kind := "A shopper asked for help", "Help asked"
	about := fmt.Sprintf("Ticket %s on order %s", v(r.Number), r.OrderNumber)
	if v(r.Topic) == TopicQuestion {
		title, kind = "A visitor asked a question", "Question asked"
		about = fmt.Sprintf("Ticket %s from the contact page", v(r.Number))
	}
	if again {
		title, kind = "A shopper wrote again", "Shopper wrote again"
	}
	if first := strings.Fields(name); len(first) > 0 {
		title += ", " + first[0]
	}
	words := strings.TrimSpace(v(r.LastMessage))
	if utf8.RuneCountInString(words) > 300 {
		words = string([]rune(words)[:300]) + "…"
	}
	lines := []string{
		fmt.Sprintf("%s, at %s IST on %s: %s.", about, wrote.Format("3:04 PM"), wrote.Format("2 Jan 2006"), TicketTopics[v(r.Topic)]),
		"They wrote: " + words,
		"The law gives a month from the first message to settle it, to " + opened.AddDate(0, 1, 0).Format("2 Jan 2006") + ".",
	}
	if v(r.Topic) == TopicQuestion {
		lines[2] = "Your reply in Mission Control goes to them by email."
	}
	if !again {
		lines[2] = "They were told we reply within 48 hours. " + lines[2]
	}
	if r.IsTest {
		lines = append(lines, "This is on a test order.")
	}
	b := mail.Branded{
		Preheader: "Ticket " + v(r.Number) + ": " + strings.ToLower(title[:1]) + title[1:] + ".",
		Title:     title + ".",
		Lines:     lines,
		Button:    "Open the ticket",
		URL:       strings.TrimRight(base, "/") + "/complaints?open=" + r.ID,
		Footer:    "You get these emails because order alerts are on in Your account in Mission Control. Switch them off there at any time.",
	}
	html, err := b.HTML()
	if err != nil {
		html = ""
	}
	return mail.Message{Subject: kind + ": " + ticketAbout(v(r.Number), r.OrderNumber), Text: b.Text(), HTML: html}
}
