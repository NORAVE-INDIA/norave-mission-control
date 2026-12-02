package analytics

import (
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

func TestMomentText(t *testing.T) {
	courier := "mc:" + orders.CourierActor.ID
	for _, tt := range []struct {
		name  string
		m     Moment
		money bool
		want  string
	}{
		{"paid with money", Moment{Number: "NRV-1093", To: "paid", Method: "upi", TotalPaise: 249900}, true, "NRV-1093 paid, ₹2,499 by UPI"},
		{"paid without money", Moment{Number: "NRV-1093", To: "paid", Method: "upi", TotalPaise: 249900}, false, "NRV-1093 paid by UPI"},
		{"paid, method unknown", Moment{Number: "NRV-1093", To: "paid", TotalPaise: 249900}, true, "NRV-1093 paid, ₹2,499"},
		{"test order", Moment{Number: "NRV-1094", Test: true, To: "paid", Method: "test", TotalPaise: 149900}, false, "Test order NRV-1094 paid by the simulator"},
		{"packed by a person", Moment{Number: "NRV-1093", To: "packed", Actor: "mc:0193", ActorName: "Harman"}, false, "NRV-1093 packed by Harman"},
		{"dispatched with a courier", Moment{Number: "NRV-1093", To: "shipped", Courier: "DTDC", Actor: "mc:0193", ActorName: "Harman"}, false, "NRV-1093 dispatched with DTDC by Harman"},
		{"delivered by the courier's update", Moment{Number: "NRV-1093", To: "delivered", Actor: courier}, false, "NRV-1093 delivered, as the courier reported"},
		{"cancelled by the shopper", Moment{Number: "NRV-1093", To: "cancelled", Actor: "shopper"}, false, "NRV-1093 cancelled by the shopper"},
		{"a former team member", Moment{Number: "NRV-1093", To: "returned", Actor: "mc:01936e2a-0000-7000-8000-000000000001"}, false, "NRV-1093 marked as returned by a former team member"},
		{"the store's own step", Moment{Number: "NRV-1093", To: "cancelled", Actor: "store"}, false, "NRV-1093 cancelled"},
	} {
		got, ok := tt.m.Text(tt.money)
		if !ok || got != tt.want {
			t.Errorf("%s: %q, %v; want %q", tt.name, got, ok, tt.want)
		}
	}
	for _, to := range []string{"pending_payment", "refunded", ""} {
		if got, ok := (Moment{Number: "NRV-1", To: to}).Text(true); ok {
			t.Errorf("%q told as %q", to, got)
		}
	}
}

func TestFailedText(t *testing.T) {
	if got := failedText("NRV-1093", false, "Payment was cancelled by the customer. "); got != "Payment for NRV-1093 failed: Payment was cancelled by the customer" {
		t.Errorf("%q", got)
	}
	if got := failedText("NRV-1094", true, ""); got != "Payment for test order NRV-1094 failed" {
		t.Errorf("%q", got)
	}
}

func TestNewestFirst(t *testing.T) {
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	in := []line{{At: at, Text: "a"}, {At: at.Add(2 * time.Minute), Text: "order"}, {At: at.Add(time.Minute), Text: "b"}}
	got := newestFirst(in, 2)
	if len(got) != 2 || got[0].Text != "order" || got[1].Text != "b" {
		t.Errorf("%v", got)
	}
}
