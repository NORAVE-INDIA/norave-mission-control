package site

import (
	"errors"
	"net/http"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

func TestCheckDesign(t *testing.T) {
	for _, tt := range []struct {
		in, want string
		bad      bool
	}{
		{"", designCurrent, false},
		{"current", designCurrent, false},
		{"team", designTeam, false},
		{"everyone", designEveryone, false},
		{"EVERYONE", "EVERYONE", true},
		{"v2", "v2", true},
	} {
		v, bad := checkDesign(tt.in)
		if v != tt.want {
			t.Errorf("checkDesign(%q) = %v, want %s", tt.in, v, tt.want)
		}
		if _, got := bad["design"]; got != tt.bad {
			t.Errorf("checkDesign(%q) refused = %v, want %v", tt.in, got, tt.bad)
		}
	}
}

func TestDesignOfAndFlat(t *testing.T) {
	// A site from before the switch, or a value this build does not know, is today's store, as the store reads it.
	for _, p := range []map[string]any{{}, {"design": "gone"}, {"design": 3}} {
		if got := designOf(p); got != designCurrent {
			t.Errorf("designOf(%v) = %s, want current", p, got)
		}
	}
	out := map[string]any{}
	designFlat(designOf(map[string]any{"design": "team"}), out)
	if out["design"] != "New store for the team" {
		t.Errorf("flat = %v", out)
	}
}

func TestDesignReadiness(t *testing.T) {
	if r := designReadiness(designCurrent); len(r) != 0 {
		t.Errorf("today's store warns: %v", r)
	}
	for _, d := range []string{designTeam, designEveryone} {
		if r := designReadiness(d); len(r) != 1 || r[0].Level != levelWarning || r[0].Section != "design" {
			t.Errorf("%s readiness = %v", d, r)
		}
	}
}

func TestRestoreNeverMovesDesign(t *testing.T) {
	base := map[string]any{"design": designEveryone}
	old := map[string]any{"design": designCurrent}
	if got := designOf(restoredPayload(base, nil, old)); got != designEveryone {
		t.Errorf("a restore moved the switch to %s", got)
	}
}

func TestDesignAllowed(t *testing.T) {
	owner, admin, editor, viewer := Actor{Role: "owner"}, Actor{Role: "admin"}, Actor{Role: "editor"}, Actor{Role: "viewer"}
	base := map[string]any{"design": designTeam}
	tests := []struct {
		name  string
		actor Actor
		base  map[string]any
		parts map[string]any
		ok    bool
	}{
		{"owner moves it", owner, base, map[string]any{"design": designEveryone}, true},
		{"admin moves it", admin, base, map[string]any{"design": designCurrent}, true},
		{"editor refused", editor, base, map[string]any{"design": designEveryone}, false},
		{"editor refused on a first draft", editor, map[string]any{}, map[string]any{"design": designTeam}, false},
		{"editor sends it unchanged", editor, base, map[string]any{"design": designTeam}, true},
		{"editor leaves it out", editor, base, map[string]any{"theme": map[string]any{}}, true},
		{"viewer refused", viewer, base, map[string]any{"design": designCurrent}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := designAllowed(tt.actor, tt.base, tt.parts)
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok %v", err, tt.ok)
			}
			var p *httpapi.Problem
			if err != nil && (!errors.As(err, &p) || p.Status != http.StatusForbidden || p.Fields["design"] == "") {
				t.Errorf("refusal = %#v", err)
			}
		})
	}
}

func TestCheckPartsDesign(t *testing.T) {
	d := designTeam
	parts, bad := checkParts(DraftInput{Design: &d})
	if len(bad) != 0 || parts["design"] != designTeam {
		t.Errorf("parts = %v, bad %v", parts, bad)
	}
	if (DraftInput{Design: &d}).empty() {
		t.Error("a save with only the design is not empty")
	}
}

// The switch, the highlight and the frame words show in the publish diff and the history, so turning on the new
// store is never an invisible change.
func TestNewStoreInEveryList(t *testing.T) {
	keys := publish.FieldKeys(publish.SiteFields)
	for _, k := range append([]string{"design", "theme_accent"}, frameKeys...) {
		if !contains(keys, k) {
			t.Errorf("SiteFields misses %s", k)
		}
	}
	a, b := map[string]any{}, map[string]any{}
	designFlat(designCurrent, a)
	designFlat(designEveryone, b)
	themeFlat(themeOf(map[string]any{}), a)
	themeFlat(themeOf(map[string]any{"theme": map[string]any{"accent": "ink"}}), b)
	if got := changedFields(a, b); !contains(got, "design") || !contains(got, "theme_accent") {
		t.Errorf("changedFields %v", got)
	}
	if res := publish.Diff(publish.SiteFields, a, b); len(res.Changes) != 2 {
		t.Errorf("diff = %+v", res.Changes)
	}
}
