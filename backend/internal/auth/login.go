package auth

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
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

const (
	loginChallengeTTL = 5 * time.Minute
	maxChallengeTries = 5
	purposeLogin      = "login"
	purposeEnrol      = "enrol"
	purposeSetup      = "setup" // a new authenticator scanned in Account settings
)

// LoginInput is the sign in form.
type LoginInput struct {
	Email          string
	Password       string
	TurnstileToken string
}

// LoginStart is the passed password step: the challenge token for the cookie, and whether the
// person's login code is on (off means the sign in finishes without one).
type LoginStart struct {
	Token  string
	CodeOn bool
}

// Login checks the Turnstile answer, the account and the password. On success
// it opens a five minute challenge and returns its raw token for the cookie.
// A wrong email, a wrong password, an invited and a disabled account are never
// told apart: every one is INVALID_CREDENTIALS.
func (s *Service) Login(ctx context.Context, in LoginInput, c Client) (LoginStart, error) {
	ok, err := s.turnstile.Verify(ctx, in.TurnstileToken, c.IP)
	if err != nil {
		slog.WarnContext(ctx, "Turnstile check could not be made", "error", err)
		return LoginStart{}, &httpapi.Problem{Status: http.StatusServiceUnavailable, Code: "TURNSTILE_UNAVAILABLE", Message: "We could not run the security check. Please try again in a moment."}
	}
	if !ok {
		return LoginStart{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "TURNSTILE_FAILED", Message: "Please complete the check and try again."}
	}

	email := strings.TrimSpace(in.Email)
	st, err := s.q.GetStaffByEmail(ctx, email)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return LoginStart{}, fmt.Errorf("find account: %w", err)
	}
	now := s.now()

	// Every path runs one full password check, real or dummy, so neither the
	// answer nor the time says whether an email has an account.
	// An account that skipped the authenticator when joining has no authenticator date
	// and its login code is off, so the password alone makes it usable.
	// A QA account outside a development run counts as an email nobody has.
	usable := found && !s.qaBlocked(st.Email) && st.Status == "active" && st.PasswordHash != nil && (st.TotpEnabledAt != nil || !st.TwoFactorOn)
	if !usable {
		if err := DummyVerify(ctx, in.Password); err != nil {
			return LoginStart{}, err
		}
		if err := s.recordUnknownFailure(ctx, email); err != nil {
			return LoginStart{}, err
		}
		return LoginStart{}, invalidCredentials()
	}
	att, ok, err := s.reserveAttempt(ctx, st.ID, s.fromAddress(c.IP))
	if err != nil {
		return LoginStart{}, err
	}
	defer att.release(ctx)
	good, err := VerifyPassword(ctx, in.Password, *st.PasswordHash)
	if err != nil {
		return LoginStart{}, err
	}
	switch {
	case !ok:
		// Locked, or all five tries taken. Only someone who knows the password
		// is told so; a wrong one looks like any other wrong password and is
		// not counted again.
		if good {
			return LoginStart{}, s.lockedFor(ctx, st.ID, s.fromAddress(c.IP))
		}
		return LoginStart{}, invalidCredentials()
	case !good:
		att.settled = true
		// Even the failure that locks the account answers like any wrong
		// password; the lock shows to someone who then has the right one.
		if _, err := s.registerFailure(ctx, st, false, "password", s.fromAddress(c.IP)); err != nil {
			return LoginStart{}, err
		}
		return LoginStart{}, invalidCredentials()
	}

	token, err := NewToken()
	if err != nil {
		return LoginStart{}, err
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// The password was right, so its try goes back. The second step has its own.
		if err := att.giveBack(ctx, q); err != nil {
			return err
		}
		if err := q.EndChallenges(ctx, dbq.EndChallengesParams{At: now, StaffID: st.ID, Purpose: purposeLogin}); err != nil {
			return fmt.Errorf("close old challenges: %w", err)
		}
		_, err := q.CreateChallenge(ctx, dbq.CreateChallengeParams{
			StaffID: st.ID, Purpose: purposeLogin, TokenHash: HashToken(token), ExpiresAt: now.Add(loginChallengeTTL),
		})
		if err != nil {
			return fmt.Errorf("create challenge: %w", err)
		}
		return nil
	})
	if err != nil {
		return LoginStart{}, err
	}
	att.settled = true
	return LoginStart{Token: token, CodeOn: st.TwoFactorOn}, nil
}

// openChallenge finds a live challenge of the given purpose for a raw token.
func (s *Service) openChallenge(ctx context.Context, token, purpose string) (dbq.AdminMfaChallenge, error) {
	if token == "" || len(token) > 128 {
		return dbq.AdminMfaChallenge{}, challengeExpired()
	}
	ch, err := s.q.GetChallengeByHash(ctx, HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return dbq.AdminMfaChallenge{}, challengeExpired()
	}
	if err != nil {
		return dbq.AdminMfaChallenge{}, fmt.Errorf("find challenge: %w", err)
	}
	if ch.Purpose != purpose || ch.UsedAt != nil || !s.now().Before(ch.ExpiresAt) || ch.Attempts >= maxChallengeTries {
		return dbq.AdminMfaChallenge{}, challengeExpired()
	}
	return ch, nil
}

// CompleteLogin checks the second factor for an open login challenge and, when
// it is right, opens the session. Five wrong codes end the challenge and five
// failures in a row lock the account. Both budgets are taken before the code is
// checked, so parallel guesses cannot get past them.
func (s *Service) CompleteLogin(ctx context.Context, challengeToken string, in SecondFactor, c Client) (SessionResult, error) {
	ch, err := s.openChallenge(ctx, challengeToken, purposeLogin)
	if err != nil {
		return SessionResult{}, err
	}
	st, err := s.q.GetStaffByID(ctx, ch.StaffID)
	if err != nil {
		return SessionResult{}, fmt.Errorf("find account: %w", err)
	}
	if st.Status != "active" || s.qaBlocked(st.Email) {
		return SessionResult{}, challengeExpired()
	}
	tries, err := s.consumeChallengeAttempt(ctx, ch.ID)
	if err != nil {
		return SessionResult{}, err
	}
	att, ok, err := s.reserveAttempt(ctx, st.ID, s.fromAddress(c.IP))
	if err != nil {
		return SessionResult{}, err
	}
	if !ok {
		return SessionResult{}, s.lockedFor(ctx, st.ID, s.fromAddress(c.IP))
	}
	defer att.release(ctx)

	now := s.now()
	var result SessionResult
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// With the login code off, the password step that opened this challenge was the whole sign in.
		ok := !st.TwoFactorOn
		if !ok {
			var err error
			if ok, err = s.checkSecondFactor(ctx, q, st, in); err != nil {
				return err
			}
		}
		if !ok {
			return errWrongCode
		}
		n, err := q.UseChallenge(ctx, dbq.UseChallengeParams{ID: ch.ID, At: now})
		if err != nil {
			return fmt.Errorf("finish challenge: %w", err)
		}
		if n != 1 {
			return challengeExpired()
		}
		if err := q.RecordSuccessfulLogin(ctx, dbq.RecordSuccessfulLoginParams{ID: st.ID, At: now}); err != nil {
			return fmt.Errorf("record sign in: %w", err)
		}
		if err := q.ClearPair(ctx, dbq.ClearPairParams{StaffID: st.ID, AddrHash: s.fromAddress(c.IP)}); err != nil {
			return fmt.Errorf("clear sign in tries: %w", err)
		}
		result, err = s.newSession(ctx, q, st, c)
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionSignedIn, Entity: audit.EntitySession,
			EntityID: result.ID, After: map[string]any{"method": s.signInMethod(st, in)},
		})
	})
	if errors.Is(err, errWrongCode) {
		att.settled = true
		return SessionResult{}, s.secondFactorFailed(ctx, ch.ID, tries, st, s.fromAddress(c.IP))
	}
	if err == nil {
		att.settled = true // the sign in reset the count
	}
	return result, err
}

func methodOf(in SecondFactor) string {
	if strings.TrimSpace(in.RecoveryCode) != "" {
		return "recovery code"
	}
	if in.Password != "" {
		return "password, login code off"
	}
	return "authenticator code"
}

// secondFactorFailed records a wrong code: its try on the challenge is already
// taken (tries is how many are now used), and it counts toward the account's
// lockout. It says which problem to show.
func (s *Service) secondFactorFailed(ctx context.Context, challengeID string, tries int32, st dbq.AdminStaffUser, addr []byte) error {
	ended := tries >= maxChallengeTries
	if ended {
		if _, err := s.q.UseChallenge(ctx, dbq.UseChallengeParams{ID: challengeID, At: s.now()}); err != nil {
			return fmt.Errorf("end challenge: %w", err)
		}
	}
	locked, err := s.registerFailure(ctx, st, true, "2fa", addr)
	if err != nil {
		return err
	}
	switch {
	case locked != nil:
		return locked
	case ended:
		return challengeExpired()
	}
	return invalidCode()
}

// signInMethod names how the second step was passed, for the audit log.
func (s *Service) signInMethod(st dbq.AdminStaffUser, in SecondFactor) string {
	if !st.TwoFactorOn {
		return "password only, login code off"
	}
	if s.set.DevSkip2FA {
		return "development, no code"
	}
	return methodOf(in)
}
