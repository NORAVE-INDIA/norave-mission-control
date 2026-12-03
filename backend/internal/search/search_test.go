package search

import (
	"context"
	"errors"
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
	got := s.Find(context.Background(), "viewer", "ranch")
	if ranLocked.Load() {
		t.Fatal("a viewer's search ran a kind only owners may open")
	}
	if len(got) != 1 || got[0].Kind != "open" {
		t.Fatalf("viewer got %+v, want only the open kind", got)
	}
	if got := s.Find(context.Background(), "owner", "r"); len(got) != 0 {
		t.Errorf("one letter searched anyway: %+v", got)
	}
}
