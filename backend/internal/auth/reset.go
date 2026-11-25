package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// Forgot password. Someone on the team asks for a link on the sign in page; it is emailed, works once and
// closes after 30 minutes. The answer to the request never says whether the email is on the team. The email is
// sent before the answer (Cloud Run pauses the processor once a request is answered, so a background send could
// stall), and every answer waits until resetReplyFloor has passed so its timing does not say so either.

const (
	resetLife = 30 * time.Minute
	// resetReplyFloor is the least time any forgot password answer takes. It covers the lookups and a normal
	// email send, so a known and an unknown address answer alike.
	resetReplyFloor = 3 * time.Second
	// resetSendLimit bounds the email send inside the request.
	resetSendLimit = 8 * time.Second
	// resetGap is the least time between two links to one person, and resetPerHour the most in an hour, so a
	// stranger cannot flood someone's inbox.
	resetGap     = time.Minute
	resetPerHour = 5
)

// Mailer is how sign in emails go out: the sender and the address they come from. A nil Sender means email is
// not set up, and no link can be sent.
type Mailer struct {
	Sender mail.Sender
	From   string
}

// WithMailer reads the email settings on each send, so saving them in Integrations is all it takes.
func (s *Service) WithMailer(f func(context.Context) (Mailer, error)) *Service {
	s.mailer = f
	return s
}

// ForgotPassword handles a request for a reset link. It checks the security answer, then quietly does
// nothing for an email that is not an active team member, or when the person was sent links too recently.
// Past the security check every answer takes at least resetReplyFloor.
func (s *Service) ForgotPassword(ctx context.Context, email, turnstileToken string, c Client) error {
	ok, err := s.turnstile.Verify(ctx, turnstileToken, c.IP)
	if err != nil {
		slog.WarnContext(ctx, "Turnstile check could not be made", "error", err)
		return &httpapi.Problem{Status: http.StatusServiceUnavailable, Code: "TURNSTILE_UNAVAILABLE", Message: "We could not run the security check. Please try again in a moment."}
	}
	if !ok {
		return &httpapi.Problem{Status: http.StatusBadRequest, Code: "TURNSTILE_FAILED", Message: "Please complete the check and try again."}
	}
	defer waitUntil(ctx, time.Now().Add(resetReplyFloor))
	return s.issueReset(ctx, email)
}

// waitUntil sleeps until t, or until ctx ends.
func waitUntil(ctx context.Context, t time.Time) {
	d := time.Until(t)
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

// issueReset makes and emails a link for an active team member who asked on the sign in page. It quietly does
// nothing for anyone else, or when a link went out moments ago.
func (s *Service) issueReset(ctx context.Context, email string) error {
	st, err := s.q.GetStaffByEmail(ctx, strings.TrimSpace(email))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find account: %w", err)
	}
	if st.Status != "active" || st.PasswordHash == nil || s.qaBlocked(st.Email) {
		return nil // invited people use their invite link; disabled people cannot get back in this way; a QA account is not here
	}
	link, expires, held, err := s.makeReset(ctx, st, "", "")
	if err != nil || held != "" {
		return err
	}
	// The send outlives a visitor who closes the page, but not the limit.
	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), resetSendLimit)
	defer cancel()
	_ = s.sendResetEmail(sendCtx, nil, st.FullName, st.Email, "", link, expires) // logged inside; the answer never says
	return nil
}

// SendResetFor is an owner or admin emailing a member a reset link from the Team page. Unlike the sign in page it
// says plainly what happened, since the asker already sees the team. The link goes only to the member's inbox and
// is never shown to the asker, because it sets a password without asking for 2FA.
func (s *Service) SendResetFor(ctx context.Context, byID, byName, staffID string) error {
	if strings.TrimSpace(byID) == "" {
		return errors.New("send reset: who sent it is required") // the audit and the email name the sender
	}
	st, err := s.q.GetStaffByID(ctx, staffID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && s.qaBlocked(st.Email)) {
		return &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "That team member was not found."}
	}
	if err != nil {
		return fmt.Errorf("find account: %w", err)
	}
	if p := notResettable(st); p != nil {
		return p
	}
	m, ready := s.readyMailer(ctx)
	if !ready {
		return &httpapi.Problem{Status: http.StatusConflict, Code: "EMAIL_NOT_SET_UP", Message: "Email is not set up, so no link can be sent. Add Resend or Gmail in Integrations first."}
	}
	link, expires, held, err := s.makeReset(ctx, st, byID, byName)
	if err != nil {
		return err
	}
	switch held {
	case heldRecent:
		return &httpapi.Problem{Status: http.StatusTooManyRequests, Code: "RESET_JUST_SENT", RetryAfter: resetGap,
			Message: "A reset link was made for " + st.FullName + " less than a minute ago. If it has not arrived, try again in a minute."}
	case heldHour:
		return &httpapi.Problem{Status: http.StatusTooManyRequests, Code: "RESET_LIMIT", RetryAfter: time.Hour,
			Message: st.FullName + " has been sent " + fmt.Sprint(resetPerHour) + " reset links in the last hour. Try again later."}
	case heldGone:
		if now, err := s.q.GetStaffByID(ctx, staffID); err == nil {
			if p := notResettable(now); p != nil {
				return p
			}
		}
		return &httpapi.Problem{Status: http.StatusConflict, Code: "CHANGED", Message: "This person changed a moment ago. Refresh the page and try again."}
	}
	sendCtx, cancel := context.WithTimeout(ctx, resetSendLimit)
	defer cancel()
	if err := s.sendResetEmail(sendCtx, &m, st.FullName, st.Email, byName, link, expires); err != nil {
		return &httpapi.Problem{Status: http.StatusServiceUnavailable, Code: "EMAIL_FAILED", Message: "The email could not be sent. Check email in Integrations, then try again in a minute."}
	}
	return nil
}

// SetPasswordFor is an owner or admin choosing a new password for a member directly, with no email. It closes
// the member's open reset links and signs them out everywhere in one transaction; their 2FA stays as it is.
func (s *Service) SetPasswordFor(ctx context.Context, byID, byName, staffID, password string) error {
	if strings.TrimSpace(byID) == "" {
		return errors.New("set password: who set it is required")
	}
	st, err := s.q.GetStaffByID(ctx, staffID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && s.qaBlocked(st.Email)) {
		return &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "That team member was not found."}
	}
	if err != nil {
		return fmt.Errorf("find account: %w", err)
	}
	if p := notResettable(st); p != nil {
		return p
	}
	if err := ValidatePassword(password, st.Email); err != nil {
		return validationProblem("password", err.Error())
	}
	hash, err := HashPassword(ctx, password)
	if err != nil {
		return err
	}
	now := s.now()
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		set, err := q.SetStaffPassword(ctx, dbq.SetStaffPasswordParams{ID: st.ID, PasswordHash: hash, At: now})
		if err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		if set != 1 {
			return &httpapi.Problem{Status: http.StatusConflict, Code: "CHANGED", Message: "This person changed a moment ago. Refresh the page and try again."}
		}
		if err := closeSignInDoors(ctx, q, st.ID, now); err != nil {
			return err
		}
		ended, err := q.RevokeSessionsForStaff(ctx, dbq.RevokeSessionsForStaffParams{At: now, Reason: "password set by " + byName, StaffID: st.ID})
		if err != nil {
			return fmt.Errorf("sign out everywhere: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: byID, ActorLabel: byName, Action: audit.ActionPasswordSet, Entity: audit.EntityStaffUser, EntityID: st.ID,
			After: map[string]any{"full_name": st.FullName, "sessions_ended": ended},
		})
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "Password set for a team member", "person", st.FullName, "by", byName)
	return nil
}

// notResettable is why st cannot be sent a reset link, or nil when they can.
func notResettable(st dbq.AdminStaffUser) *httpapi.Problem {
	switch {
	case st.Status == "invited" || (st.Status == "active" && st.PasswordHash == nil):
		return &httpapi.Problem{Status: http.StatusConflict, Code: "NOT_JOINED", Message: st.FullName + " has not joined yet. Send them a new invite instead."}
	case st.Status != "active":
		return &httpapi.Problem{Status: http.StatusConflict, Code: "DISABLED", Message: st.FullName + " is disabled. Enable them first."}
	}
	return nil
}

// readyMailer reads the email settings once; ready is false when no sender is set up.
func (s *Service) readyMailer(ctx context.Context) (Mailer, bool) {
	if s.mailer == nil {
		return Mailer{}, false
	}
	m, err := s.mailer(ctx)
	return m, err == nil && m.Sender != nil
}

// Why makeReset made no link.
const (
	heldRecent = "recent" // one went out under resetGap ago
	heldHour   = "hour"   // resetPerHour already in the last hour
	heldGone   = "gone"   // the person was disabled or reset meanwhile
)

// makeReset replaces st's open links with a new one and audits who asked (byID empty: the person themselves).
// The row is locked while recent links are counted, so parallel requests cannot all slip under the limits; held
// says why nothing was made ("" when a link was).
func (s *Service) makeReset(ctx context.Context, st dbq.AdminStaffUser, byID, byName string) (link string, expires time.Time, held string, err error) {
	token, err := NewToken()
	if err != nil {
		return "", time.Time{}, "", err
	}
	now := s.now()
	expires = now.Add(resetLife)
	actorID, actorLabel, action := st.ID, st.FullName, audit.ActionPasswordResetAsked
	if byID != "" {
		actorID, actorLabel, action = byID, byName, audit.ActionPasswordResetSent
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		locked, err := q.LockStaff(ctx, st.ID)
		if err != nil {
			return fmt.Errorf("lock account: %w", err)
		}
		if locked.Status != "active" || locked.PasswordHash == nil {
			held = heldGone
			return nil
		}
		recent, err := q.PasswordResetsSince(ctx, dbq.PasswordResetsSinceParams{StaffID: st.ID, Since: now.Add(-resetGap)})
		if err != nil {
			return fmt.Errorf("count reset links: %w", err)
		}
		hour, err := q.PasswordResetsSince(ctx, dbq.PasswordResetsSinceParams{StaffID: st.ID, Since: now.Add(-time.Hour)})
		if err != nil {
			return fmt.Errorf("count reset links: %w", err)
		}
		if recent > 0 {
			held = heldRecent
			return nil
		}
		if hour >= resetPerHour {
			held = heldHour
			return nil
		}
		if err := q.EndPasswordResets(ctx, dbq.EndPasswordResetsParams{At: now, StaffID: st.ID}); err != nil {
			return fmt.Errorf("close old reset links: %w", err)
		}
		if _, err := q.CreatePasswordReset(ctx, dbq.CreatePasswordResetParams{StaffID: st.ID, TokenHash: HashToken(token), ExpiresAt: expires, CreatedAt: now}); err != nil {
			return fmt.Errorf("create reset link: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actorID, ActorLabel: actorLabel, Action: action, Entity: audit.EntityStaffUser, EntityID: st.ID,
			After: map[string]any{"full_name": st.FullName, "email": MaskEmail(st.Email), "expires_at": expires.UTC().Format(time.RFC3339)},
		})
	})
	if err != nil {
		return "", time.Time{}, "", err
	}
	if held != "" {
		slog.InfoContext(ctx, "Password reset link held back", "person", st.FullName, "why", held)
		return "", time.Time{}, held, nil
	}
	link = strings.TrimRight(s.set.PublicBaseURL, "/") + "/reset/" + token
	if s.set.Dev {
		slog.InfoContext(ctx, "Password reset link for "+st.FullName, "url", link)
	}
	return link, expires, "", nil
}

// sendResetEmail emails the link; by is who sent it from the Team page, empty when the person asked. ready is the
// sender already read, or nil to read it now.
func (s *Service) sendResetEmail(ctx context.Context, ready *Mailer, name, to, by, link string, expires time.Time) error {
	m, ok := Mailer{}, ready != nil
	if ok {
		m = *ready
	} else if m, ok = s.readyMailer(ctx); !ok {
		slog.WarnContext(ctx, "Password reset email not sent, email is not set up")
		return errors.New("email not set up")
	}
	if _, err := m.Sender.Send(ctx, resetMessage(m.From, to, name, by, link, expires)); err != nil {
		slog.WarnContext(ctx, "Password reset email could not be sent", "person", name, "error", err)
		return err
	}
	slog.InfoContext(ctx, "Password reset email sent", "person", name)
	return nil
}

// resetMessage is the email in the house style.
func resetMessage(from, to, name, by, link string, expires time.Time) mail.Message {
	first := ""
	if f := strings.Fields(name); len(f) > 0 {
		first = f[0]
	}
	title := "Choose a new password."
	if first != "" {
		title = "Choose a new password, " + first + "."
	}
	closes := expires.In(istZone).Format("3:04 PM") + " IST"
	who := "Someone, hopefully you, asked to reset the password for NORAVÉ Mission Control."
	footer := "If you did not ask for this, you can ignore this email. Your password stays the same."
	if b := strings.TrimSpace(by); b != "" {
		who = b + " sent you this link to reset your password for NORAVÉ Mission Control."
		footer = "If you were not expecting this, you can ignore this email. Your password stays the same."
	}
	b := mail.Branded{
		Preheader: "Your link to choose a new password. It works once, for 30 minutes.",
		Title:     title,
		Lines: []string{
			who,
			"Open the link below to choose a new one. You will be signed out on every device, so sign in again with the new password.",
		},
		Button: "Choose a new password",
		URL:    link,
		Note:   "The link works once and closes in 30 minutes, at " + closes + ". It replaces any earlier reset link.",
		Footer: footer,
	}
	html, err := b.HTML()
	if err != nil {
		html = ""
	}
	return mail.Message{From: from, To: to, Subject: "Reset your NORAVÉ Mission Control password", Text: b.Text(), HTML: html}
}

// ResetInfo is what the reset page shows before a new password is chosen.
type ResetInfo struct {
	FullName string `json:"full_name"`
	Email    string `json:"email"`
}

func resetExpired() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusNotFound, Code: "RESET_EXPIRED",
		Message: "This link has expired, was already used, or a newer one was sent. Ask for a new one from the sign in page."}
}

func (s *Service) openReset(ctx context.Context, token string) (dbq.GetPasswordResetByHashRow, error) {
	if token == "" || len(token) > 128 {
		return dbq.GetPasswordResetByHashRow{}, resetExpired()
	}
	r, err := s.q.GetPasswordResetByHash(ctx, HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return r, resetExpired()
	}
	if err != nil {
		return r, fmt.Errorf("find reset link: %w", err)
	}
	if r.UsedAt != nil || !s.now().Before(r.ExpiresAt) || r.Status != "active" || s.qaBlocked(r.Email) {
		return r, resetExpired()
	}
	return r, nil
}

// PasswordResetInfo checks a link and says whose it is.
func (s *Service) PasswordResetInfo(ctx context.Context, token string) (ResetInfo, error) {
	r, err := s.openReset(ctx, token)
	if err != nil {
		return ResetInfo{}, err
	}
	return ResetInfo{FullName: r.FullName, Email: r.Email}, nil
}

// ResetPassword sets the new password, closes the link and every other open link, and signs the person out
// everywhere, all in one transaction.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	r, err := s.openReset(ctx, token)
	if err != nil {
		return err
	}
	if err := ValidatePassword(password, r.Email); err != nil {
		return validationProblem("password", err.Error())
	}
	hash, err := HashPassword(ctx, password)
	if err != nil {
		return err
	}
	now := s.now()
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		n, err := q.UsePasswordReset(ctx, dbq.UsePasswordResetParams{ID: r.ID, At: now})
		if err != nil {
			return fmt.Errorf("use reset link: %w", err)
		}
		if n != 1 {
			return resetExpired()
		}
		set, err := q.SetStaffPassword(ctx, dbq.SetStaffPasswordParams{ID: r.StaffID, PasswordHash: hash, At: now})
		if err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		if set != 1 {
			return resetExpired() // disabled since the link was opened
		}
		if err := closeSignInDoors(ctx, q, r.StaffID, now); err != nil {
			return err
		}
		ended, err := q.RevokeSessionsForStaff(ctx, dbq.RevokeSessionsForStaffParams{At: now, Reason: "password reset", StaffID: r.StaffID})
		if err != nil {
			return fmt.Errorf("sign out everywhere: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: r.StaffID, ActorLabel: r.FullName, Action: audit.ActionPasswordReset, Entity: audit.EntityStaffUser, EntityID: r.StaffID,
			After: map[string]any{"sessions_ended": ended},
		})
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "Password reset with an emailed link", "person", r.FullName)
	return nil
}

type forgotRequest struct {
	Email          string `json:"email" validate:"required,email,max=254"`
	TurnstileToken string `json:"turnstile_token" validate:"required,max=4096"`
}

type resetRequest struct {
	Password string `json:"password" validate:"required,max=1024"`
}

func (h *handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotRequest
	if !decode400(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.ForgotPassword(ctx, req.Email, req.TurnstileToken, ClientFrom(r)); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusAccepted, map[string]string{"status": "sent if known"})
}

func (h *handler) resetInfo(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	info, err := h.s.PasswordResetInfo(ctx, chi.URLParam(r, "token"))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, info)
}

func (h *handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetRequest
	if !decode400(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.ResetPassword(ctx, chi.URLParam(r, "token"), req.Password); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
