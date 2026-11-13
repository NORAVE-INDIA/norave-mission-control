package invoice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// Mailer is how invoices are emailed: the sender and the address they come from. A nil Sender means email is not
// set up yet.
type Mailer struct {
	Sender mail.Sender
	From   string
}

// WithMailer reads the email settings on each send, so saving the key in Integrations is all it takes.
func (s *Service) WithMailer(f func(context.Context) (Mailer, error)) *Service {
	s.mailer = f
	return s
}

// maxEmailsPerHour is how often one invoice may be emailed in an hour, so a slip cannot flood a customer.
const maxEmailsPerHour = 5

var errEmailNotSetUp = problem(http.StatusConflict, "EMAIL_NOT_SET_UP",
	"Email is not set up yet. Download the PDF and send it on WhatsApp, or add the Resend key in Integrations.", nil)

// MaskEmail hides most of an address for logs and history: harpreet@gmail.com becomes h***@gmail.com.
func MaskEmail(e string) string {
	at := strings.LastIndex(e, "@")
	if at < 1 {
		return "***"
	}
	return e[:1] + "***" + e[at:]
}

// mailerNow is the current email setup, an empty Mailer when there is none.
func (s *Service) mailerNow(ctx context.Context) (Mailer, error) {
	if s.mailer == nil {
		return Mailer{}, nil
	}
	return s.mailer(ctx)
}

// EmailReady says whether invoices can be emailed now. A setting that cannot be read counts as not ready.
func (s *Service) EmailReady(ctx context.Context) bool {
	m, err := s.mailerNow(ctx)
	return err == nil && m.Sender != nil
}

// Email sends an issued invoice's original PDF to an address, and writes it in the invoice's history and the
// audit log with the address masked.
func (s *Service) Email(ctx context.Context, actor Actor, id, to string) (Invoice, error) {
	to = strings.ToLower(strings.TrimSpace(to))
	if to == "" || len(to) > 254 || !emailShape.MatchString(to) {
		return Invoice{}, problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the email address.", map[string]string{"to": "Enter an email address like name@example.com."})
	}
	m, err := s.mailerNow(ctx)
	if err != nil {
		return Invoice{}, fmt.Errorf("read email settings: %w", err)
	}
	if m.Sender == nil {
		return Invoice{}, errEmailNotSetUp
	}
	p, row, err := s.printed(ctx, id)
	if err != nil {
		return Invoice{}, err
	}
	if row.Status != "issued" {
		return Invoice{}, problem(http.StatusConflict, "NOT_ISSUED", "A cancelled invoice is not sent to the customer.", nil)
	}
	sent, err := s.q.CountInvoiceEventsSince(ctx, dbq.CountInvoiceEventsSinceParams{InvoiceID: id, Kind: "emailed", Since: s.now().Add(-time.Hour)})
	if err != nil {
		return Invoice{}, fmt.Errorf("count emails: %w", err)
	}
	if sent >= maxEmailsPerHour {
		return Invoice{}, problem(http.StatusTooManyRequests, "TOO_MANY_EMAILS", fmt.Sprintf("This invoice was emailed %d times in the last hour. Try again later.", sent), nil)
	}
	var sl Seller
	_ = json.Unmarshal(row.Seller, &sl) // an issued invoice always has its seller copy; empty names fall back below
	msg := message(m.From, to, sl, row, p)
	if _, err := m.Sender.Send(ctx, msg); err != nil {
		return Invoice{}, sendProblem(ctx, p.Number, err)
	}
	masked := MaskEmail(to)
	if err := s.q.InsertInvoiceEvent(ctx, dbq.InsertInvoiceEventParams{InvoiceID: id, Kind: "emailed", Detail: "Emailed to " + masked, ActorID: uuidOrNil(actor.ID), ActorName: actor.Name}); err != nil {
		return Invoice{}, fmt.Errorf("note email: %w", err)
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionInvoiceEmailed, Entity: audit.EntityInvoice,
		EntityID: id, After: map[string]any{"name": p.Number, "to": masked}}); err != nil {
		return Invoice{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Invoice %s emailed by %s to %s", p.Number, actor.Name, masked))
	return s.Get(ctx, id)
}

// message is the email: a short plain note with the PDF attached, replies going to the seller's invoice email.
func message(from, to string, sl Seller, row dbq.FinanceInvoice, p PDF) mail.Message {
	brand := firstNonEmpty(sl.TradeName, sl.LegalName, "NORAVE")
	when := dateText(row.InvoiceDate)
	if t, err := time.Parse(time.DateOnly, when); err == nil {
		when = displayDate(t)
	}
	total := catalog.FormatRupees(row.TotalPaise)
	hello := "Hello"
	if n := strings.TrimSpace(row.BuyerName); n != "" {
		hello += " " + n
	}
	lines := []string{
		hello + ",",
		fmt.Sprintf("Your invoice %s dated %s for %s is attached.", p.Number, when, total),
	}
	if sl.Email != "" {
		lines = append(lines, "If anything on it looks wrong, reply to this email.")
	}
	lines = append(lines, "Thank you,\n"+brand)
	var b strings.Builder
	b.WriteString(`<div style="font-family:Arial,Helvetica,sans-serif;font-size:14px;line-height:1.6;color:#000">`)
	for _, l := range lines {
		b.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(l), "\n", "<br>") + "</p>")
	}
	b.WriteString("</div>")
	return mail.Message{
		From: from, To: to, ReplyTo: sl.Email, Subject: fmt.Sprintf("Your %s invoice %s", brand, p.Number),
		Text: strings.Join(lines, "\n\n"), HTML: b.String(), Attachments: []mail.Attachment{{FileName: p.FileName, Content: p.Bytes}},
	}
}

// sendProblem turns a failed send into a message the person can act on.
func sendProblem(ctx context.Context, number string, err error) error {
	slog.WarnContext(ctx, fmt.Sprintf("Invoice %s could not be emailed", number), "error", err)
	var rej *mail.RejectedError
	switch {
	case errors.As(err, &rej):
		return problem(http.StatusUnprocessableEntity, "EMAIL_REFUSED", rej.Error()+".", nil)
	case errors.Is(err, mail.ErrNotAuthorized):
		return problem(http.StatusConflict, "EMAIL_NOT_SET_UP", mail.ErrNotAuthorized.Error()+".", nil)
	case errors.Is(err, mail.ErrBusy), errors.Is(err, mail.ErrUnreachable):
		return problem(http.StatusServiceUnavailable, "EMAIL_UNAVAILABLE", err.Error()+". Nothing was sent.", nil)
	}
	return fmt.Errorf("send invoice %s: %w", number, err)
}
