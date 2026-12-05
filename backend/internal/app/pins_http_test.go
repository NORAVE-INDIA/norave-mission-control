package app_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Pinned pages: a person saves their own pins, in order; the session carries them on every request; another person's
// pins are untouched; a save from a tab that read an older list is refused (409) and changes nothing; a bad list is
// refused in words; each save is in the audit log; signed out is refused.
func TestPinsHTTP(t *testing.T) {
	e := newEnv(t)
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)

	pinsOf := func(p *person) string {
		t.Helper()
		return fmt.Sprint(p.b.get("/v1/auth/session").json["pins"])
	}
	if got := pinsOf(owner); got != "[]" {
		t.Fatalf("no pins at first: %s", got)
	}
	none := []string{}
	r := owner.b.put("/v1/auth/pins", map[string]any{"pins": []string{"/expenses", "/site#menu"}, "was": none})
	mustCode(t, "save pins", r, 200, "")
	if got := fmt.Sprint(r.json["pins"]); got != "[/expenses /site#menu]" {
		t.Errorf("saved: %s", got)
	}
	if got := pinsOf(owner); got != "[/expenses /site#menu]" {
		t.Errorf("the session carries the pins in order: %s", got)
	}
	if got := pinsOf(viewer); got != "[]" {
		t.Errorf("another person's pins changed: %s", got)
	}
	now := []string{"/expenses", "/site#menu"}
	nine := map[string]any{"pins": []string{"/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h", "/i"}, "was": now}
	if r := owner.b.put("/v1/auth/pins", nine); r.code != 400 || !strings.Contains(r.str("error", "message"), "Eight pinned already") {
		t.Errorf("nine pins: %d %s", r.code, r.body)
	}
	mustCode(t, "a repeat", owner.b.put("/v1/auth/pins", map[string]any{"pins": []string{"/orders", "/orders"}, "was": now}), 400, "BAD_PINS")
	mustCode(t, "another site", owner.b.put("/v1/auth/pins", map[string]any{"pins": []string{"https://evil.example"}, "was": now}), 400, "BAD_PINS")
	mustCode(t, "no list", owner.b.put("/v1/auth/pins", map[string]any{}), 400, "")
	// A second tab still showing no pins tries to pin Orders: refused, the pins stay as the first tab saved them.
	mustCode(t, "a tab that read an older list", owner.b.put("/v1/auth/pins", map[string]any{"pins": []string{"/orders"}, "was": none}), 409, "PINS_CHANGED")
	if got := pinsOf(owner); got != "[/expenses /site#menu]" {
		t.Errorf("a refused list changed the pins: %s", got)
	}
	// A viewer pins too: it is their own menu.
	mustCode(t, "a viewer pins", viewer.b.put("/v1/auth/pins", map[string]any{"pins": []string{"/"}, "was": none}), 200, "")
	mustCode(t, "unpin everything", owner.b.put("/v1/auth/pins", map[string]any{"pins": none, "was": now}), 200, "")
	if got := pinsOf(owner); got != "[]" {
		t.Errorf("unpinned all: %s", got)
	}
	if n := e.queryStr(`SELECT count(*)::text FROM admin.audit_log WHERE action = 'account.pins_changed' AND request_id = ANY($1::text[])`, e.requestsSoFar()); n != "3" {
		t.Errorf("audit rows: %s, want 3 (two by the owner, one by the viewer)", n)
	}
	if r := e.newBrowser().put("/v1/auth/pins", map[string]any{"pins": []string{"/"}, "was": none}); r.code != 401 && r.code != 403 {
		t.Errorf("signed out saved pins: %d", r.code)
	}
}
