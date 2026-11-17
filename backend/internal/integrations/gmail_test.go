package integrations

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	pmail "github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

type fakeChecker struct{ err error }

func (f fakeChecker) Check(context.Context) error { return f.err }

func TestGmailTester(t *testing.T) {
	with := func(err error) GmailTester {
		return GmailTester{Sender: func(string, string) checker { return fakeChecker{err: err} }}
	}
	ctx := context.Background()
	cases := []struct {
		name       string
		tester     GmailTester
		values     map[string]string
		ok, final  bool
		hasMessage string
	}{
		{"nothing saved", with(nil), map[string]string{}, false, false, "Save the Gmail address"},
		{"not an address", with(nil), map[string]string{"address": "norave", "app_password": "x"}, false, true, "should look like"},
		{"accepted", with(nil), map[string]string{"address": "norave.india@gmail.com", "app_password": "abcd efgh ijkl mnop"}, true, true, "emailed from norave.india@gmail.com"},
		{"wrong password", with(pmail.ErrSMTPNotAuthorized), map[string]string{"address": "a@gmail.com", "app_password": "x"}, false, true, "not the normal password"},
		{"network down", with(pmail.ErrUnreachable), map[string]string{"address": "a@gmail.com", "app_password": "x"}, false, false, "could not be reached"},
	}
	for _, c := range cases {
		out, err := c.tester.Test(ctx, c.values)
		if err != nil || out.OK != c.ok || out.Conclusive != c.final || !strings.Contains(out.Message, c.hasMessage) {
			t.Errorf("%s: %+v %v", c.name, out, err)
		}
		if strings.Contains(out.Message, "..") {
			t.Errorf("%s: double full stop in %q", c.name, out.Message)
		}
	}
}

func TestAppPasswordIsSavedWithoutSpaces(t *testing.T) {
	gmail, _ := Find(GmailKey)
	f, ok := gmail.Field("app_password")
	if !ok || !f.Squash || !f.Secret {
		t.Fatalf("the app password must be secret and squashed: %+v", f)
	}
}

func TestGmailMailer(t *testing.T) {
	if m := GmailMailer(map[string]string{"address": "a@gmail.com"}); m.Sender != nil {
		t.Fatal("without an app password Gmail is not set up")
	}
	m := GmailMailer(map[string]string{"address": " norave.india@gmail.com ", "app_password": "abcd efgh ijkl mnop"})
	s, ok := m.Sender.(*pmail.SMTP)
	if !ok || m.From != "NORAVE <norave.india@gmail.com>" || s.Password != "abcdefghijklmnop" {
		t.Fatalf("gmail mailer: %+v", m)
	}
	if !errors.Is(pmail.ErrSMTPNotAuthorized, pmail.ErrSMTPNotAuthorized) {
		t.Fatal("sentinel")
	}
}

// A setting saved by another copy of Mission Control under its own Vault key (local and staging share the
// development database) shows as saved instead of breaking the whole Integrations page.
func TestViewShowsASettingFromAnotherVaultKeyAsSaved(t *testing.T) {
	keyA := bytesOf(32, 1)
	keyB := bytesOf(32, 2)
	resend, _ := Find(ResendKey)
	f, _ := resend.Field("from")
	sealed, err := crypto.SealItem(keyB, "item-1", resend.ItemName(f), []byte("NORAVE <invoices@norave.in>"), nil)
	if err != nil {
		t.Fatal(err)
	}
	it := dbq.VaultItem{ID: "item-1", Name: resend.ItemName(f), ValueCiphertext: sealed.ValueCiphertext, ValueNonce: sealed.ValueNonce,
		WrappedKey: sealed.WrappedKey, WrappedKeyNonce: sealed.WrappedKeyNonce, KeyVersion: sealed.KeyVersion}
	byKey := map[string]dbq.VaultItem{resend.ItemKey(f): it}

	other := &Service{keys: crypto.Keys{Master: keyA}}
	v, err := other.view(resend, byKey, nil)
	if err != nil {
		t.Fatalf("a setting under another key must not break the page: %v", err)
	}
	for _, fv := range v.Fields {
		if fv.Key == "from" && (!fv.Set || fv.Value != nil) {
			t.Fatalf("it should show as saved, without its text: %+v", fv)
		}
	}
	same := &Service{keys: crypto.Keys{Master: keyB}}
	v, err = same.view(resend, byKey, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, fv := range v.Fields {
		if fv.Key == "from" && (fv.Value == nil || *fv.Value != "NORAVE <invoices@norave.in>") {
			t.Fatalf("with its own key the text shows: %+v", fv)
		}
	}
}

func bytesOf(n int, b byte) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}
