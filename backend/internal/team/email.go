package team

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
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

// tooSoon refuses a new link while the last emailed one is under a minute old, so a double click or a quick
// repeat cannot cancel the link that was just sent and fill the inbox with copies. Without email there is nothing
// to protect, so a new link is always allowed.
func (s *Service) tooSoon(ctx context.Context, staffID, name string) error {
	if s.mailer == nil {
		return nil
	}
	secs, err := s.q.InviteEmailWaitSeconds(ctx, staffID)
	if err != nil {
		return fmt.Errorf("last invite email: %w", err)
	}
	if secs <= 0 {
		return nil
	}
	wait := time.Duration(secs * float64(time.Second))
	if strings.TrimSpace(name) == "" {
		name = "them"
	}
	return &httpapi.Problem{Status: http.StatusTooManyRequests, Code: "INVITE_JUST_SENT", RetryAfter: wait,
		Message: "A link was emailed to " + name + " less than a minute ago. Check their inbox, or wait a minute before sending another."}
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

// inviteMessage is the email in the house style: who invited them, the link, and when it stops working.
func inviteMessage(from, to, name, by string, link InviteLink) mail.Message {
	first := firstWord(name)
	title := "You are invited."
	if first != "" {
		title = "You are invited, " + first + "."
	}
	who := "You have been invited"
	if b := strings.TrimSpace(by); b != "" {
		who = b + " has invited you"
	}
	closes := link.ExpiresAt.In(istZone).Format("2 Jan 2006 at 3:04 PM") + " IST"
	b := mail.Branded{
		Preheader: "Choose your password and step inside. The link works once.",
		Title:     title,
		Lines: []string{
			who + " into NORAVÉ Mission Control, the quiet room where the house is run.",
			"Choose your password to finish setting up your account.",
		},
		Button: "Set up my account",
		URL:    link.URL,
		Note:   "The link works once and closes on " + closes + ". It replaces any earlier invitation, so use this email.",
		Footer: "If you were not expecting this invitation, you can ignore this email.",
	}
	html, err := b.HTML()
	if err != nil {
		html = ""
	}
	subject := "Your invitation to NORAVÉ Mission Control"
	if first != "" {
		subject = first + ", your invitation to NORAVÉ Mission Control"
	}
	return mail.Message{From: from, To: to, Subject: subject, Text: b.Text(), HTML: html}
}

func firstWord(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

// WithPasswordReset sets how a reset link is emailed (auth.Service.SendResetFor) and how a password is set
// directly (auth.Service.SetPasswordFor), so the Team page can do both.
func (s *Service) WithPasswordReset(send func(ctx context.Context, byID, byName, staffID string) error, set func(ctx context.Context, byID, byName, staffID, password string) error) *Service {
	s.reset, s.setPassword = send, set
	return s
}

// SetMemberPassword sets a member's password directly, with the same who may rules as a reset link.
func (s *Service) SetMemberPassword(ctx context.Context, actor Actor, id, password string) error {
	if s.setPassword == nil {
		return &httpapi.Problem{Status: http.StatusServiceUnavailable, Code: "RESET_UNAVAILABLE", Message: "Passwords cannot be set right now."}
	}
	st, err := s.q.GetStaffByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound()
	}
	if err != nil {
		return fmt.Errorf("find member: %w", err)
	}
	if err := checkReset(actor, Target{ID: st.ID, Role: st.Role, Status: st.Status}); err != nil {
		return err
	}
	return s.setPassword(ctx, actor.ID, actor.Name, id, password)
}

// SendPasswordReset emails a member a link to choose a new password. Owners and admins may send one, only an
// owner to an owner, and never to themselves (their own password changes on the Account page).
func (s *Service) SendPasswordReset(ctx context.Context, actor Actor, id string) error {
	if s.reset == nil {
		return &httpapi.Problem{Status: http.StatusServiceUnavailable, Code: "RESET_UNAVAILABLE", Message: "Password reset links cannot be sent right now."}
	}
	st, err := s.q.GetStaffByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound()
	}
	if err != nil {
		return fmt.Errorf("find member: %w", err)
	}
	if err := checkReset(actor, Target{ID: st.ID, Role: st.Role, Status: st.Status}); err != nil {
		return err
	}
	return s.reset(ctx, actor.ID, actor.Name, id)
}

// checkReset is who may send whom a reset link; whether the person can use one is checked where it is made.
func checkReset(actor Actor, t Target) error {
	if t.ID == actor.ID {
		return forbidden("Change your own password on your Account page.")
	}
	if t.Role == auth.RoleOwner && !actor.isOwner() {
		return forbidden("Only an owner can send an owner a password reset.")
	}
	return nil
}
