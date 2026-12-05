package app_test

import (
	"fmt"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Pinned pages: a person saves their own pins, in order; the session carries them on every request; another person's
// pins are untouched; a bad list is refused in words; signed out is refused.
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
	r := owner.b.put("/v1/auth/pins", map[string]any{"pins": []string{"/expenses", "/site#menu"}})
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
	mustCode(t, "nine pins", owner.b.put("/v1/auth/pins", map[string]any{"pins": []string{"/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h", "/i"}}), 400, "")
	mustCode(t, "a repeat", owner.b.put("/v1/auth/pins", map[string]any{"pins": []string{"/orders", "/orders"}}), 400, "BAD_PINS")
	mustCode(t, "another site", owner.b.put("/v1/auth/pins", map[string]any{"pins": []string{"https://evil.example"}}), 400, "BAD_PINS")
	mustCode(t, "no list", owner.b.put("/v1/auth/pins", map[string]any{}), 400, "")
	if got := pinsOf(owner); got != "[/expenses /site#menu]" {
		t.Errorf("a refused list changed the pins: %s", got)
	}
	// A viewer pins too: it is their own menu.
	mustCode(t, "a viewer pins", viewer.b.put("/v1/auth/pins", map[string]any{"pins": []string{"/"}}), 200, "")
	mustCode(t, "unpin everything", owner.b.put("/v1/auth/pins", map[string]any{"pins": []string{}}), 200, "")
	if got := pinsOf(owner); got != "[]" {
		t.Errorf("unpinned all: %s", got)
	}
	if r := e.newBrowser().put("/v1/auth/pins", map[string]any{"pins": []string{"/"}}); r.code != 401 && r.code != 403 {
		t.Errorf("signed out saved pins: %d", r.code)
	}
}
