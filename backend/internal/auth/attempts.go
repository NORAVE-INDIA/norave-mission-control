package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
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
//   - one address allows five tries in a row on one account across passwords,
//     sign in codes, step up codes and first enrolment codes
//     (ReservePairAttempt). The fifth wrong one locks that address out of that
//     account for 15 minutes; everyone else can still sign in (opening check 2,
//     S14b: a stranger who knows the email can no longer lock the owner out).
//   - the whole account allows 20 tries in a row from any addresses
//     (ReserveAttempt), so guessing spread over many addresses still stops: the
//     twentieth wrong one locks the account everywhere for 15 minutes.
//
// The address is a keyed hash, never stored as it is: the visitor's address
// before sign in, the session once signed in (step up, password change).

// attempt is one try taken from an account's budget. Whoever takes it must
// settle it: a wrong guess stays counted (registerFailure), a right one gives
// it back or resets the count, and anything else (an error, a lost race) is
// handed back by release.
type attempt struct {
	s       *Service
	id      string
	addr    []byte
	settled bool
}

// fromAddress is the try key of a visitor's address, fromSession that of a signed in session.
func (s *Service) fromAddress(ip string) []byte { return s.tryKey("ip:" + ip) }
func (s *Service) fromSession(id string) []byte { return s.tryKey("session:" + id) }

func (s *Service) tryKey(v string) []byte {
	m := hmac.New(sha256.New, []byte(s.set.SessionSecret))
	m.Write([]byte("sign-in-try:" + v))
	return m.Sum(nil)
}

// reserveAttempt takes one try from this address on the account, then one from
// the whole account. ok is false when either is locked or out of tries: nothing
// may be checked then.
func (s *Service) reserveAttempt(ctx context.Context, staffID string, addr []byte) (a *attempt, ok bool, err error) {
	now := s.now()
	_, err = s.q.ReservePairAttempt(ctx, dbq.ReservePairAttemptParams{StaffID: staffID, AddrHash: addr, Now: now, MaxFailures: s.limits().failures})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("take a sign in try: %w", err)
	}
	_, err = s.q.ReserveAttempt(ctx, dbq.ReserveAttemptParams{ID: staffID, Now: now, MaxFailures: s.limits().account})
	if err != nil {
		// The account refused (or failed): the address's try goes back, it was never used.
		if rerr := s.q.RefundPairAttempt(context.WithoutCancel(ctx), dbq.RefundPairAttemptParams{StaffID: staffID, AddrHash: addr}); rerr != nil {
			slog.WarnContext(ctx, "could not give back a sign in try", "error", rerr)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("take a sign in try: %w", err)
	}
	return &attempt{s: s, id: staffID, addr: addr}, true, nil
}

// succeeded ends a right try inside the caller's save: the account's try goes back and this address's (or
// session's) count is cleared, so earlier typos from here never add up across successes.
func (a *attempt) succeeded(ctx context.Context, q *dbq.Queries) error {
	if err := q.RefundAttempt(ctx, a.id); err != nil {
		return fmt.Errorf("give back try: %w", err)
	}
	if err := q.ClearPair(ctx, dbq.ClearPairParams{StaffID: a.id, AddrHash: a.addr}); err != nil {
		return fmt.Errorf("clear sign in tries: %w", err)
	}
	return nil
}

// giveBack returns a right try to both counts inside the caller's save.
func (a *attempt) giveBack(ctx context.Context, q *dbq.Queries) error {
	if err := q.RefundAttempt(ctx, a.id); err != nil {
		return fmt.Errorf("give back try: %w", err)
	}
	if err := q.RefundPairAttempt(ctx, dbq.RefundPairAttemptParams{StaffID: a.id, AddrHash: a.addr}); err != nil {
		return fmt.Errorf("give back try: %w", err)
	}
	return nil
}

// release hands the try back unless it was settled. Safe on nil and to call twice.
func (a *attempt) release(ctx context.Context) {
	if a == nil || a.settled {
		return
	}
	a.settled = true
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := a.giveBack(ctx, a.s.q); err != nil {
		slog.WarnContext(ctx, "could not give back a sign in try", "error", err)
	}
}

// lockedFor is the 429 for a try that was refused: this address locked out of
// the account, or the whole account locked, whichever ends later. The lock may
// not be written yet (the last wrong guess is still being recorded), so without
// one the full lock time is quoted.
func (s *Service) lockedFor(ctx context.Context, staffID string, addr []byte) error {
	st, err := s.q.GetStaffByID(ctx, staffID)
	if err != nil {
		return fmt.Errorf("find account: %w", err)
	}
	now := s.now()
	var until time.Time
	if st.LockedUntil != nil && now.Before(*st.LockedUntil) {
		until = *st.LockedUntil
	}
	if pairUntil, err := s.pairLockedUntil(ctx, staffID, addr); err != nil {
		return err
	} else if pairUntil.After(until) {
		until = pairUntil
	}
	if !until.After(now) {
		until = now.Add(lockDuration)
	}
	return lockedProblem(until, now)
}

// pairLockedUntil is when this address's lock on the account ends, or the zero time when it is not locked.
func (s *Service) pairLockedUntil(ctx context.Context, staffID string, addr []byte) (time.Time, error) {
	pair, err := s.q.PairTries(ctx, dbq.PairTriesParams{StaffID: staffID, AddrHash: addr})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("read sign in lock: %w", err)
	}
	if pair.LockedUntil == nil || !pair.LockedUntil.After(s.now()) {
		return time.Time{}, nil
	}
	return *pair.LockedUntil, nil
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
// with reserveAttempt: it audits the failure, locks the whole account for 15
// minutes when its twenty tries are spent and this address when its five are
// (both can happen on one failure). Each lock is one statement that locks only
// when the tries are spent, so no row lock is held. It returns the lock problem
// when this failure locked anything, nil otherwise. known says whether the
// person already proved who they are (they passed the password), which decides
// how the audit row is labelled.
func (s *Service) registerFailure(ctx context.Context, st dbq.AdminStaffUser, known bool, step string, addr []byte) (*httpapi.Problem, error) {
	var locked *httpapi.Problem
	// No row lock is held across the save: each lock is one statement that locks only when the tries are spent, so
	// many wrong tries at once (guessing from many addresses) never queue behind each other.
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		now := s.now()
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
		until := now.Add(lockDuration)
		// The whole account first: guessing from many addresses locks it everywhere.
		n, err := q.LockAccountIfSpent(ctx, dbq.LockAccountIfSpentParams{ID: st.ID, LockUntil: until, Now: now, MaxFailures: s.limits().account})
		if err != nil {
			return fmt.Errorf("lock account: %w", err)
		}
		if n == 1 {
			locked = lockedProblem(until, now)
			if err := audit.Record(ctx, q, audit.Entry{
				ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionLocked, Entity: audit.EntityStaffUser, EntityID: st.ID,
				After: map[string]any{"locked_until": until.UTC().Format(time.RFC3339)},
			}); err != nil {
				return err
			}
		}
		// This address too, even when the account just locked: otherwise its spent tries would outlast the account's
		// lock with no lock of its own to run out.
		n, err = q.LockPairIfSpent(ctx, dbq.LockPairIfSpentParams{StaffID: st.ID, AddrHash: addr, LockUntil: until, Now: now, MaxFailures: s.limits().failures})
		if err != nil {
			return fmt.Errorf("lock this address out: %w", err)
		}
		if n == 1 {
			locked = lockedProblem(until, now)
			return audit.Record(ctx, q, audit.Entry{
				ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionAddressLocked, Entity: audit.EntityStaffUser, EntityID: st.ID,
				After: map[string]any{"locked_until": until.UTC().Format(time.RFC3339), "step": step},
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return locked, nil
}
