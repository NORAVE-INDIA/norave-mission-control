package orders

import (
	"os"
	"strings"
	"testing"
	"time"
)

// The new order alert (S9a-4d, redesigned 9 Dec 2026): the steps as on the store's order page, each piece with its
// photo, size and quantity, the sums and the facts; amounts only with money, "Test order" in a test's subject.
func TestAlertMessage(t *testing.T) {
	paid := time.Date(2026, 12, 2, 5, 32, 0, 0, time.UTC) // 11:02 AM IST
	o := AlertOrder{ID: "o-1", Number: "NRV-1101", TotalPaise: 249900, PaidAt: paid, LeaveBy: "2026-12-05",
		SubtotalPaise: 269900, DiscountPaise: 20000, Code: "WELCOME", PayMethod: "upi", Shopper: "Ravi", City: "Jaipur",
		Pieces: []AlertPiece{
			{Name: "Classic Leather Belt", Size: "32", Quantity: 1, TotalPaise: 149900, Image: "https://media.example/belt-160.webp"},
			{Name: "Wallet", Colour: "Brown", Quantity: 2, TotalPaise: 120000, Batch: 3, PieceNos: []int32{4, 5}},
		}}

	m := AlertMessage(o, "Harman Singh", true, "https://mc.example/")
	for _, want := range []string{"NRV-1101 was paid at 11:02 AM IST on 2 Dec 2026, ₹2,499.", "A new order is paid, Harman.",
		"● Confirmed  2 Dec\n", "○ Packed  By 5 Dec", "○ Delivered",
		"Classic Leather Belt  ₹1,499\nSize 32 · Qty 1", "Wallet  ₹1,200\nBrown · Qty 2\nPre-order, Batch 03, pieces 04, 05",
		"Pieces: ₹2,699", "Code WELCOME: −₹200", "Delivery: Free", "Total paid: ₹2,499",
		"Order: NRV-1101", "Paid by: UPI", "Goes to: Ravi, Jaipur", "Leaves us by: 5 Dec 2026", "https://mc.example/orders?open=o-1"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text has no %q:\n%s", want, m.Text)
		}
	}
	for _, want := range []string{`src="https://media.example/belt-160.webp"`, "In this order", "On its way", "Total paid", "&#9670;"} {
		if !strings.Contains(m.HTML, want) {
			t.Errorf("html has no %q", want)
		}
	}
	if m.Subject != "New order NRV-1101" || strings.Contains(m.Text, "TEST ORDER") || strings.Contains(m.Text, "Gift") {
		t.Errorf("subject %q", m.Subject)
	}
	o.Gift = true
	if m = AlertMessage(o, "", true, "https://mc.example"); !strings.Contains(m.Text, "Gift: No prices in the box") {
		t.Errorf("a gift is not said:\n%s", m.Text)
	}
	o.Gift = false

	o.Test = true
	m = AlertMessage(o, "", false, "https://mc.example")
	if m.Subject != "Test order NRV-1101" || strings.Contains(m.Text, "₹") || strings.Contains(m.HTML, "₹") {
		t.Errorf("a test order without money: %q\n%s", m.Subject, m.Text)
	}
	for _, want := range []string{"A test order is paid.", "TEST ORDER", "no real money was taken", "Classic Leather Belt\nSize 32 · Qty 1"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("a test order without money has no %q:\n%s", want, m.Text)
		}
	}
	if strings.Contains(m.Text+m.HTML, "—") {
		t.Error("no em dashes")
	}
	if p := os.Getenv("NORAVE_EMAIL_PREVIEW"); p != "" {
		_ = os.WriteFile(p, []byte(AlertMessage(o, "Simran Dhindsa", true, "https://mc.example").HTML), 0o600)
	}
}

func TestAlertsByDefault(t *testing.T) {
	for role, want := range map[string]bool{"owner": true, "admin": true, "operations": true, "editor": false, "finance": false, "viewer": false} {
		if alertsByDefault(role) != want {
			t.Errorf("%s: want %v", role, want)
		}
	}
}
