package catalog

import (
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestProductCategoriesSaysWhatWaitsForPublish(t *testing.T) {
	rows := []dbq.ProductCategoriesRow{
		{ID: "1", Name: "Belts", Status: "active", LiveIn: true, ShownIn: true},    // on the store, nothing waits
		{ID: "2", Name: "Hats", Status: "active", LiveIn: false, ShownIn: true},    // added, waits for Hats to publish
		{ID: "3", Name: "Wallets", Status: "active", LiveIn: true, ShownIn: false}, // taken out, still on the store
		{ID: "4", Name: "Boots", Status: "draft", LiveIn: true, ShownIn: true},     // a draft category is not on the store
		{ID: "5", Name: "Old", Status: "archived", LiveIn: true, ShownIn: true},    // archived: nothing can change
		{ID: "6", Name: "Gifts", Status: "active", LiveIn: false, ShownIn: false},  // not in it
	}
	want := []struct {
		in, onStore, waiting bool
	}{
		{true, true, false},
		{true, false, true},
		{false, true, true},
		{true, false, true},
		{true, false, false},
		{false, false, false},
	}
	got := productCategories(rows)
	if len(got) != len(want) {
		t.Fatalf("got %d categories, want %d", len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.In != w.in || g.OnStore != w.onStore || g.Waiting != w.waiting {
			t.Errorf("%s: in %v on store %v waiting %v, want %v %v %v", g.Name, g.In, g.OnStore, g.Waiting, w.in, w.onStore, w.waiting)
		}
	}
}
