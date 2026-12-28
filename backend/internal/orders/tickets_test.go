package orders

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestTicketClock(t *testing.T) {
	// Opened at 11:30 PM IST on 1 Dec: the IST calendar day counts, not 24 hour blocks.
	opened := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	day := func(n int) time.Time { return opened.Add(time.Duration(n)*24*time.Hour + time.Hour) } // 12:30 AM IST, n+1 days on
	for _, c := range []struct {
		now   time.Time
		days  int
		clock string
	}{
		{opened.Add(time.Hour), 1, "green"}, // past midnight IST: the next calendar day
		{day(20), 21, "amber"},
		{day(19), 20, "green"},
		{day(27), 28, "red"},
	} {
		if d, cl := ticketClock(opened, nil, c.now); d != c.days || cl != c.clock {
			t.Errorf("at %v: %d %s, want %d %s", c.now, d, cl, c.days, c.clock)
		}
	}
	closed := opened.Add(5 * 24 * time.Hour)
	if d, cl := ticketClock(opened, &closed, opened.Add(60*24*time.Hour)); d != 5 || cl != "closed" {
		t.Errorf("a closed ticket stops its clock: %d %s", d, cl)
	}
}

func TestTicketAlertMessage(t *testing.T) {
	p := func(s string) *string { return &s }
	r := dbq.TicketAlertsDueRow{ID: "t-1", Number: p("T-1001"), Topic: p("damaged"), OrderNumber: "NRV-1101", IsTest: true,
		OpenedAt: pgtype.Timestamptz{Time: time.Date(2026, 12, 2, 9, 40, 0, 0, time.UTC), Valid: true}, LastMessage: p("The belt came scratched."),
		LastAt: pgtype.Timestamptz{Time: time.Date(2026, 12, 2, 9, 40, 0, 0, time.UTC), Valid: true}}
	m := TicketAlertMessage(r, "Akash Sharma", "https://mc.example/")
	for _, want := range []string{"A shopper asked for help, Akash.", "Ticket T-1001 on order NRV-1101, at 3:10 PM IST on 2 Dec 2026: Damaged or wrong piece.",
		"They wrote: The belt came scratched.", "to 2 Jan 2027.", "test order", "https://mc.example/complaints?open=t-1"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text has no %q:\n%s", want, m.Text)
		}
	}
	if m.Subject != "Help asked: T-1001 on NRV-1101" {
		t.Errorf("subject %q", m.Subject)
	}
	// The shopper writes again a day later: the team is told so, without the 48 hour promise said again.
	before := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	r.AlertedAt, r.LastAt, r.LastMessage = &before, pgtype.Timestamptz{Time: time.Date(2026, 12, 3, 5, 0, 0, 0, time.UTC), Valid: true}, p("Still not here.")
	m = TicketAlertMessage(r, "Akash Sharma", "https://mc.example/")
	if m.Subject != "Shopper wrote again: T-1001 on NRV-1101" || !strings.Contains(m.Text, "A shopper wrote again, Akash.") ||
		!strings.Contains(m.Text, "at 10:30 AM IST on 3 Dec 2026") || strings.Contains(m.Text, "48 hours") {
		t.Errorf("wrote again: %q\n%s", m.Subject, m.Text)
	}
	// A question from the contact page has no order, and the law's month is for complaints.
	r.AlertedAt, r.Topic, r.OrderNumber, r.IsTest, r.LastMessage = nil, p(TopicQuestion), "", false, p("Do you ship on Sundays?")
	m = TicketAlertMessage(r, "Akash Sharma", "https://mc.example/")
	if m.Subject != "Question asked: T-1001" || !strings.Contains(m.Text, "A visitor asked a question, Akash.") ||
		!strings.Contains(m.Text, "Ticket T-1001 from the contact page") || strings.Contains(m.Text, "The law") || strings.Contains(m.Text, "on order") {
		t.Errorf("question: %q\n%s", m.Subject, m.Text)
	}
}

func TestTicketActOnlyForSupportReply(t *testing.T) {
	s := &Service{}
	for _, role := range []string{"editor", "viewer", "finance"} {
		err := s.TicketAct(context.Background(), Actor{ID: "x", Name: "X"}, role, "01a23541-c3e2-76cc-be80-c45ccb9c7494", "reply", "Hello")
		var p *httpapi.Problem
		if !errors.As(err, &p) || p.Status != http.StatusForbidden || !strings.Contains(p.Message, "Only owners, admins and operations") {
			t.Errorf("%s should be refused with the reason: %v", role, err)
		}
	}
}

// The store checks what can have happened (checkout.ticketTopics); Mission Control shows the same in words.
func TestTicketTopicsMatchTheStore(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "norave-store", "backend", "internal", "checkout", "tickets.go"))
	if err != nil {
		t.Skip("the store repo is not beside this one")
	}
	for key, words := range TicketTopics {
		if key == TopicQuestion { // asked on the contact page, not one of the choices on an order
			continue
		}
		if !strings.Contains(string(raw), `"`+key+`":`) || !strings.Contains(string(raw), `"`+words+`"`) {
			t.Errorf("the store has no topic %q (%s)", key, words)
		}
	}
}
