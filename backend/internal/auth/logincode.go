package auth

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Each person may turn their login code off in Account settings (owner decision 2026-11-13). Off: the
// password alone signs them in and confirms sensitive actions. On again: they scan a new authenticator,
// prove it with its first code and get new backup codes.
//
// Both ways need a fresh confirmation first (RequireStepUp on the routes): a fresh code while the code is on,
// the password while it is off. So a session left open on a laptop cannot swap in someone else's authenticator
// or switch the code off. Either change ends the person's other sessions.

// reasonLoginCodeChanged is why the other sessions end when the login code is switched or replaced.
const reasonLoginCodeChanged = "login code changed"

func wrongPassword() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusUnauthorized, Code: "INVALID_CODE", Message: "That password is not right."}
}

// TurnLoginCodeOff switches the login code off after the password confirms it is them. Wrong passwords
// count toward the account lockout like any other.
func (s *Service) TurnLoginCodeOff(ctx context.Context, p *Principal, password string) error {
	st, err := s.q.GetStaffByID(ctx, p.StaffID)
	if err != nil {
		return fmt.Errorf("find account: %w", err)
	}
	if !st.TwoFactorOn {
		return nil // already off
	}
	att, ok, err := s.reserveAttempt(ctx, st.ID)
	if err != nil {
		return err
	}
	if !ok {
		return s.lockedFor(ctx, st.ID)
	}
	defer att.release(ctx)
	good := false
	if password != "" && st.PasswordHash != nil {
		if good, err = VerifyPassword(ctx, password, *st.PasswordHash); err != nil {
			return err
		}
	}
	if !good {
		att.settled = true
		locked, err := s.registerFailure(ctx, st, true, "turn off login code")
		if err != nil {
			return err
		}
		if locked != nil {
			return locked
		}
		return wrongPassword()
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.RefundAttempt(ctx, st.ID); err != nil {
			return fmt.Errorf("give back try: %w", err)
		}
		if _, err := q.TurnLoginCodeOff(ctx, st.ID); err != nil {
			return fmt.Errorf("turn login code off: %w", err)
		}
		if _, err := q.RevokeOtherSessions(ctx, dbq.RevokeOtherSessionsParams{StaffID: st.ID, KeepID: p.SessionID, At: s.now(), Reason: reasonLoginCodeChanged}); err != nil {
			return fmt.Errorf("end other sessions: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionLoginCodeOff, Entity: audit.EntityStaffUser, EntityID: st.ID,
			Before: map[string]any{"login_code": true}, After: map[string]any{"login_code": false},
		})
	})
	if err != nil {
		return err
	}
	att.settled = true
	slog.InfoContext(ctx, "Login code turned off", "person", st.FullName)
	return nil
}

// LoginCodeSetup starts turning the login code back on: a new authenticator secret waits in a 15 minute
// challenge until the first code from it proves the app works. MFAToken goes in the challenge cookie.
func (s *Service) LoginCodeSetup(ctx context.Context, p *Principal) (EnrolStart, error) {
	enrol, err := NewTOTPEnrolment(p.Email)
	if err != nil {
		return EnrolStart{}, err
	}
	enc, nonce, err := Seal(s.set.TOTPKey, []byte(enrol.Secret), p.StaffID)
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
		if err := q.EndChallenges(ctx, dbq.EndChallengesParams{At: now, StaffID: p.StaffID, Purpose: purposeSetup}); err != nil {
			return fmt.Errorf("close old challenges: %w", err)
		}
		_, err := q.CreateChallenge(ctx, dbq.CreateChallengeParams{
			StaffID: p.StaffID, Purpose: purposeSetup, TokenHash: HashToken(mfa),
			PendingSecretEnc: enc, PendingNonce: nonce, ExpiresAt: now.Add(enrolChallengeTTL),
		})
		if err != nil {
			return fmt.Errorf("create setup challenge: %w", err)
		}
		return nil
	})
	if err != nil {
		return EnrolStart{}, err
	}
	return EnrolStart{OTPAuthURL: enrol.URL, QRPNG: enrol.QRDataURL, Secret: enrol.Secret, MFAToken: mfa}, nil
}

// TurnLoginCodeOn checks the first code from the newly scanned app. When it is right the new secret
// replaces the old one, the code is on again, the backup codes are replaced (returned once) and every other
// session of the person ends, all in one transaction. It does not count as a fresh confirmation: that needs
// a code from the step up dialog, like any other sensitive action.
func (s *Service) TurnLoginCodeOn(ctx context.Context, p *Principal, mfaToken, code string) ([]string, error) {
	ch, err := s.openChallenge(ctx, mfaToken, purposeSetup)
	if err != nil {
		return nil, err
	}
	if ch.StaffID != p.StaffID || ch.PendingSecretEnc == nil || ch.PendingNonce == nil {
		return nil, challengeExpired()
	}
	st, err := s.q.GetStaffByID(ctx, p.StaffID)
	if err != nil {
		return nil, fmt.Errorf("find account: %w", err)
	}
	tries, err := s.consumeChallengeAttempt(ctx, ch.ID)
	if err != nil {
		return nil, err
	}
	att, ok, err := s.reserveAttempt(ctx, st.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, s.lockedFor(ctx, st.ID)
	}
	defer att.release(ctx)
	secret, err := Open(s.set.TOTPKey, ch.PendingSecretEnc, ch.PendingNonce, st.ID)
	if err != nil {
		return nil, fmt.Errorf("open pending 2fa secret for %s: %w", st.ID, err)
	}
	now := s.now()
	step, ok := MatchTOTP(string(secret), code, now)
	if !ok {
		att.settled = true
		return nil, s.enrolCodeFailed(ctx, ch.ID, tries, st)
	}
	codes, err := NewRecoveryCodes()
	if err != nil {
		return nil, err
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if n, err := q.UseChallenge(ctx, dbq.UseChallengeParams{ID: ch.ID, At: now}); err != nil {
			return fmt.Errorf("finish challenge: %w", err)
		} else if n != 1 {
			return challengeExpired()
		}
		n, err := q.TurnLoginCodeOn(ctx, dbq.TurnLoginCodeOnParams{
			ID: st.ID, TotpSecretEnc: ch.PendingSecretEnc, TotpNonce: ch.PendingNonce, At: now, Step: step,
		})
		if err != nil {
			return fmt.Errorf("turn login code on: %w", err)
		}
		if n != 1 {
			return challengeExpired()
		}
		if err := q.RefundAttempt(ctx, st.ID); err != nil {
			return fmt.Errorf("give back try: %w", err)
		}
		if err := q.DeleteRecoveryCodes(ctx, st.ID); err != nil {
			return fmt.Errorf("clear recovery codes: %w", err)
		}
		for _, rc := range codes {
			if err := q.InsertRecoveryCode(ctx, dbq.InsertRecoveryCodeParams{StaffID: st.ID, CodeHash: HashRecoveryCode(rc)}); err != nil {
				return fmt.Errorf("store recovery code: %w", err)
			}
		}
		if _, err := q.RevokeOtherSessions(ctx, dbq.RevokeOtherSessionsParams{StaffID: st.ID, KeepID: p.SessionID, At: now, Reason: reasonLoginCodeChanged}); err != nil {
			return fmt.Errorf("end other sessions: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionLoginCodeOn, Entity: audit.EntityStaffUser, EntityID: st.ID,
			Before: map[string]any{"login_code": st.TwoFactorOn}, After: map[string]any{"login_code": true},
		})
	})
	if err != nil {
		return nil, err
	}
	att.settled = true
	slog.InfoContext(ctx, "Login code turned on with a new authenticator", "person", st.FullName)
	return codes, nil
}

type loginCodeOffRequest struct {
	Password string `json:"password" validate:"required,max=200"`
}

func (h *handler) loginCodeOff(w http.ResponseWriter, r *http.Request) {
	var req loginCodeOffRequest
	if !decode400(w, r, &req) {
		return
	}
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.TurnLoginCodeOff(ctx, p, req.Password); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) loginCodeSetup(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	start, err := h.s.LoginCodeSetup(ctx, p)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	SetMFACookie(w, start.MFAToken)
	httpapi.JSON(w, http.StatusOK, start)
}

func (h *handler) loginCodeOn(w http.ResponseWriter, r *http.Request) {
	var req enrolCodeRequest
	if !decode400(w, r, &req) {
		return
	}
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	codes, err := h.s.TurnLoginCodeOn(ctx, p, mfaToken(r), req.Code)
	if err != nil {
		failChallenge(w, r, err)
		return
	}
	ClearMFACookie(w)
	httpapi.JSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}
