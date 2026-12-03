package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/team"
)

type fakeTeam struct {
	existing *dbq.AdminStaffUser // nil means the account does not exist yet
	calls    []string
}

func (f *fakeTeam) FindByEmail(context.Context, string) (dbq.AdminStaffUser, error) {
	if f.existing == nil {
		return dbq.AdminStaffUser{}, &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND"}
	}
	return *f.existing, nil
}

func (f *fakeTeam) Invite(_ context.Context, _ team.Actor, in team.InviteInput) (team.InviteResult, error) {
	f.calls = append(f.calls, "invite:"+in.Role)
	return team.InviteResult{Member: team.Member{ID: "new-id"}, InviteLink: team.InviteLink{URL: "http://localhost:3200/invite/tok-new"}}, nil
}

func (f *fakeTeam) RenewInvite(context.Context, team.Actor, string) (team.InviteLink, error) {
	f.calls = append(f.calls, "renew")
	return team.InviteLink{URL: "http://localhost:3200/invite/tok-renew"}, nil
}

func (f *fakeTeam) Reset2FA(context.Context, team.Actor, string) (team.InviteLink, error) {
	f.calls = append(f.calls, "reset")
	return team.InviteLink{URL: "http://localhost:3200/invite/tok-reset"}, nil
}

func (f *fakeTeam) Update(_ context.Context, _ team.Actor, _ string, role, status *string) (team.Member, error) {
	switch {
	case status != nil:
		f.calls = append(f.calls, "status:"+*status)
		f.existing.Status = "invited" // enabling someone with no password sends them back to invited
	case role != nil:
		f.calls = append(f.calls, "role:"+*role)
		f.existing.Role = *role
	}
	return team.Member{}, nil
}

func (f *fakeTeam) Unlock(context.Context, team.Actor, string) error {
	f.calls = append(f.calls, "unlock")
	return nil
}

type fakeAuth struct{ tokens, passwords []string }

func (f *fakeAuth) AcceptInvite(_ context.Context, token, password string) (auth.EnrolStart, error) {
	f.tokens = append(f.tokens, token)
	f.passwords = append(f.passwords, password)
	return auth.EnrolStart{Secret: "JBSWY3DPEHPK3PXP", MFAToken: "mfa"}, nil
}

func (f *fakeAuth) FinishEnrolment(_ context.Context, _, mfa, code string, _ auth.Client) (auth.EnrolResult, error) {
	if mfa != "mfa" || len(code) != 6 {
		return auth.EnrolResult{}, errors.New("bad enrolment input")
	}
	return auth.EnrolResult{Session: auth.SessionResult{ID: "sess"}}, nil
}

func (f *fakeAuth) Logout(context.Context, *auth.Principal) error { return nil }

func TestEnsureCreatesRefreshesAndFixesAccounts(t *testing.T) {
	owner := spec{auth.RoleOwner, "qa-owner@qa.invalid", "QA Owner"}
	for _, tc := range []struct {
		name     string
		existing *dbq.AdminStaffUser
		want     string // the team calls, in order
		token    string
	}{
		{"a missing account is invited", nil, "invite:owner,unlock", "tok-new"},
		{"an account that already joined is reset", &dbq.AdminStaffUser{ID: "x", Role: "owner", Status: "active"}, "reset,unlock", "tok-reset"},
		{"an account still invited gets a new invite", &dbq.AdminStaffUser{ID: "x", Role: "owner", Status: "invited"}, "renew,unlock", "tok-renew"},
		{"a wrong role is fixed first", &dbq.AdminStaffUser{ID: "x", Role: "viewer", Status: "active"}, "role:owner,reset,unlock", "tok-reset"},
		{"a disabled account is enabled first", &dbq.AdminStaffUser{ID: "x", Role: "owner", Status: "disabled"}, "status:active,renew,unlock", "tok-renew"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ft, fa := &fakeTeam{existing: tc.existing}, &fakeAuth{}
			acc, err := ensure(context.Background(), ft, fa, team.Actor{System: true}, owner)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(ft.calls, ","); got != tc.want {
				t.Errorf("calls = %q, want %q", got, tc.want)
			}
			if len(fa.tokens) != 1 || fa.tokens[0] != tc.token {
				t.Errorf("token = %v, want %q", fa.tokens, tc.token)
			}
			if acc.Role != "owner" || acc.Email != "qa-owner@qa.invalid" || acc.TOTPSecret == "" || acc.Password != fa.passwords[0] || len(acc.Password) < 24 {
				t.Errorf("unexpected account %+v", acc)
			}
		})
	}
}

// TestSpecsAreTheQAOwnerEditorAndViewer: the owner first (tools read the first account), then one limited role that
// edits, one that only looks and the people who pack. Every address is a QA one, which production refuses.
func TestSpecsAreTheQAOwnerEditorAndViewer(t *testing.T) {
	want := []spec{{"owner", "qa-owner@qa.invalid", "QA Owner"}, {"editor", "qa-editor@qa.invalid", "QA Editor"}, {"viewer", "qa-viewer@qa.invalid", "QA Viewer"},
		{"operations", "qa-operations@qa.invalid", "QA Operations"}, {"admin", "qa-admin@qa.invalid", "QA Admin"}, {"finance", "qa-finance@qa.invalid", "QA Finance"}}
	if len(specs) != len(want) {
		t.Fatalf("unexpected specs %+v", specs)
	}
	for i, s := range specs {
		if s != want[i] || !auth.IsQAEmail(s.email) {
			t.Errorf("spec %d = %+v, want %+v", i, s, want[i])
		}
	}
}
