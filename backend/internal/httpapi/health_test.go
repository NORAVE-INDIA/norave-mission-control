package httpapi

import (
	"context"
	"errors"
	"testing"
	"time"
)

type countingDB struct {
	calls int
	err   error
	sawOK bool // the context was still live while the database was asked
}

func (c *countingDB) Ping(ctx context.Context) error {
	c.calls++
	c.sawOK = ctx.Err() == nil
	return c.err
}

// /ready is open to anyone, so a flood of calls reaches the database at most once every readyTTL.
func TestReadyCacheChecksTheDatabaseOncePerWindow(t *testing.T) {
	clock := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	c := &readyCache{now: func() time.Time { return clock }}
	db := &countingDB{}
	for range 50 {
		if err := c.check(context.Background(), db); err != nil {
			t.Fatal(err)
		}
	}
	if db.calls != 1 {
		t.Fatalf("50 calls in one window pinged %d times, want 1", db.calls)
	}
	db.err = errors.New("down")
	clock = clock.Add(readyTTL)
	if err := c.check(context.Background(), db); err == nil || db.calls != 2 {
		t.Fatalf("after the window the database is asked again: err %v, calls %d", err, db.calls)
	}
	clock = clock.Add(time.Second)
	if err := c.check(context.Background(), db); err == nil || db.calls != 2 {
		t.Fatalf("a failure is kept for the window too: err %v, calls %d", err, db.calls)
	}
}

// A caller that hangs up mid check never leaves its cancellation behind as "unreachable" for everyone else.
func TestReadyCacheIgnoresTheCallersCancellation(t *testing.T) {
	c := &readyCache{}
	db := &countingDB{}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	_ = c.check(gone, db) // may answer the caller's own cancellation, or the finished check
	if err := c.check(context.Background(), db); err != nil {
		t.Fatalf("a healthy database answered %v after another caller hung up", err)
	}
	if db.calls != 1 || !db.sawOK {
		t.Fatalf("the check ran on the caller's cancelled context: calls %d, live %v", db.calls, db.sawOK)
	}
}
