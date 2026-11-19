package orders

import (
	"context"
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
