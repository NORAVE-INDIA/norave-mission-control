package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Guessing budgets. Both are taken atomically in the database before a
// password or code is checked, so parallel requests cannot check more guesses
// than the limit allows:
//
//   - a challenge allows five tries (ConsumeChallengeAttempt),
//   - an account allows five tries in a row across passwords, sign in codes,
//     step up codes and first enrolment codes (ReserveAttempt). The fifth
//     wrong one locks it for 15 minutes.

// attempt is one try taken from an account's budget. Whoever takes it must
// settle it: a wrong guess stays counted (registerFailure), a right one gives
// it back or resets the count, and anything else (an error, a lost race) is
// handed back by release.
type attempt struct {
	s       *Service
	id      string
	settled bool
}

// reserveAttempt takes one try from the account. ok is false when the account
// is locked or all five tries are taken: nothing may be checked then.
func (s *Service) reserveAttempt(ctx context.Context, staffID string) (a *attempt, ok bool, err error) {
	_, err = s.q.ReserveAttempt(ctx, dbq.ReserveAttemptParams{ID: staffID, Now: s.now(), MaxFailures: s.limits().failures})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("take a sign in try: %w", err)
	}
	return &attempt{s: s, id: staffID}, true, nil
}

// release hands the try back unless it was settled. Safe on nil and to call twice.
func (a *attempt) release(ctx context.Context) {
	if a == nil || a.settled {
		return
	}
	a.settled = true
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := a.s.q.RefundAttempt(ctx, a.id); err != nil {
		slog.WarnContext(ctx, "could not give back a sign in try", "error", err)
	}
}

// lockedFor is the 429 for an account that refused a try. The lock may not be
// written yet (the fifth wrong guess is still being recorded), so without one
// the full lock time is quoted.
func (s *Service) lockedFor(ctx context.Context, staffID string) error {
	st, err := s.q.GetStaffByID(ctx, staffID)
	if err != nil {
		return fmt.Errorf("find account: %w", err)
	}
	now := s.now()
	until := now.Add(lockDuration)
	if st.LockedUntil != nil && now.Before(*st.LockedUntil) {
		until = *st.LockedUntil
	}
	return lockedProblem(until, now)
}

// consumeChallengeAttempt takes one of the challenge's five tries and returns
// how many have now been taken. A challenge that is used, expired or out of
// tries is CHALLENGE_EXPIRED.
func (s *Service) consumeChallengeAttempt(ctx context.Context, challengeID string) (int32, error) {
	n, err := s.q.ConsumeChallengeAttempt(ctx, dbq.ConsumeChallengeAttemptParams{ID: challengeID, Now: s.now(), MaxAttempts: maxChallengeTries})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, challengeExpired()
	}
	if err != nil {
		return 0, fmt.Errorf("count code try: %w", err)
	}
	return n, nil
}

// registerFailure records a wrong password or code whose try was already taken
// with reserveAttempt: it audits the failure and, when all five tries are
// spent, locks the account for 15 minutes. The decision is made under a lock
// on the person's row. It returns the lock problem when this failure locked
// the account, nil otherwise. known says whether the person already proved who
// they are (they passed the password), which decides how the audit row is labelled.
func (s *Service) registerFailure(ctx context.Context, st dbq.AdminStaffUser, known bool, step string) (*httpapi.Problem, error) {
	var locked *httpapi.Problem
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		now := s.now()
		cur, err := q.LockStaff(ctx, st.ID)
		if err != nil {
			return fmt.Errorf("count failed sign in: %w", err)
		}
		entry := audit.Entry{
			ActorLabel: audit.UnknownVisitor, Action: audit.ActionSignInFailed, Entity: audit.EntitySession,
			After: map[string]any{"email": MaskEmail(st.Email), "step": step},
		}
		if known {
			entry.ActorID, entry.ActorLabel = st.ID, st.FullName
		}
		if err := audit.Record(ctx, q, entry); err != nil {
			return err
		}
		if cur.FailedLogins < s.limits().failures {
			return nil
		}
		until := now.Add(lockDuration)
		if err := q.LockAccount(ctx, dbq.LockAccountParams{ID: st.ID, LockUntil: until}); err != nil {
			return fmt.Errorf("lock account: %w", err)
		}
		locked = lockedProblem(until, now)
		return audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionLocked, Entity: audit.EntityStaffUser, EntityID: st.ID,
			After: map[string]any{"locked_until": until.UTC().Format(time.RFC3339)},
		})
	})
	if err != nil {
		return nil, err
	}
	return locked, nil
}
