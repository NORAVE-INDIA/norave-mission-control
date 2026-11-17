package integrations

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	pmail "github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// GmailKey is the registry key of the Gmail connection: sending invites and invoices through a Gmail address
// with an app password, to anyone, with no domain needed. When it is set up it is used instead of Resend.
const GmailKey = "gmail"

// checker signs in to a mail server without sending anything.
type checker interface{ Check(context.Context) error }

// GmailTester signs in to Gmail with the saved address and app password, without sending anything.
type GmailTester struct {
	// Sender replaces the real Gmail client in tests.
	Sender func(address, appPassword string) checker
}

// Test implements Tester.
func (t GmailTester) Test(ctx context.Context, values map[string]string) (Outcome, error) {
	address := strings.TrimSpace(values["address"])
	pass := strings.TrimSpace(values["app_password"])
	if address == "" || pass == "" {
		return Outcome{Message: "Save the Gmail address and the app password first."}, nil
	}
	if a, err := mail.ParseAddress(address); err != nil || a.Address != address {
		return Outcome{Message: "The Gmail address should look like norave.india@gmail.com.", Conclusive: true}, nil
	}
	var c checker = pmail.NewGmail(address, pass)
	if t.Sender != nil {
		c = t.Sender(address, pass)
	}
	err := c.Check(ctx)
	switch {
	case err == nil:
		return Outcome{OK: true, Conclusive: true, Message: "Gmail accepted the app password, so invites and invoices are emailed from " + address + "."}, nil
	case errors.Is(err, pmail.ErrSMTPNotAuthorized):
		return Outcome{Message: "Gmail did not accept this address and app password. Use an app password from the Google account, not the normal password.", Conclusive: true}, nil
	}
	return Outcome{Message: err.Error() + "."}, nil
}

// GmailMailer reads the saved Gmail settings. A nil Sender means they are not saved.
func GmailMailer(values map[string]string) Mailer {
	address := strings.TrimSpace(values["address"])
	pass := strings.TrimSpace(values["app_password"])
	if address == "" || pass == "" {
		return Mailer{}
	}
	return Mailer{Sender: pmail.NewGmail(address, pass), From: "NORAVE <" + address + ">"}
}

// MailerNow is the sender for invites and invoices, read on each send: Gmail when it is set up, otherwise
// Resend. A nil Sender means neither is set up.
func MailerNow(ctx context.Context, d dbq.DBTX, master []byte) (Mailer, error) {
	gmail, _ := Find(GmailKey)
	vals, err := Values(ctx, d, master, gmail)
	if err != nil {
		return Mailer{}, err
	}
	if m := GmailMailer(vals); m.Sender != nil {
		return m, nil
	}
	resend, _ := Find(ResendKey)
	if vals, err = Values(ctx, d, master, resend); err != nil {
		return Mailer{}, err
	}
	return ResendMailer(vals), nil
}
