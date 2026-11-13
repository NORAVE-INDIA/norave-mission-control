package integrations

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// ResendKey is the registry key of the Resend connection.
const ResendKey = "resend"

// fromShape is "name@domain.tld" or "Name <name@domain.tld>".
var fromShape = regexp.MustCompile(`^(?:[^<>@\r\n]{1,80} <[^\s<>@]+@[^\s<>@]+\.[^\s<>@]+>|[^\s<>@]+@[^\s<>@]+\.[^\s<>@]+)$`)

// ResendTester checks the key without sending an email, and the shape of the sender address.
type ResendTester struct {
	// Base points at a fake Resend in tests; empty uses the real address.
	Base string
}

// Test implements Tester.
func (t ResendTester) Test(ctx context.Context, values map[string]string) (Outcome, error) {
	key := strings.TrimSpace(values["api_key"])
	if key == "" {
		return Outcome{Message: "Save the API key first."}, nil
	}
	if from := strings.TrimSpace(values["from"]); from != "" && !fromShape.MatchString(from) {
		return Outcome{Message: "Send from should look like NORAVE <invoices@yourdomain> or invoices@yourdomain.", Conclusive: true}, nil
	}
	c := mail.NewResend(key)
	if t.Base != "" {
		c.Base = t.Base
	}
	err := c.Check(ctx)
	switch {
	case err == nil:
		if strings.TrimSpace(values["from"]) == "" {
			return Outcome{OK: true, Conclusive: true, Message: "Resend accepted the key. Add Send from once a domain is verified, until then emails only reach the Resend account's own address."}, nil
		}
		return Outcome{OK: true, Conclusive: true, Message: "Resend accepted the key, so invoices can be emailed."}, nil
	case errors.Is(err, mail.ErrNotAuthorized):
		return Outcome{Message: "Resend did not accept this API key.", Conclusive: true}, nil
	}
	return Outcome{Message: err.Error() + "."}, nil
}

// Mailer is what sending needs from Integrations: the client and the sender address. A nil Sender means the
// key is not saved yet.
type Mailer struct {
	Sender mail.Sender
	From   string
}

// ResendMailer reads the saved Resend settings. A missing sender address falls back to Resend's test sender.
func ResendMailer(values map[string]string) Mailer {
	key := strings.TrimSpace(values["api_key"])
	if key == "" {
		return Mailer{}
	}
	from := strings.TrimSpace(values["from"])
	if from == "" || !fromShape.MatchString(from) {
		from = mail.TestSender
	}
	return Mailer{Sender: mail.NewResend(key), From: from}
}
