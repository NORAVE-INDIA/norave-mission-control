package analytics

import (
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Each filter choice reads as the store's filter says it and opens the store's list with that one choice; anything
// the store would not have sent is left out instead of shown as a strange bar.
func TestDemandFilters(t *testing.T) {
	got := demandFilters([]dbq.DemandFiltersRow{
		{Kind: "offers", Value: "yes", Visits: 9},
		{Kind: "price", Value: "1000-3000", Visits: 7},
		{Kind: "price", Value: "-2500", Visits: 6},
		{Kind: "price", Value: "0-", Visits: 6},
		{Kind: "price", Value: "-0", Visits: 6},
		{Kind: "state", Value: "preorder", Visits: 5},
		{Kind: "state", Value: "sold", Visits: 5},
		{Kind: "discount", Value: "20", Visits: 4},
		{Kind: "available", Value: "yes", Visits: 3},
		{Kind: "size", Value: "M", Visits: 2},
		{Kind: "colour", Value: "Black Croc", Visits: 1},
		{Kind: "mood", Value: "x", Visits: 1},
	})
	want := []DemandFilter{
		{Kind: "offers", Label: "Deals", Query: "offers=1", Visits: 9},
		{Kind: "price", Label: "₹1,000 to ₹3,000", Query: "max_price=3000&min_price=1000", Visits: 7},
		{Kind: "price", Label: "Up to ₹2,500", Query: "max_price=2500", Visits: 6},
		{Kind: "state", Label: "Pre-order", Query: "state=preorder", Visits: 5},
		{Kind: "discount", Label: "At least 20% off", Query: "discount=20", Visits: 4},
		{Kind: "available", Label: "In stock", Query: "available=1", Visits: 3},
		{Kind: "size", Label: "Size M", Query: "size=M", Visits: 2},
		{Kind: "colour", Label: "Colour Black Croc", Query: "colour=Black+Croc", Visits: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d filters: %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}
