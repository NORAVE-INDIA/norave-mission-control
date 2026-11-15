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

// issueReset makes and emails a link for an active team member. The person's row is locked while the
// recent links are counted, so parallel requests cannot all slip under the limits.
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
	token, err := NewToken()
	if err != nil {
		return err
	}
	now := s.now()
	expires := now.Add(resetLife)
	held := false
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		locked, err := q.LockStaff(ctx, st.ID)
		if err != nil {
			return fmt.Errorf("lock account: %w", err)
		}
		if locked.Status != "active" || locked.PasswordHash == nil {
			held = true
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
		if recent > 0 || hour >= resetPerHour {
			held = true
			return nil
		}
		if err := q.EndPasswordResets(ctx, dbq.EndPasswordResetsParams{At: now, StaffID: st.ID}); err != nil {
			return fmt.Errorf("close old reset links: %w", err)
		}
		if _, err := q.CreatePasswordReset(ctx, dbq.CreatePasswordResetParams{StaffID: st.ID, TokenHash: HashToken(token), ExpiresAt: expires, CreatedAt: now}); err != nil {
			return fmt.Errorf("create reset link: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionPasswordResetAsked, Entity: audit.EntityStaffUser, EntityID: st.ID,
			After: map[string]any{"email": MaskEmail(st.Email), "expires_at": expires.UTC().Format(time.RFC3339)},
		})
	})
	if err != nil {
		return err
	}
	if held {
		slog.InfoContext(ctx, "Password reset link held back, one was sent moments ago", "person", st.FullName)
		return nil
	}
	link := strings.TrimRight(s.set.PublicBaseURL, "/") + "/reset/" + token
	if s.set.Dev {
		slog.InfoContext(ctx, "Password reset link for "+st.FullName, "url", link)
	}
	// The send outlives a visitor who closes the page, but not the limit.
	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), resetSendLimit)
	defer cancel()
	s.sendResetEmail(sendCtx, st.FullName, st.Email, link, expires)
	return nil
}

func (s *Service) sendResetEmail(ctx context.Context, name, to, link string, expires time.Time) {
	if s.mailer == nil {
		slog.WarnContext(ctx, "Password reset email not sent, email is not set up")
		return
	}
	m, err := s.mailer(ctx)
	if err != nil || m.Sender == nil {
		slog.WarnContext(ctx, "Password reset email not sent, email is not set up", "error", err)
		return
	}
	if _, err := m.Sender.Send(ctx, resetMessage(m.From, to, name, link, expires)); err != nil {
		slog.WarnContext(ctx, "Password reset email could not be sent", "person", name, "error", err)
		return
	}
	slog.InfoContext(ctx, "Password reset email sent", "person", name)
}

// resetMessage is the email in the house style.
func resetMessage(from, to, name, link string, expires time.Time) mail.Message {
	first := ""
	if f := strings.Fields(name); len(f) > 0 {
		first = f[0]
	}
	title := "Choose a new password."
	if first != "" {
		title = "Choose a new password, " + first + "."
	}
	closes := expires.In(istZone).Format("3:04 PM") + " IST"
	b := mail.Branded{
		Preheader: "Your link to choose a new password. It works once, for 30 minutes.",
		Title:     title,
		Lines: []string{
			"Someone, hopefully you, asked to reset the password for NORAVE Mission Control.",
			"Open the link below to choose a new one. You will be signed out on every device, so sign in again with the new password.",
		},
		Button: "Choose a new password",
		URL:    link,
		Note:   "The link works once and closes in 30 minutes, at " + closes + ". It replaces any earlier reset link.",
		Footer: "If you did not ask for this, you can ignore this email. Your password stays the same.",
	}
	html, err := b.HTML()
	if err != nil {
		html = ""
	}
	return mail.Message{From: from, To: to, Subject: "Reset your NORAVE Mission Control password", Text: b.Text(), HTML: html}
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
