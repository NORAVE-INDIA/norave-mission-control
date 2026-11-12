package integrations

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// fakeDB answers every row lookup with "not saved", or with the next queued error.
// Like a real pool, it fails a lookup whose context is already cancelled.
type fakeDB struct{ errs []error }

type fakeRow struct{ err error }

func (r fakeRow) Scan(...any) error { return r.err }

func (f *fakeDB) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	if err := ctx.Err(); err != nil {
		return fakeRow{err: err}
	}
	if len(f.errs) > 0 {
		err := f.errs[0]
		f.errs = f.errs[1:]
		return fakeRow{err: err}
	}
	return fakeRow{err: pgx.ErrNoRows}
}

func (f *fakeDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (f *fakeDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("not used")
}

var testMaster = make([]byte, 32)

// One person closing the tab mid sign in cancels their request. That must not
// fail the shared read and lock everyone else out for the failure window.
func TestTurnstileReadIgnoresACancelledRequest(t *testing.T) {
	s := NewTurnstileSecrets(&fakeDB{}, testMaster, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Secret(ctx); err != nil {
		t.Fatalf("a cancelled request must still read the shared keys, got %v", err)
	}
}

// A passing database error refuses that one sign in, but is not remembered:
// the next sign in reads again at once.
func TestTurnstileTransientErrorIsNotRemembered(t *testing.T) {
	db := &fakeDB{errs: []error{errors.New("connection reset")}}
	s := NewTurnstileSecrets(db, testMaster, func() time.Time { return time.Unix(1_800_000_000, 0) })
	if _, err := s.Secret(context.Background()); !errors.Is(err, ErrKeysUnreadable) {
		t.Fatalf("a database error must fail closed for that request, got %v", err)
	}
	if _, err := s.Secret(context.Background()); err != nil {
		t.Fatalf("the next sign in must read again, not reuse the failure, got %v", err)
	}
}
