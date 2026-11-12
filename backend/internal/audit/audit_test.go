package audit

import (
	"context"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

type fakeRecorder struct{ got []dbq.InsertAuditLogParams }

func (f *fakeRecorder) InsertAuditLog(_ context.Context, p dbq.InsertAuditLogParams) error {
	f.got = append(f.got, p)
	return nil
}

func TestRecordFillsContextAndMarshals(t *testing.T) {
	f := &fakeRecorder{}
	ctx := WithIP(context.Background(), "203.0.113.9")
	err := Record(ctx, f, Entry{
		ActorID: "0190c1a2-0000-7000-8000-000000000001", ActorLabel: "Simran Dhindsa",
		Action: ActionRoleChanged, Entity: "staff_user", EntityID: "abc",
		Before: map[string]any{"role": "viewer"}, After: map[string]any{"role": "admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	p := f.got[0]
	if p.Ip != "203.0.113.9" || p.ActorLabel != "Simran Dhindsa" || p.Action != "team.role_changed" || p.EntityID != "abc" {
		t.Fatalf("unexpected params %+v", p)
	}
	if p.ActorID == nil || *p.ActorID != "0190c1a2-0000-7000-8000-000000000001" {
		t.Fatal("actor id lost")
	}
	if string(p.Before) != `{"role":"viewer"}` || string(p.After) != `{"role":"admin"}` {
		t.Fatalf("before/after = %s / %s", p.Before, p.After)
	}
}

func TestRecordWithoutActorOrChanges(t *testing.T) {
	f := &fakeRecorder{}
	if err := Record(context.Background(), f, Entry{ActorLabel: UnknownVisitor, Action: ActionSignInFailed, Entity: "session"}); err != nil {
		t.Fatal(err)
	}
	p := f.got[0]
	if p.ActorID != nil || p.Before != nil || p.After != nil || p.Ip != "" {
		t.Fatalf("empty fields must stay empty: %+v", p)
	}
}

func TestRecordRefusesIncompleteEntries(t *testing.T) {
	f := &fakeRecorder{}
	for name, e := range map[string]Entry{
		"no label":  {Action: "x", Entity: "y"},
		"no action": {ActorLabel: "a", Entity: "y"},
		"no entity": {ActorLabel: "a", Action: "x"},
	} {
		if err := Record(context.Background(), f, e); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	if len(f.got) != 0 {
		t.Fatal("nothing may be written for a refused entry")
	}
}

func TestRecordNeverStoresSecrets(t *testing.T) {
	f := &fakeRecorder{}
	bad := []map[string]any{
		{"password": "x"},
		{"password_hash": "x"},
		{"token": "x"},
		{"session_token": "x"},
		{"totp_secret": "x"},
		{"code": "123456"},
		{"recovery_code": "abcde-12345"},
		{"nested": map[string]any{"api_secret": "x"}},
		{"list": []any{map[string]any{"token_hash": "x"}}},
	}
	for _, b := range bad {
		if err := Record(context.Background(), f, Entry{ActorLabel: "a", Action: "x", Entity: "y", After: b}); err == nil || !strings.Contains(err.Error(), "secret") {
			t.Errorf("%v: want a secret refusal, got %v", b, err)
		}
	}
	good := map[string]any{"email": "s***@gmail.com", "role": "admin", "codes_left": 9, "count": 3}
	if err := Record(context.Background(), f, Entry{ActorLabel: "a", Action: "x", Entity: "y", After: good}); err != nil {
		t.Fatalf("ordinary fields refused: %v", err)
	}
}

func TestCommandLineActor(t *testing.T) {
	a := CommandLineActor()
	if !strings.HasPrefix(a, "command line (") || !strings.HasSuffix(a, ")") || len(a) < len("command line (x)") {
		t.Fatalf("label = %q", a)
	}
}

func TestRecordNeverCarriesAnInvalidAddress(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.9":       "203.0.113.9",
		"2001:db8::1":       "2001:db8::1",
		"::ffff:1.2.3.4":    "1.2.3.4",
		"fe80::1%eth0":      "fe80::1",
		"":                  "",
		"not-an-ip":         "",
		"1.2.3.4, 5.6.7.8":  "",
		"'; DROP TABLE x;-": "",
	} {
		f := &fakeRecorder{}
		if err := Record(WithIP(context.Background(), in), f, Entry{ActorLabel: "a", Action: "x", Entity: "y"}); err != nil {
			t.Fatal(err)
		}
		if got := f.got[0].Ip; got != want {
			t.Errorf("ip %q stored as %q, want %q", in, got, want)
		}
	}
}

func TestRecordDropsNULCharacters(t *testing.T) {
	f := &fakeRecorder{}
	err := Record(context.Background(), f, Entry{
		ActorLabel: "A\x00B", Action: "x", Entity: "y", EntityID: "e\x00",
		After: map[string]any{"name": "C\x00D", "k\x00": []any{"x\x00"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	p := f.got[0]
	if p.ActorLabel != "AB" || p.EntityID != "e" || strings.Contains(string(p.After), `\u0000`) || !strings.Contains(string(p.After), `"CD"`) {
		t.Fatalf("not cleaned: %+v after=%s", p, p.After)
	}
}
