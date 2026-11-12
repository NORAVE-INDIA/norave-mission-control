package team

import (
	"errors"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func ptr(s string) *string { return &s }

func TestCheckChange(t *testing.T) {
	owner := Actor{ID: "owner-1", Name: "Owner One", Role: auth.RoleOwner}
	admin := Actor{ID: "admin-1", Name: "Admin One", Role: auth.RoleAdmin}
	cli := Actor{Name: "command line (x)", System: true}

	viewer := Target{ID: "v-1", Role: auth.RoleViewer, Status: "active"}
	ownerTarget := Target{ID: "o-2", Role: auth.RoleOwner, Status: "active"}
	invitedOwner := Target{ID: "o-3", Role: auth.RoleOwner, Status: "invited"}
	disabledOwner := Target{ID: "o-4", Role: auth.RoleOwner, Status: "disabled"}

	tests := []struct {
		name      string
		actor     Actor
		target    Target
		role      *string
		status    *string
		remaining int // other owners active or invited, not counting the target
		wantCode  string
		wantHTTP  int
	}{
		{"admin changes a viewer to editor", admin, viewer, ptr("editor"), nil, 3, "", 0},
		{"admin disables a viewer", admin, viewer, nil, ptr("disabled"), 3, "", 0},
		{"admin may not make an owner", admin, viewer, ptr("owner"), nil, 3, "FORBIDDEN", 403},
		{"owner may make an owner", owner, viewer, ptr("owner"), nil, 3, "", 0},
		{"admin may not demote an owner", admin, ownerTarget, ptr("admin"), nil, 3, "FORBIDDEN", 403},
		{"admin may not disable an owner", admin, ownerTarget, nil, ptr("disabled"), 3, "FORBIDDEN", 403},
		{"owner demotes an owner with two others left", owner, ownerTarget, ptr("admin"), nil, 2, "", 0},
		{"owner demotes an owner with one other left", owner, ownerTarget, ptr("admin"), nil, 1, "OWNERS_REQUIRED", 422},
		{"owner disables an owner with one other left", owner, ownerTarget, nil, ptr("disabled"), 1, "OWNERS_REQUIRED", 422},
		{"owner disables an owner with two others left", owner, ownerTarget, nil, ptr("disabled"), 2, "", 0},
		{"an invited owner counts as an owner", owner, invitedOwner, ptr("viewer"), nil, 1, "OWNERS_REQUIRED", 422},
		{"a disabled owner can change role freely", owner, disabledOwner, ptr("viewer"), nil, 0, "", 0},
		{"enabling a disabled owner is fine", owner, disabledOwner, nil, ptr("active"), 0, "", 0},
		{"nobody changes their own role", Actor{ID: "v-1", Role: auth.RoleOwner}, Target{ID: "v-1", Role: auth.RoleOwner, Status: "active"}, ptr("admin"), nil, 5, "NOT_ON_YOURSELF", 422},
		{"nobody disables themself", owner, Target{ID: "owner-1", Role: auth.RoleOwner, Status: "active"}, nil, ptr("disabled"), 5, "NOT_ON_YOURSELF", 422},
		{"asking for the role you already have is not a change", owner, Target{ID: "owner-1", Role: auth.RoleOwner, Status: "active"}, ptr("owner"), nil, 5, "", 0},
		{"unknown role refused", owner, viewer, ptr("root"), nil, 3, "VALIDATION", 400},
		{"unknown status refused", owner, viewer, nil, ptr("deleted"), 3, "VALIDATION", 400},
		{"nothing to change refused", owner, viewer, nil, nil, 3, "VALIDATION", 400},
		{"command line has no self rule", cli, viewer, ptr("admin"), nil, 3, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkChange(tt.actor, tt.target, tt.role, tt.status, tt.remaining)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected problem: %v", err)
				}
				return
			}
			var p *httpapi.Problem
			if !errors.As(err, &p) {
				t.Fatalf("want a problem with code %s, got %v", tt.wantCode, err)
			}
			if p.Code != tt.wantCode || p.Status != tt.wantHTTP {
				t.Fatalf("problem = %s %d, want %s %d", p.Code, p.Status, tt.wantCode, tt.wantHTTP)
			}
			if p.Message == "" {
				t.Fatal("problems must carry a plain message")
			}
		})
	}
}

func TestOwnersRequiredMessage(t *testing.T) {
	err := checkChange(Actor{ID: "a", Role: auth.RoleOwner}, Target{ID: "b", Role: auth.RoleOwner, Status: "active"}, ptr("viewer"), nil, 1)
	var p *httpapi.Problem
	if !errors.As(err, &p) || p.Message != "Mission Control needs at least two owners." {
		t.Fatalf("wrong message: %v", err)
	}
}

func TestCanInviteRole(t *testing.T) {
	if err := checkInviteRole(Actor{Role: auth.RoleAdmin}, auth.RoleOwner); err == nil {
		t.Fatal("an admin must not invite an owner")
	}
	if err := checkInviteRole(Actor{Role: auth.RoleOwner}, auth.RoleOwner); err != nil {
		t.Fatalf("an owner may invite an owner: %v", err)
	}
	if err := checkInviteRole(Actor{Role: auth.RoleAdmin}, auth.RoleViewer); err != nil {
		t.Fatalf("an admin may invite a viewer: %v", err)
	}
	if err := checkInviteRole(Actor{Role: auth.RoleOwner}, "root"); err == nil {
		t.Fatal("unknown roles must be refused")
	}
}

func TestInviteURL(t *testing.T) {
	if got := inviteURL("http://localhost:3200", "abc"); got != "http://localhost:3200/invite/abc" {
		t.Fatal(got)
	}
}
