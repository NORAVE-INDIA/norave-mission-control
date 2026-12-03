package auth

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

const (
	reasonSignedOut = "signed out"
	reasonAccount   = "signed out from the account page"
	reasonOthers    = "signed out everywhere else"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Logout ends the person's current session.
func (s *Service) Logout(ctx context.Context, p *Principal) error {
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.RevokeSession(ctx, dbq.RevokeSessionParams{ID: p.SessionID, StaffID: p.StaffID, At: s.now(), Reason: reasonSignedOut}); err != nil {
			return fmt.Errorf("end session: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionSignedOut, Entity: audit.EntitySession, EntityID: p.SessionID,
		})
	})
}

// SessionItem is one of the person's active sessions.
type SessionItem struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	IP         string    `json:"ip"`
	UserAgent  string    `json:"user_agent"`
	Current    bool      `json:"current"`
}

// ListSessions returns the person's own active sessions, most recent first.
func (s *Service) ListSessions(ctx context.Context, p *Principal) ([]SessionItem, error) {
	now := s.now()
	rows, err := s.q.ListActiveSessions(ctx, dbq.ListActiveSessionsParams{StaffID: p.StaffID, Now: now, IdleCutoff: now.Add(-SessionIdleTimeout)})
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	items := make([]SessionItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, SessionItem{
			ID: r.ID, CreatedAt: second(r.CreatedAt), LastSeenAt: second(r.LastSeenAt), IP: r.Ip, UserAgent: r.UserAgent,
			Current: r.ID == p.SessionID,
		})
	}
	return items, nil
}

// RevokeSession ends one of the person's own sessions. It reports false when
// the id is not one of theirs, so nobody can tell whether it exists.
func (s *Service) RevokeSession(ctx context.Context, p *Principal, id string) (bool, error) {
	if !uuidPattern.MatchString(id) {
		return false, nil
	}
	found := false
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		n, err := q.RevokeSession(ctx, dbq.RevokeSessionParams{ID: id, StaffID: p.StaffID, At: s.now(), Reason: reasonAccount})
		if err != nil {
			return fmt.Errorf("end session: %w", err)
		}
		if n == 0 {
			return nil
		}
		found = true
		return audit.Record(ctx, q, audit.Entry{
			ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionSessionRevoked, Entity: audit.EntitySession, EntityID: id,
			After: map[string]any{"reason": reasonAccount},
		})
	})
	return found, err
}

// RevokeOthers ends every session of the person except the current one.
func (s *Service) RevokeOthers(ctx context.Context, p *Principal) (int64, error) {
	var count int64
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		n, err := q.RevokeOtherSessions(ctx, dbq.RevokeOtherSessionsParams{StaffID: p.StaffID, KeepID: p.SessionID, At: s.now(), Reason: reasonOthers})
		if err != nil {
			return fmt.Errorf("end other sessions: %w", err)
		}
		count = n
		if n == 0 {
			return nil
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionSessionRevoked, Entity: audit.EntitySession,
			After: map[string]any{"reason": reasonOthers, "count": n},
		})
	})
	return count, err
}

// StepUp checks a fresh code for the signed in person and opens the five
// minute window for sensitive actions. Wrong codes count toward the lockout,
// and the try is taken before the code is checked, so parallel guesses cannot
// get past five.
func (s *Service) StepUp(ctx context.Context, p *Principal, in SecondFactor) (time.Time, error) {
	st, err := s.q.GetStaffByID(ctx, p.StaffID)
	if err != nil {
		return time.Time{}, fmt.Errorf("find account: %w", err)
	}
	att, ok, err := s.reserveAttempt(ctx, st.ID, s.fromSession(p.SessionID))
	if err != nil {
		return time.Time{}, err
	}
	if !ok {
		return time.Time{}, s.lockedFor(ctx, st.ID, s.fromSession(p.SessionID))
	}
	defer att.release(ctx)
	now := s.now()
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		ok, err := s.checkSecondFactor(ctx, q, st, in)
		if err != nil {
			return err
		}
		if !ok {
			return errWrongCode
		}
		if err := att.succeeded(ctx, q); err != nil {
			return err
		}
		if err := q.SetSessionStepUp(ctx, dbq.SetSessionStepUpParams{ID: p.SessionID, At: now}); err != nil {
			return fmt.Errorf("open step up: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionStepUp, Entity: audit.EntitySession, EntityID: p.SessionID,
			After: map[string]any{"method": methodOf(in)},
		})
	})
	if errors.Is(err, errWrongCode) {
		att.settled = true
		locked, ferr := s.registerFailure(ctx, st, true, "step up", s.fromSession(p.SessionID))
		if ferr != nil {
			return time.Time{}, ferr
		}
		if locked != nil {
			return time.Time{}, locked
		}
		if !st.TwoFactorOn {
			return time.Time{}, wrongPassword()
		}
		return time.Time{}, invalidCode()
	}
	if err != nil {
		return time.Time{}, err
	}
	att.settled = true
	return now.Add(StepUpWindow), nil
}

// RenewRecoveryCodes replaces the person's recovery codes with ten new ones.
// The old ones, used or not, stop working. The caller has already demanded step up.
func (s *Service) RenewRecoveryCodes(ctx context.Context, p *Principal) ([]string, error) {
	codes, err := NewRecoveryCodes()
	if err != nil {
		return nil, err
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteRecoveryCodes(ctx, p.StaffID); err != nil {
			return fmt.Errorf("clear recovery codes: %w", err)
		}
		for _, c := range codes {
			if err := q.InsertRecoveryCode(ctx, dbq.InsertRecoveryCodeParams{StaffID: p.StaffID, CodeHash: HashRecoveryCode(c)}); err != nil {
				return fmt.Errorf("store recovery code: %w", err)
			}
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionCodesRenewed, Entity: audit.EntityStaffUser, EntityID: p.StaffID,
			After: map[string]any{"codes_issued": len(codes)},
		})
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// IsUUID reports whether s is shaped like a UUID, so a path parameter can be
// refused as not found before it reaches Postgres.
func IsUUID(s string) bool { return uuidPattern.MatchString(s) }
