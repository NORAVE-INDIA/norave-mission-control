package team

import (
	"errors"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func TestCheckDelete(t *testing.T) {
	owner := Actor{ID: "o1", Name: "Owner", Role: "owner"}
	for _, tc := range []struct {
		name   string
		actor  Actor
		target Target
		want   string
	}{
		{"an owner deletes a disabled member", owner, Target{ID: "m1", Role: "editor", Status: "disabled"}, ""},
		{"an owner deletes a disabled owner", owner, Target{ID: "o2", Role: "owner", Status: "disabled"}, ""},
		{"an admin cannot", Actor{ID: "a1", Role: "admin"}, Target{ID: "m1", Status: "disabled"}, "FORBIDDEN"},
		{"the command line cannot", Actor{System: true}, Target{ID: "m1", Status: "disabled"}, "FORBIDDEN"},
		{"not yourself", owner, Target{ID: "o1", Role: "owner", Status: "disabled"}, "FORBIDDEN"},
		{"an active member must be disabled first", owner, Target{ID: "m1", Status: "active"}, "NOT_DISABLED"},
		{"an invited member must be disabled first", owner, Target{ID: "m1", Status: "invited"}, "NOT_DISABLED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ""
			var p *httpapi.Problem
			if err := checkDelete(tc.actor, tc.target); errors.As(err, &p) {
				got = p.Code
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCheckReset(t *testing.T) {
	owner := Actor{ID: "o1", Name: "Owner", Role: "owner"}
	admin := Actor{ID: "a1", Name: "Admin", Role: "admin"}
	for _, tc := range []struct {
		name   string
		actor  Actor
		target Target
		want   string
	}{
		{"an owner resets an editor", owner, Target{ID: "m1", Role: "editor"}, ""},
		{"an owner resets another owner", owner, Target{ID: "o2", Role: "owner"}, ""},
		{"an admin resets a viewer", admin, Target{ID: "m1", Role: "viewer"}, ""},
		{"an admin resets another admin", admin, Target{ID: "a2", Role: "admin"}, ""},
		{"an admin cannot reset an owner", admin, Target{ID: "o1", Role: "owner"}, "FORBIDDEN"},
		{"not yourself", owner, Target{ID: "o1", Role: "owner"}, "FORBIDDEN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ""
			var p *httpapi.Problem
			if err := checkReset(tc.actor, tc.target); errors.As(err, &p) {
				got = p.Code
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
