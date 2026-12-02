package orders

import (
	"strings"
	"testing"
	"time"
)

// The new order alert (S9a-4d): the amount only with money, "Test order" in a test's subject, a link to the order.
func TestAlertMessage(t *testing.T) {
	paid := time.Date(2026, 12, 2, 5, 32, 0, 0, time.UTC) // 11:02 AM IST
	o := AlertOrder{ID: "o-1", Number: "NRV-1101", TotalPaise: 249900, PaidAt: paid, LeaveBy: "2026-12-05",
		Pieces: []string{"Classic Leather Belt in size 32", "2 of Wallet, Brown"}}

	m := AlertMessage(o, "Harman Singh", true, "https://mc.example/")
	for _, want := range []string{"NRV-1101 was paid at 11:02 AM IST on 2 Dec 2026, ₹2,499.", "In it: Classic Leather Belt in size 32; 2 of Wallet, Brown.",
		"It should leave us by 5 Dec 2026.", "A new order is paid, Harman.", "https://mc.example/orders?open=o-1"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text has no %q:\n%s", want, m.Text)
		}
	}
	if m.Subject != "New order NRV-1101" || m.HTML == "" {
		t.Errorf("subject %q, html %d bytes", m.Subject, len(m.HTML))
	}

	o.Test = true
	m = AlertMessage(o, "", false, "https://mc.example")
	if m.Subject != "Test order NRV-1101" || strings.Contains(m.Text, "₹") || strings.Contains(m.HTML, "₹") {
		t.Errorf("a test order without money: %q\n%s", m.Subject, m.Text)
	}
	if !strings.Contains(m.Text, "A test order is paid.") || !strings.Contains(m.Text, "no real money was taken") {
		t.Errorf("a test order says so:\n%s", m.Text)
	}
	if strings.Contains(m.Text+m.HTML, "—") {
		t.Error("no em dashes")
	}
}

func TestAlertsByDefault(t *testing.T) {
	for role, want := range map[string]bool{"owner": true, "admin": true, "operations": true, "editor": false, "finance": false, "viewer": false} {
		if alertsByDefault(role) != want {
			t.Errorf("%s: want %v", role, want)
		}
	}
}
