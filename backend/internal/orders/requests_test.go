package orders

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestCancelAlertMessage(t *testing.T) {
	p := func(s string) *string { return &s }
	yes := true
	asked := time.Date(2026, 12, 2, 9, 40, 0, 0, time.UTC) // 3:10 PM IST
	r := dbq.CancelRequestAlertsDueRow{ID: "r-1", OrderID: "o-1", Number: p("NRV-1101"), IsTest: &yes, Reason: p("Ordered the wrong size"),
		RequestedAt: pgtype.Timestamptz{Time: asked, Valid: true}}

	m := CancelAlertMessage(r, "Harman Singh", "https://mc.example/")
	for _, want := range []string{"A shopper asked to cancel, Harman.", "NRV-1101 was asked to be cancelled at 3:10 PM IST on 2 Dec 2026.",
		"Their reason: Ordered the wrong size.", "It cannot be packed while the request is open.",
		"cancelled and refunded in full at 3:10 PM IST on 3 Dec 2026.", "This is a test order", "https://mc.example/orders?open=o-1"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text has no %q:\n%s", want, m.Text)
		}
	}
	if m.Subject != "Asked to cancel: NRV-1101" || m.HTML == "" {
		t.Errorf("subject %q, html %d bytes", m.Subject, len(m.HTML))
	}
	if strings.Contains(m.Text, "—") || strings.Contains(m.Text, "--") {
		t.Errorf("no dashes in the words: %s", m.Text)
	}
	r.Reason, r.IsTest = p(""), nil
	if m := CancelAlertMessage(r, "", ""); strings.Contains(m.Text, "Their reason") || strings.Contains(m.Text, "test order") {
		t.Errorf("no reason and a real order say neither: %s", m.Text)
	}
}

func TestDeciderName(t *testing.T) {
	for _, c := range []struct{ actor, name, want string }{
		{"mc:0000", "Simran Dhindsa", "Simran Dhindsa"},
		{"shopper", "", "The shopper"},
		{"store", "", "The store, after a day"},
		{"mc:0000", "", "A former team member"},
		{"", "", ""},
	} {
		if got := deciderName(c.actor, c.name); got != c.want {
			t.Errorf("deciderName(%q, %q) = %q, want %q", c.actor, c.name, got, c.want)
		}
	}
}

// The store accepts a request by itself after its checkout.AcceptAfter; Mission Control tells the team and the
// shopper's page that same moment. The two must stay equal, or someone is promised a refund time that is wrong.
func TestAcceptAfterMatchesTheStore(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "norave-store", "backend", "internal", "checkout", "cancel.go"))
	if err != nil {
		t.Skip("the store repo is not beside this one")
	}
	if want := "const AcceptAfter = 24 * time.Hour"; !strings.Contains(string(raw), want) || AcceptAfter != 24*time.Hour {
		t.Errorf("the store's AcceptAfter and Mission Control's (%v) must match; the store should say %q", AcceptAfter, want)
	}
}
