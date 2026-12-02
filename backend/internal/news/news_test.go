package news

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Every kind can be stored (the table's checks), names a permission the owner has, and is listed once.
func TestKindsRegistry(t *testing.T) {
	nameRe, tabRe := regexp.MustCompile(`^[a-z_]{1,40}$`), regexp.MustCompile(`^/[a-z/-]{1,60}$`)
	seen := map[string]bool{}
	for _, k := range kinds {
		if !nameRe.MatchString(k.name) || !tabRe.MatchString(k.tab) {
			t.Errorf("%q on %q does not fit the news tables", k.name, k.tab)
		}
		if seen[k.name] {
			t.Errorf("%s is listed twice", k.name)
		}
		seen[k.name] = true
		if !auth.Can(auth.RoleOwner, k.perm) {
			t.Errorf("%s needs %q, which the owner does not have", k.name, k.perm)
		}
		if k.read == nil {
			t.Errorf("%s cannot be read", k.name)
		}
	}
}

// A role only reaches the news its screens show: complaints are for owners, admins, operations and finance.
func TestNewsFollowsTheRole(t *testing.T) {
	for _, c := range []struct {
		role            string
		orders, tickets bool
	}{
		{auth.RoleOwner, true, true}, {auth.RoleAdmin, true, true}, {auth.RoleOperations, true, true},
		{auth.RoleFinance, true, true}, {auth.RoleEditor, true, false}, {auth.RoleViewer, true, false},
	} {
		if got := tabFor("/orders", c.role); got != c.orders {
			t.Errorf("%s orders tab = %v, want %v", c.role, got, c.orders)
		}
		if got := tabFor("/complaints", c.role); got != c.tickets {
			t.Errorf("%s complaints tab = %v, want %v", c.role, got, c.tickets)
		}
		_, err := kindFor("ticket_opened", c.role)
		if forbidden := status(err) == http.StatusForbidden; forbidden == c.tickets {
			t.Errorf("%s ticket_opened: %v", c.role, err)
		}
	}
	if tabFor("/vault", auth.RoleOwner) {
		t.Error("a tab without news is accepted")
	}
}

// Marking seen refuses a kind nobody knows, no items, too many and items that are not ids, before touching the
// database (the service has none here).
func TestSeenChecksItsInput(t *testing.T) {
	s := &Service{}
	owner := Person{StaffID: "x", Role: auth.RoleOwner}
	for name, c := range map[string]struct {
		kind string
		keys []string
	}{
		"unknown kind": {"vault_opened", []string{"a"}},
		"no items":     {"order_paid", nil},
		"too many":     {"order_paid", make([]string, MaxKeys+1)},
		"not an id":    {"order_paid", []string{"a'; drop"}},
	} {
		err := s.Seen(context.Background(), owner, c.kind, c.keys)
		if status(err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: %v, want a 422", name, err)
		}
	}
	if err := s.Seen(context.Background(), Person{Role: auth.RoleViewer}, "shopper_wrote", []string{"1"}); status(err) != http.StatusForbidden {
		t.Errorf("viewer marking a ticket: %v, want 403", err)
	}
	if err := s.Looked(context.Background(), owner, "/team"); err == nil || !strings.Contains(err.Error(), "VALIDATION") {
		t.Errorf("looked at a tab without news: %v", err)
	}
}

func status(err error) int {
	var p *httpapi.Problem
	if errors.As(err, &p) {
		return p.Status
	}
	return 0
}
