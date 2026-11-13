package team

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// Mailer is how invite links are emailed: the sender and the address they come from. A nil Sender means email is
// not set up yet, and the link is only shown to copy.
type Mailer struct {
	Sender mail.Sender
	From   string
}

// WithMailer reads the email settings on each invite, so saving the Resend key in Integrations is all it takes.
func (s *Service) WithMailer(f func(context.Context) (Mailer, error)) *Service {
	s.mailer = f
	return s
}

// The note shown beside the link when it could not be emailed.
const (
	noteNotSetUp = "Email is not set up yet, so send this link to them yourself. Add the Resend key in Integrations to email invites."
	noteFailed   = "The email could not be sent, so send this link to them yourself."
)

var istZone = time.FixedZone("IST", 5*3600+30*60)

// emailInvite sends the link to the person. It never undoes the invite: when email is not set up or the send
// fails, the link comes back with a note saying so and can still be copied.
func (s *Service) emailInvite(ctx context.Context, actor Actor, staffID, name, email string, link InviteLink) InviteLink {
	if s.mailer == nil {
		link.EmailNote = noteNotSetUp
		return link
	}
	m, err := s.mailer(ctx)
	if err != nil || m.Sender == nil {
		if err != nil {
			slog.WarnContext(ctx, "Email settings could not be read for an invite", "error", err)
		}
		link.EmailNote = noteNotSetUp
		return link
	}
	if _, err := m.Sender.Send(ctx, inviteMessage(m.From, email, name, actor.Name, link)); err != nil {
		slog.WarnContext(ctx, "Invite could not be emailed", "person", name, "error", err)
		link.EmailNote = noteFailed
		var rej *mail.RejectedError
		if errors.As(err, &rej) {
			link.EmailNote = rej.Error() + ". Send this link to them yourself."
		}
		return link
	}
	link.Emailed = true
	slog.InfoContext(ctx, "Invite emailed", "person", name, "by", actor.Name)
	if err := audit.Record(ctx, s.q, audit.Entry{
		ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionInviteEmailed, Entity: audit.EntityStaffUser, EntityID: staffID,
		After: map[string]any{"full_name": name, "email": auth.MaskEmail(email)},
	}); err != nil {
		slog.WarnContext(ctx, "Invite email could not be added to the audit log", "error", err)
	}
	return link
}

// inviteMessage is the email: who added them, the link, and when it stops working.
func inviteMessage(from, to, name, by string, link InviteLink) mail.Message {
	hello := "Hello"
	if n := strings.TrimSpace(name); n != "" {
		hello += " " + n
	}
	who := "You have"
	if b := strings.TrimSpace(by); b != "" {
		who = b + " has"
	}
	expires := link.ExpiresAt.In(istZone).Format("2 Jan 2006 at 3:04 PM") + " IST"
	lines := []string{
		hello + ",",
		who + " added you to NORAVE Mission Control.",
		"Open the link below to choose your password and finish setting up your account. It works once and stops working on " + expires + ".",
	}
	outro := []string{"If you were not expecting this, you can ignore this email.", "NORAVE"}

	var b strings.Builder
	b.WriteString(`<div style="font-family:Arial,Helvetica,sans-serif;font-size:14px;line-height:1.6;color:#000">`)
	for _, l := range lines {
		b.WriteString("<p>" + html.EscapeString(l) + "</p>")
	}
	u := html.EscapeString(link.URL)
	b.WriteString(`<p><a href="` + u + `" style="display:inline-block;padding:10px 18px;background:#000;color:#fff;text-decoration:none">Set up my account</a></p>`)
	b.WriteString(`<p style="color:#7a7a7a;font-size:12px">Or copy this link into your browser: ` + u + `</p>`)
	for _, l := range outro {
		b.WriteString("<p>" + html.EscapeString(l) + "</p>")
	}
	b.WriteString("</div>")

	text := strings.Join(append(append(lines, link.URL), outro...), "\n\n")
	return mail.Message{From: from, To: to, Subject: fmt.Sprintf("Your invite to NORAVE Mission Control, %s", firstWord(name)), Text: text, HTML: b.String()}
}

func firstWord(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return "welcome"
}
