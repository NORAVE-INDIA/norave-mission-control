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
}

func (c *countingDB) Ping(context.Context) error { c.calls++; return c.err }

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
