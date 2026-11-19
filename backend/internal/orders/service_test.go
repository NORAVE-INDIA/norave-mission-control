package orders

import (
	"context"
	"strings"
	"testing"
)

func TestByName(t *testing.T) {
	tests := []struct{ actor, name, want string }{
		{"mc:0190a000-0000-7000-8000-000000000001", "Harman", "Harman"},
		{"mc:0190a000-0000-7000-8000-000000000001", "", "A former team member"},
		{"store", "", "Store"},
		{"shopper", "", "Shopper"},
	}
	for _, tt := range tests {
		if got := byName(tt.actor, tt.name); got != tt.want {
			t.Errorf("byName(%q, %q) = %q, want %q", tt.actor, tt.name, got, tt.want)
		}
	}
}

// Bad filters are refused before any query, so a nil database is never reached.
func TestListRefusesBadFilters(t *testing.T) {
	s := &Service{}
	if _, err := s.List(context.Background(), Filter{Status: "lost", Page: 1, Size: 20}); err == nil {
		t.Error("an unknown status was accepted")
	}
	long := make([]byte, 101)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := s.List(context.Background(), Filter{Q: string(long), Page: 1, Size: 20}); err == nil {
		t.Error("a 101 letter search was accepted")
	}
	if _, err := s.Get(context.Background(), "not-an-id", true); err == nil {
		t.Error("a bad order id was accepted")
	}
}

func TestHideLeavesOutShopperDetails(t *testing.T) {
	if hide("asha@example.invalid", false) != "" || hide("Asha", true) != "Asha" {
		t.Error("hide must blank a detail without orders.view_contact and keep it with it")
	}
}

func TestCanCancel(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		refunds []Refund
		ok      bool
	}{
		{"paid", "paid", nil, true},
		{"cancelled with a refund still waiting is a retry", "cancelled", []Refund{{Status: "pending"}}, true},
		{"cancelled with a failed refund is a retry", "cancelled", []Refund{{Status: "failed"}}, true},
		{"cancelled and refunded", "cancelled", []Refund{{Status: "processed"}}, false},
		{"refunded", "refunded", nil, false},
		{"packed has not left us, so it can be cancelled (S10a1-1)", "packed", nil, true},
		{"shipped", "shipped", nil, false},
		{"waiting for payment", "pending_payment", nil, false},
	}
	for _, tt := range tests {
		if err := canCancel(tt.status, true, tt.refunds); (err == nil) != tt.ok {
			t.Errorf("%s: canCancel = %v, want ok %v", tt.name, err, tt.ok)
		}
	}
}

func TestCanCancelNeedsMoneyReceived(t *testing.T) {
	if canCancel("paid", false, nil) == nil || canCancel("cancelled", false, nil) == nil {
		t.Error("an order with no money received has nothing to refund")
	}
}

// A missing or long reason, a bad id and a store that is not set up are refused before anything is read or sent.
func TestCancelRefusesEarly(t *testing.T) {
	s := &Service{}
	ctx := context.Background()
	id := "0190a000-0000-7000-8000-000000000001"
	long := strings.Repeat("a", 301)
	for _, tc := range []struct{ id, reason string }{{id, "  "}, {id, long}, {"nope", "asked"}, {id, "asked"}} {
		if _, err := s.Cancel(ctx, Actor{ID: id, Name: "Harman"}, tc.id, tc.reason); err == nil {
			t.Errorf("Cancel(%q, %d letters) was accepted", tc.id, len(tc.reason))
		}
	}
}
