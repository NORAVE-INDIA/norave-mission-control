package auth

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// A signed in person changes their own password in Account settings. The current password proves it is
// them (wrong ones count toward the lockout like a sign in), the new one follows the same rules as every
// password, and every other device is signed out so a stolen session cannot outlive the old password.

const reasonPasswordChanged = "password changed"

// closeSignInDoors ends a person's open reset links and half finished sign ins, so neither can be used
// once their password changes or is cleared. It runs inside the caller's transaction.
func closeSignInDoors(ctx context.Context, q *dbq.Queries, staffID string, now time.Time) error {
	if err := q.EndPasswordResets(ctx, dbq.EndPasswordResetsParams{At: now, StaffID: staffID}); err != nil {
		return fmt.Errorf("close reset links: %w", err)
	}
	if err := q.EndChallenges(ctx, dbq.EndChallengesParams{At: now, StaffID: staffID, Purpose: purposeLogin}); err != nil {
		return fmt.Errorf("close half finished sign ins: %w", err)
	}
	return nil
}

// CloseSignInDoors is closeSignInDoors for other packages, such as a disable or a break glass reset.
func CloseSignInDoors(ctx context.Context, q *dbq.Queries, staffID string, now time.Time) error {
	return closeSignInDoors(ctx, q, staffID, now)
}

// ChangePassword swaps the password after the current one checks out. It keeps this session and returns
// how many other sessions it ended.
func (s *Service) ChangePassword(ctx context.Context, p *Principal, current, next string) (int64, error) {
	st, err := s.q.GetStaffByID(ctx, p.StaffID)
	if err != nil {
		return 0, fmt.Errorf("find account: %w", err)
	}
	if err := ValidatePassword(next, st.Email); err != nil {
		return 0, validationProblem("new_password", err.Error())
	}
	att, ok, err := s.reserveAttempt(ctx, st.ID, s.fromSession(p.SessionID))
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, s.lockedFor(ctx, st.ID, s.fromSession(p.SessionID))
	}
	defer att.release(ctx)
	good := false
	if current != "" && st.PasswordHash != nil {
		if good, err = VerifyPassword(ctx, current, *st.PasswordHash); err != nil {
			return 0, err
		}
	}
	if !good {
		att.settled = true
		locked, err := s.registerFailure(ctx, st, true, "change password", s.fromSession(p.SessionID))
		if err != nil {
			return 0, err
		}
		if locked != nil {
			return 0, locked
		}
		return 0, &httpapi.Problem{Status: http.StatusUnauthorized, Code: "INVALID_PASSWORD", Message: "Your current password is not right."}
	}
	if current == next {
		return 0, validationProblem("new_password", "Choose a password you have not been using.")
	}
	hash, err := HashPassword(ctx, next)
	if err != nil {
		return 0, err
	}
	now := s.now()
	var ended int64
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// SetStaffPassword also clears the failure count, which gives back the try taken above.
		set, err := q.SetStaffPassword(ctx, dbq.SetStaffPasswordParams{ID: st.ID, PasswordHash: hash, At: now})
		if err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		if set != 1 {
			return &httpapi.Problem{Status: http.StatusForbidden, Code: "NOT_ACTIVE", Message: "This account can no longer sign in."}
		}
		if err := closeSignInDoors(ctx, q, st.ID, now); err != nil {
			return err
		}
		// The session's own count goes too: its try was taken above and the change succeeded.
		if err := q.ClearPair(ctx, dbq.ClearPairParams{StaffID: st.ID, AddrHash: s.fromSession(p.SessionID)}); err != nil {
			return fmt.Errorf("clear sign in tries: %w", err)
		}
		n, err := q.RevokeOtherSessions(ctx, dbq.RevokeOtherSessionsParams{StaffID: st.ID, KeepID: p.SessionID, At: now, Reason: reasonPasswordChanged})
		if err != nil {
			return fmt.Errorf("sign out other devices: %w", err)
		}
		ended = n
		return audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionPasswordChanged, Entity: audit.EntityStaffUser, EntityID: st.ID,
			After: map[string]any{"sessions_ended": n},
		})
	})
	if err != nil {
		return 0, err
	}
	att.settled = true
	slog.InfoContext(ctx, "Password changed from Account settings", "person", st.FullName, "sessions_ended", ended)
	return ended, nil
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required,max=1024"`
	NewPassword     string `json:"new_password" validate:"required,max=1024"`
}

type changePasswordResponse struct {
	SessionsEnded int64 `json:"sessions_ended"`
}

func (h *handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	if !decode400(w, r, &req) {
		return
	}
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	n, err := h.s.ChangePassword(ctx, p, req.CurrentPassword, req.NewPassword)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, changePasswordResponse{SessionsEnded: n})
}
