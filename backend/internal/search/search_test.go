package search

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestCleanText(t *testing.T) {
	cases := []struct {
		in, q, pattern, digits string
		ok                     bool
	}{
		{"a", "", "", "", false},
		{"   ", "", "", "", false},
		{"  ranch   hat ", "ranch hat", "ranch hat", "", true},
		{"50%_off", "50%_off", `50\%\_off`, "", true},
		{"98765 43210", "98765 43210", "98765 43210", "9876543210", true},
		{"Hat 2", "Hat 2", "Hat 2", "", true},
	}
	for _, c := range cases {
		a, ok := clean(c.in)
		if ok != c.ok || a.Q != c.q || a.Pattern != c.pattern || a.Digits != c.digits {
			t.Errorf("clean(%q) = %+v, %v; want q %q pattern %q digits %q ok %v", c.in, a, ok, c.q, c.pattern, c.digits, c.ok)
		}
	}
	if a, _ := clean(string(make([]rune, 200))); len([]rune(a.Q)) > maxLetters {
		t.Errorf("a pasted paragraph is cut to %d letters", maxLetters)
	}
}

// Every kind has a name, a label and a permission, and no two share a kind, so the screen can show any of them.
func TestEverySourceIsComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Sources() {
		if s.Kind == "" || s.Label == "" || s.Permission == "" || s.Find == nil {
			t.Errorf("source %+v is missing a part", s.Kind)
		}
		if seen[s.Kind] {
			t.Errorf("kind %q is registered twice", s.Kind)
		}
		seen[s.Kind] = true
	}
}

// A role never runs, and never receives, a kind its permission does not open; a kind that fails is left out.
func TestFindKeepsToTheRole(t *testing.T) {
	var ranLocked atomic.Bool
	hit := []Hit{{ID: "1", Title: "Ranch Felt Cowboy Hat"}}
	s := &Service{sources: []Source{
		{Kind: "open", Label: "Open", Permission: auth.PermCatalogView, Find: func(context.Context, *dbq.Queries, Ask) ([]Hit, error) { return hit, nil }},
		{Kind: "locked", Label: "Locked", Permission: auth.PermVaultReveal, Find: func(context.Context, *dbq.Queries, Ask) ([]Hit, error) {
			ranLocked.Store(true)
			return hit, nil
		}},
		{Kind: "broken", Label: "Broken", Permission: auth.PermCatalogView, Find: func(context.Context, *dbq.Queries, Ask) ([]Hit, error) { return nil, errors.New("down") }},
	}}
	ans := s.Find(context.Background(), "viewer", "ranch")
	got := ans.Groups
	if !ans.Incomplete {
		t.Error("a list that failed was not reported, so the screen would say nothing matches")
	}
	if ranLocked.Load() {
		t.Fatal("a viewer's search ran a kind only owners may open")
	}
	if len(got) != 1 || got[0].Kind != "open" {
		t.Fatalf("viewer got %+v, want only the open kind", got)
	}
	if got := s.Find(context.Background(), "owner", "r").Groups; len(got) != 0 {
		t.Errorf("one letter searched anyway: %+v", got)
	}
}

// Two sizes of one product found only by their SKUs sit together under that product, never crash the search, and
// a few shared letters never push a product found by its name out of the list.
func TestMergeProducts(t *testing.T) {
	size := func(id, pid, sku, code string) dbq.SearchSizesRow {
		return dbq.SearchSizesRow{ID: id, ProductID: pid, ProductName: "Saddle Bag", Size: id, Sku: sku, Barcode: code}
	}
	got := mergeProducts(nil, []dbq.SearchSizesRow{size("S", "p1", "NRV-SB-S", ""), size("M", "p1", "NRV-SB-M", "")}, "NRV-SB", 5)
	if len(got) != 1 || len(got[0].Children) != 2 {
		t.Fatalf("two sizes of one product = %+v, want one product with both sizes", got)
	}
	// The screen reads children as a list on every row, so a size row never sends null.
	if b, _ := json.Marshal(got); strings.Contains(string(b), `"children":null`) {
		t.Errorf("a row sent children as null: %s", b)
	}

	named := []dbq.SearchProductsRow{{ID: "hat", Name: "Hat"}}
	var many []dbq.SearchSizesRow
	for i := range 6 {
		pid := string(rune('a' + i))
		many = append(many, size(pid+"1", pid, "CHL-HAT-"+pid, ""))
	}
	if got := mergeProducts(named, many, "ha", 5); got[0].ID != "hat" {
		t.Errorf("a product named for the search was pushed out: first is %q", got[0].ID)
	}
	if got := mergeProducts(named, []dbq.SearchSizesRow{size("M", "p9", "NRV-X-M", "2000000000015")}, "2000000000015", 5); got[0].ID != "p9" {
		t.Errorf("a scanned barcode's product is not first: %+v", got)
	}
}

func TestCodeGives(t *testing.T) {
	for _, c := range []struct {
		kind, appliesTo string
		value           int64
		want            string
	}{
		{"percent", "all", 1000, "10% off"},
		{"flat", "chosen", 20000, "₹200 off"},
		// A saving on each product keeps the first product's kind and value; the search bar never shows them as the code's.
		{"flat", "each", 30000, "Its own saving on each product"},
	} {
		if got := codeGives(c.kind, c.appliesTo, c.value); got != c.want {
			t.Errorf("codeGives(%q, %q, %d) = %q, want %q", c.kind, c.appliesTo, c.value, got, c.want)
		}
	}
}

func TestReturnState(t *testing.T) {
	for _, c := range []struct {
		state    string
		exchange bool
		want     string
	}{
		{"asked", false, "Asked to return"},
		{"asked", true, "Asked to exchange"},
		{"approved", true, "Exchange approved"},
		{"approved", false, "Return approved"},
		{"pickup_booked", false, "Pickup booked"},
		{"on_its_way", false, "On its way back"},
		{"arrived", true, "Back with us"},
		{"refused", false, "Not accepted"},
		{"called_off", false, "Called off by the shopper"},
		{"settled", true, "Settled"},
		{"refunded", false, "Settled"},
	} {
		if got := returnState(c.state, c.exchange); got != c.want {
			t.Errorf("returnState(%q, %v) = %q, want %q", c.state, c.exchange, got, c.want)
		}
	}
}

func TestReviewLine(t *testing.T) {
	for _, c := range []struct {
		name                string
		stars               int32
		state, order, first string
		wentBack            bool
		want                string
	}{
		{"waiting", 5, "waiting", "NRV-1042", "Asha", false, "5 stars · Waiting · NRV-1042 · Asha"},
		{"one star, shown", 1, "shown", "NRV-1", "Ravi", false, "1 star · Shown on the store · NRV-1 · Ravi"},
		{"hidden, no name", 3, "hidden", "NRV-2", "", false, "3 stars · Hidden · NRV-2"},
		{"approved but the piece went back", 4, "shown", "NRV-3", "Asha", true, "4 stars · Not shown, the piece went back · NRV-3 · Asha"},
		{"written without buying it", 4, "waiting", "", "Meera", false, "4 stars · Waiting · Not a buyer · Meera"},
	} {
		if got := reviewLine(c.stars, c.state, c.order, c.first, c.wentBack); got != c.want {
			t.Errorf("%s: reviewLine = %q, want %q", c.name, got, c.want)
		}
	}
}
