package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// enrolChallengeTTL is how long a person has to scan the QR code and enter the first code.
const enrolChallengeTTL = 15 * time.Minute

// InviteInfo is what the invite page shows before a password is chosen.
type InviteInfo struct {
	FullName string `json:"full_name"`
	Email    string `json:"email"`
}

func inviteNotFound() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusNotFound, Code: "INVITE_NOT_FOUND", Message: "This invite link is not valid. Please ask an owner for a new one."}
}

func inviteExpired() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusGone, Code: "INVITE_EXPIRED", Message: "This invite link has expired. Please ask an owner for a new one."}
}

// loadInvite finds a usable invite by its raw token. Unknown, used, revoked
// and no longer invited are all INVITE_NOT_FOUND, a lapsed one is INVITE_EXPIRED.
func (s *Service) loadInvite(ctx context.Context, token string) (dbq.GetInviteByHashRow, error) {
	if token == "" || len(token) > 128 {
		return dbq.GetInviteByHashRow{}, inviteNotFound()
	}
	inv, err := s.q.GetInviteByHash(ctx, HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return dbq.GetInviteByHashRow{}, inviteNotFound()
	}
	if err != nil {
		return dbq.GetInviteByHashRow{}, fmt.Errorf("find invite: %w", err)
	}
	switch {
	case s.qaBlocked(inv.Email):
		return dbq.GetInviteByHashRow{}, inviteNotFound() // a QA invite outside a development run is a bad link
	case inv.StaffStatus == "disabled":
		return dbq.GetInviteByHashRow{}, inviteNotFound()
	case inv.UsedAt != nil || inv.StaffStatus == "active":
		return dbq.GetInviteByHashRow{}, &httpapi.Problem{Status: http.StatusNotFound, Code: "INVITE_USED",
			Message: "This invite was already used to set up the account. Sign in instead."}
	case inv.RevokedAt != nil:
		return dbq.GetInviteByHashRow{}, &httpapi.Problem{Status: http.StatusNotFound, Code: "INVITE_REPLACED",
			Message: "A newer invitation was sent, so this link no longer works. Open the most recent email from NORAVÉ."}
	case inv.StaffStatus != "invited":
		return dbq.GetInviteByHashRow{}, inviteNotFound()
	}
	if !s.now().Before(inv.ExpiresAt) {
		return dbq.GetInviteByHashRow{}, inviteExpired()
	}
	return inv, nil
}

// InviteInfo says who an invite is for.
func (s *Service) InviteInfo(ctx context.Context, token string) (InviteInfo, error) {
	inv, err := s.loadInvite(ctx, token)
	if err != nil {
		return InviteInfo{}, err
	}
	return InviteInfo{FullName: inv.FullName, Email: inv.Email}, nil
}

// EnrolStart is what the invite page needs to set up an authenticator app.
// MFAToken goes in the challenge cookie and never in the body.
type EnrolStart struct {
	OTPAuthURL string `json:"otpauth_url"`
	QRPNG      string `json:"qr_png"`
	Secret     string `json:"secret"`
	MFAToken   string `json:"-"`
}

// AcceptInvite checks the chosen password and starts enrolment. The password
// hash and the new 2FA secret wait in a 15 minute challenge and reach the
// person's row only when the first code proves the authenticator works.
func (s *Service) AcceptInvite(ctx context.Context, token, password string) (EnrolStart, error) {
	inv, err := s.loadInvite(ctx, token)
	if err != nil {
		return EnrolStart{}, err
	}
	if err := ValidatePassword(password, inv.Email); err != nil {
		return EnrolStart{}, validationProblem("password", err.Error())
	}
	hash, err := HashPassword(ctx, password)
	if err != nil {
		return EnrolStart{}, err
	}
	enrol, err := NewTOTPEnrolment(inv.Email)
	if err != nil {
		return EnrolStart{}, err
	}
	enc, nonce, err := Seal(s.set.TOTPKey, []byte(enrol.Secret), inv.StaffID)
	if err != nil {
		return EnrolStart{}, err
	}
	mfa, err := NewToken()
	if err != nil {
		return EnrolStart{}, err
	}
	now := s.now()
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.EndChallenges(ctx, dbq.EndChallengesParams{At: now, StaffID: inv.StaffID, Purpose: purposeEnrol}); err != nil {
			return fmt.Errorf("close old challenges: %w", err)
		}
		_, err := q.CreateChallenge(ctx, dbq.CreateChallengeParams{
			StaffID: inv.StaffID, Purpose: purposeEnrol, TokenHash: HashToken(mfa),
			PendingSecretEnc: enc, PendingNonce: nonce, PendingPasswordHash: &hash,
			ExpiresAt: now.Add(enrolChallengeTTL),
		})
		if err != nil {
			return fmt.Errorf("create enrolment challenge: %w", err)
		}
		return nil
	})
	if err != nil {
		return EnrolStart{}, err
	}
	return EnrolStart{OTPAuthURL: enrol.URL, QRPNG: enrol.QRDataURL, Secret: enrol.Secret, MFAToken: mfa}, nil
}

// EnrolResult is the finished enrolment: the recovery codes, shown once, and
// the new session.
type EnrolResult struct {
	RecoveryCodes []string
	Session       SessionResult
}

// FinishEnrolment checks the first authenticator code. When it is right it
// writes the password and the 2FA secret, activates the person, creates the
// recovery codes and signs them in, all in one transaction.
func (s *Service) FinishEnrolment(ctx context.Context, token, mfaToken, code string, c Client) (EnrolResult, error) {
	inv, err := s.loadInvite(ctx, token)
	if err != nil {
		return EnrolResult{}, err
	}
	ch, err := s.openChallenge(ctx, mfaToken, purposeEnrol)
	if err != nil {
		return EnrolResult{}, err
	}
	if ch.StaffID != inv.StaffID || ch.PendingSecretEnc == nil || ch.PendingNonce == nil || ch.PendingPasswordHash == nil {
		return EnrolResult{}, challengeExpired()
	}
	st, err := s.q.GetStaffByID(ctx, inv.StaffID)
	if err != nil {
		return EnrolResult{}, fmt.Errorf("find account: %w", err)
	}
	tries, err := s.consumeChallengeAttempt(ctx, ch.ID)
	if err != nil {
		return EnrolResult{}, err
	}
	att, ok, err := s.reserveAttempt(ctx, st.ID, s.fromAddress(c.IP))
	if err != nil {
		return EnrolResult{}, err
	}
	if !ok {
		return EnrolResult{}, s.lockedFor(ctx, st.ID, s.fromAddress(c.IP))
	}
	defer att.release(ctx)
	secret, err := Open(s.set.TOTPKey, ch.PendingSecretEnc, ch.PendingNonce, st.ID)
	if err != nil {
		return EnrolResult{}, fmt.Errorf("open pending 2fa secret for %s: %w", st.ID, err)
	}
	now := s.now()
	step, ok := MatchTOTP(string(secret), code, now)
	if !ok {
		att.settled = true
		return EnrolResult{}, s.enrolCodeFailed(ctx, ch.ID, tries, st, s.fromAddress(c.IP))
	}
	codes, err := NewRecoveryCodes()
	if err != nil {
		return EnrolResult{}, err
	}

	var result EnrolResult
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if n, err := q.UseChallenge(ctx, dbq.UseChallengeParams{ID: ch.ID, At: now}); err != nil {
			return fmt.Errorf("finish challenge: %w", err)
		} else if n != 1 {
			return challengeExpired()
		}
		if n, err := q.UseInvite(ctx, dbq.UseInviteParams{ID: inv.ID, At: now}); err != nil {
			return fmt.Errorf("use invite: %w", err)
		} else if n != 1 {
			return inviteNotFound()
		}
		n, err := q.ActivateStaff(ctx, dbq.ActivateStaffParams{
			ID: st.ID, PasswordHash: *ch.PendingPasswordHash, TotpSecretEnc: ch.PendingSecretEnc, TotpNonce: ch.PendingNonce,
			At: now, Step: step,
		})
		if err != nil {
			return fmt.Errorf("activate account: %w", err)
		}
		if n != 1 {
			return inviteNotFound()
		}
		// A finished enrolment is a full sign in: this address's count is gone (opening check 2, S14b).
		if err := q.ClearPair(ctx, dbq.ClearPairParams{StaffID: st.ID, AddrHash: s.fromAddress(c.IP)}); err != nil {
			return fmt.Errorf("clear sign in tries: %w", err)
		}
		if err := q.DeleteRecoveryCodes(ctx, st.ID); err != nil {
			return fmt.Errorf("clear recovery codes: %w", err)
		}
		for _, rc := range codes {
			if err := q.InsertRecoveryCode(ctx, dbq.InsertRecoveryCodeParams{StaffID: st.ID, CodeHash: HashRecoveryCode(rc)}); err != nil {
				return fmt.Errorf("store recovery code: %w", err)
			}
		}
		sess, err := s.newSession(ctx, q, st, c)
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionEnrolled, Entity: audit.EntityStaffUser, EntityID: st.ID,
			After: map[string]any{"two_factor": true, "role": st.Role},
		}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionSignedIn, Entity: audit.EntitySession,
			EntityID: sess.ID, After: map[string]any{"method": "first sign in"},
		}); err != nil {
			return err
		}
		result = EnrolResult{RecoveryCodes: codes, Session: sess}
		return nil
	})
	if err == nil {
		att.settled = true // activating the account reset the count
	}
	return result, err
}

// SkipEnrolmentCode finishes joining without an authenticator, once the person
// has confirmed it on the invite page. The password chosen a moment ago (still
// waiting in the enrolment challenge from this browser) becomes the whole sign
// in, the account is activated with the login code off, and they are signed in.
// The audit log shows both the finished setup and the code being off, and the
// code can be turned on later in Account settings like for anyone else.
func (s *Service) SkipEnrolmentCode(ctx context.Context, token, mfaToken string, c Client) (SessionResult, error) {
	inv, err := s.loadInvite(ctx, token)
	if err != nil {
		return SessionResult{}, err
	}
	ch, err := s.openChallenge(ctx, mfaToken, purposeEnrol)
	if err != nil {
		return SessionResult{}, err
	}
	if ch.StaffID != inv.StaffID || ch.PendingPasswordHash == nil {
		return SessionResult{}, challengeExpired()
	}
	st, err := s.q.GetStaffByID(ctx, inv.StaffID)
	if err != nil {
		return SessionResult{}, fmt.Errorf("find account: %w", err)
	}
	// Wrong first codes count toward the lockout, and skipping must not be a way around it: neither the account's
	// lock nor this address's.
	pairUntil, err := s.pairLockedUntil(ctx, st.ID, s.fromAddress(c.IP))
	if err != nil {
		return SessionResult{}, err
	}
	if (st.LockedUntil != nil && s.now().Before(*st.LockedUntil)) || !pairUntil.IsZero() {
		return SessionResult{}, s.lockedFor(ctx, st.ID, s.fromAddress(c.IP))
	}
	now := s.now()
	var sess SessionResult
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if n, err := q.UseChallenge(ctx, dbq.UseChallengeParams{ID: ch.ID, At: now}); err != nil {
			return fmt.Errorf("finish challenge: %w", err)
		} else if n != 1 {
			return challengeExpired()
		}
		if n, err := q.UseInvite(ctx, dbq.UseInviteParams{ID: inv.ID, At: now}); err != nil {
			return fmt.Errorf("use invite: %w", err)
		} else if n != 1 {
			return inviteNotFound()
		}
		n, err := q.ActivateStaffWithoutCode(ctx, dbq.ActivateStaffWithoutCodeParams{ID: st.ID, PasswordHash: *ch.PendingPasswordHash, At: now})
		if err != nil {
			return fmt.Errorf("activate account: %w", err)
		}
		if n != 1 {
			return inviteNotFound()
		}
		// A finished enrolment is a full sign in: this address's count is gone (opening check 2, S14b).
		if err := q.ClearPair(ctx, dbq.ClearPairParams{StaffID: st.ID, AddrHash: s.fromAddress(c.IP)}); err != nil {
			return fmt.Errorf("clear sign in tries: %w", err)
		}
		if err := q.DeleteRecoveryCodes(ctx, st.ID); err != nil {
			return fmt.Errorf("clear recovery codes: %w", err)
		}
		st.TwoFactorOn = false
		sess, err = s.newSession(ctx, q, st, c)
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionEnrolled, Entity: audit.EntityStaffUser, EntityID: st.ID,
			After: map[string]any{"two_factor": false, "role": st.Role},
		}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionLoginCodeOff, Entity: audit.EntityStaffUser, EntityID: st.ID,
			Before: map[string]any{"login_code": true}, After: map[string]any{"login_code": false, "when": "joining"},
		}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionSignedIn, Entity: audit.EntitySession,
			EntityID: sess.ID, After: map[string]any{"method": "first sign in, login code skipped"},
		})
	})
	return sess, err
}

// enrolCodeFailed records a wrong first code. Its try on the challenge is
// already taken (tries is how many are used) and five end the challenge. It
// also counts toward the account's lockout.
func (s *Service) enrolCodeFailed(ctx context.Context, challengeID string, tries int32, st dbq.AdminStaffUser, addr []byte) error {
	ended := tries >= maxChallengeTries
	if ended {
		if _, err := s.q.UseChallenge(ctx, dbq.UseChallengeParams{ID: challengeID, At: s.now()}); err != nil {
			return fmt.Errorf("end challenge: %w", err)
		}
	}
	locked, err := s.registerFailure(ctx, st, false, "enrol", addr)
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
