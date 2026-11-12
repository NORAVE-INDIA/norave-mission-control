package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/team"
)

type fakeOps struct {
	found    dbq.AdminStaffUser
	findErr  error
	renewed  []string
	reset    []string
	unlocked []string
	system   []bool
	labelled []string
}

func (f *fakeOps) List(context.Context) ([]team.Member, error) {
	return []team.Member{
		{FullName: "Simran Dhindsa", Email: "s@example.com", Role: "owner", Status: "active", TwoFactor: true},
		{FullName: "Akash Boparai", Email: "a@example.com", Role: "owner", Status: "invited"},
	}, nil
}

func (f *fakeOps) FindByEmail(context.Context, string) (dbq.AdminStaffUser, error) {
	return f.found, f.findErr
}

func (f *fakeOps) RenewInvite(_ context.Context, a team.Actor, id string) (team.InviteLink, error) {
	f.renewed = append(f.renewed, id)
	f.system = append(f.system, a.System)
	f.labelled = append(f.labelled, a.Name)
	return team.InviteLink{URL: "http://localhost:3200/invite/tok", ExpiresAt: time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)}, nil
}

func (f *fakeOps) Reset2FA(_ context.Context, a team.Actor, id string) (team.InviteLink, error) {
	f.reset = append(f.reset, id)
	f.system = append(f.system, a.System)
	f.labelled = append(f.labelled, a.Name)
	return team.InviteLink{URL: "http://localhost:3200/invite/new", ExpiresAt: time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)}, nil
}

func (f *fakeOps) Unlock(_ context.Context, a team.Actor, id string) error {
	f.unlocked = append(f.unlocked, id)
	f.system = append(f.system, a.System)
	f.labelled = append(f.labelled, a.Name)
	return nil
}

func TestUnlockClearsAsCommandLine(t *testing.T) {
	f := &fakeOps{found: dbq.AdminStaffUser{ID: "id-3", FullName: "Akash Boparai", Email: "a@example.com"}}
	var out bytes.Buffer
	if err := execute(context.Background(), f, []string{"unlock", "a@example.com"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if len(f.unlocked) != 1 || f.unlocked[0] != "id-3" || !f.system[0] || !strings.HasPrefix(f.labelled[0], "command line (") {
		t.Fatalf("unlocked=%v system=%v label=%v", f.unlocked, f.system, f.labelled)
	}
	if !strings.Contains(out.String(), "Akash Boparai") {
		t.Fatalf("output = %q", out.String())
	}
	missing := &fakeOps{findErr: errors.New("not found")}
	if err := execute(context.Background(), missing, []string{"unlock", "x@example.com"}, strings.NewReader(""), &bytes.Buffer{}); err == nil || len(missing.unlocked) != 0 {
		t.Fatalf("an unknown person must stop the command: %v %v", err, missing.unlocked)
	}
}

func TestInvitePrintsLinkAsCommandLine(t *testing.T) {
	f := &fakeOps{found: dbq.AdminStaffUser{ID: "id-1", FullName: "Akash Boparai", Email: "a@example.com"}}
	var out bytes.Buffer
	if err := execute(context.Background(), f, []string{"invite", "a@example.com"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if len(f.renewed) != 1 || f.renewed[0] != "id-1" || !f.system[0] {
		t.Fatalf("renewed = %v system = %v", f.renewed, f.system)
	}
	if !strings.HasPrefix(f.labelled[0], "command line (") {
		t.Fatalf("actor label = %q", f.labelled[0])
	}
	if !strings.Contains(out.String(), "http://localhost:3200/invite/tok") || !strings.Contains(out.String(), "Akash Boparai") {
		t.Fatalf("output = %q", out.String())
	}
	if !strings.Contains(out.String(), "3:30 PM") {
		t.Fatalf("expiry should be 12 hour India time: %q", out.String())
	}
}

func TestReset2FAAsksToTypeTheEmailAgain(t *testing.T) {
	user := dbq.AdminStaffUser{ID: "id-2", FullName: "Harman Dhindsa", Email: "h@example.com"}
	tests := []struct {
		name      string
		typed     string
		wantReset bool
	}{
		{"exact", "h@example.com\n", true},
		{"other case and spaces", "  H@Example.com \n", true},
		{"no newline at end of input", "h@example.com", true},
		{"wrong email", "x@example.com\n", false},
		{"empty", "\n", false},
		{"closed input", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeOps{found: user}
			var out bytes.Buffer
			err := execute(context.Background(), f, []string{"reset-2fa", "h@example.com"}, strings.NewReader(tt.typed), &out)
			if tt.wantReset {
				if err != nil || len(f.reset) != 1 || f.reset[0] != "id-2" || !strings.Contains(out.String(), "/invite/new") {
					t.Fatalf("err=%v reset=%v out=%q", err, f.reset, out.String())
				}
				return
			}
			if err == nil || len(f.reset) != 0 {
				t.Fatalf("must not reset without the right confirmation: err=%v reset=%v", err, f.reset)
			}
		})
	}
}

func TestUnknownPersonStopsTheCommand(t *testing.T) {
	f := &fakeOps{findErr: errors.New("not found")}
	for _, cmd := range [][]string{{"invite", "x@example.com"}, {"reset-2fa", "x@example.com"}, {"unlock", "x@example.com"}} {
		if err := execute(context.Background(), f, cmd, strings.NewReader("x@example.com\n"), &bytes.Buffer{}); err == nil {
			t.Fatalf("%v should fail for an unknown person", cmd)
		}
	}
	if len(f.renewed)+len(f.reset)+len(f.unlocked) != 0 {
		t.Fatal("nothing may change for an unknown person")
	}
}

func TestListShowsNamesRolesStatusAndTwoFactor(t *testing.T) {
	var out bytes.Buffer
	if err := execute(context.Background(), &fakeOps{}, []string{"list"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Simran Dhindsa", "owner", "active", "on", "Akash Boparai", "invited", "off"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("list output missing %q:\n%s", want, out.String())
		}
	}
}

func TestRunRejectsBadArguments(t *testing.T) {
	for _, args := range [][]string{nil, {"nope"}, {"invite"}, {"invite", "a", "b"}, {"list", "extra"}, {"reset-2fa"}, {"unlock"}, {"unlock", "a", "b"}} {
		if err := run(args); err == nil {
			t.Errorf("run(%v) should be refused", args)
		}
	}
}
