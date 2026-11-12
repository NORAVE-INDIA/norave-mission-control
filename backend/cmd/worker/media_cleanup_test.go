package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

type fakeStale struct {
	ids    []string
	marked []string
}

func (f *fakeStale) ListStalePendingMedia(context.Context, dbq.ListStalePendingMediaParams) ([]string, error) {
	return f.ids, nil
}

func (f *fakeStale) MarkMediaFailed(_ context.Context, a dbq.MarkMediaFailedParams) error {
	f.marked = append(f.marked, a.ID)
	return nil
}

type fakeDeleter struct{ fail string }

func (f fakeDeleter) Delete(_ context.Context, _, key string) error {
	if key == f.fail {
		return errors.New("storage down")
	}
	return nil
}

func TestMediaCleanup(t *testing.T) {
	q := &fakeStale{ids: []string{"a", "b"}}
	if err := mediaCleanup(context.Background(), q, fakeDeleter{}, "private", time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(q.marked) != 2 {
		t.Fatalf("marked %v", q.marked)
	}
	// A file that cannot be removed fails the run and stays pending for the next one.
	q = &fakeStale{ids: []string{"a", "b"}}
	if err := mediaCleanup(context.Background(), q, fakeDeleter{fail: "quarantine/b"}, "private", time.Now()); err == nil {
		t.Fatal("a file left behind must fail the run")
	}
	if len(q.marked) != 1 || q.marked[0] != "a" {
		t.Fatalf("only a should be ended, got %v", q.marked)
	}
	// Nothing to do is a clean run.
	if err := mediaCleanup(context.Background(), &fakeStale{}, fakeDeleter{}, "private", time.Now()); err != nil {
		t.Fatal(err)
	}
}
