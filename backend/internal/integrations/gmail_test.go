package integrations

import (
	"context"
	"errors"
	"strings"
	"testing"

	pmail "github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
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
