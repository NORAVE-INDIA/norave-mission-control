package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Both ticks of an hour make the same notice key (one notice), and the next hour a new one.
func TestStoreHourlyEventOncePerHour(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	first := storeHourlyEvent(at("2026-11-18T09:00:05Z"))
	second := storeHourlyEvent(at("2026-11-18T09:30:05Z"))
	next := storeHourlyEvent(at("2026-11-18T10:00:05Z"))
	if first.DedupeKey != second.DedupeKey {
		t.Fatalf("two ticks of one hour: %q and %q, want the same key", first.DedupeKey, second.DedupeKey)
	}
	if next.DedupeKey == first.DedupeKey {
		t.Fatal("the next hour reused the key, so it would never be sent")
	}
	if first.Name != "store.hourly" || first.Entity != "store" || len(first.Tags) != 1 {
		t.Fatalf("unexpected notice %+v", first)
	}
	if _, ok := jobs["store_hourly"]; !ok {
		t.Fatal("store_hourly is not a registered job, so the tick cannot run it")
	}
}

// The job calls the store again while it says more is due, stops when it says no more, and fails on a refusal.
func TestRunStoreMessages(t *testing.T) {
	answers := []string{`{"sent":3,"skipped":1,"more":true}`, `{"sent":2,"more":true}`, `{"sent":0,"more":false,"held":"daily_share"}`}
	calls := 0
	post := func(_ context.Context, path string, body []byte) (int, []byte, error) {
		if path != "/internal/v1/messages/run" || string(body) != "{}" {
			t.Fatalf("called %s with %s", path, body)
		}
		calls++
		return 200, []byte(answers[calls-1]), nil
	}
	if err := runStoreMessages(context.Background(), post); !errors.Is(err, errHeld) || calls != 3 {
		t.Fatalf("calls %d, %v", calls, err)
	}
	refused := func(context.Context, string, []byte) (int, []byte, error) { return 401, nil, nil }
	if err := runStoreMessages(context.Background(), refused); err == nil {
		t.Fatal("a refused call was taken as done")
	}
	// Time up mid call: not a failure, the rest goes next tick.
	ctx, cancel := context.WithCancel(context.Background())
	slow := func(context.Context, string, []byte) (int, []byte, error) { cancel(); return 0, nil, context.Canceled }
	if err := runStoreMessages(ctx, slow); err != nil {
		t.Fatalf("time up gave %v", err)
	}
	// More due but nothing moved (another run holds it): one call, not three minutes of them.
	calls = 0
	stuck := func(context.Context, string, []byte) (int, []byte, error) {
		calls++
		return 200, []byte(`{"sent":0,"skipped":0,"more":true}`), nil
	}
	if err := runStoreMessages(context.Background(), stuck); err != nil || calls != 1 {
		t.Fatalf("no progress: calls %d, %v", calls, err)
	}
	// Held for the day's share: recorded as done with its reason, for the campaign news.
	share := func(context.Context, string, []byte) (int, []byte, error) {
		return 200, []byte(`{"sent":2,"skipped":0,"more":false,"held":"daily_share"}`), nil
	}
	err := runStoreMessages(context.Background(), share)
	if !errors.Is(err, errHeld) {
		t.Fatalf("held for the share gave %v", err)
	}
	if outcome, reason := outcomeOf(err); outcome != "done" || reason != "held: daily_share" {
		t.Fatalf("held run recorded as %q %q", outcome, reason)
	}
	quietHours := func(context.Context, string, []byte) (int, []byte, error) {
		return 200, []byte(`{"sent":0,"skipped":0,"more":false,"held":"quiet_hours"}`), nil
	}
	if err := runStoreMessages(context.Background(), quietHours); err != nil {
		t.Fatalf("quiet hours gave %v", err)
	}
	if _, ok := jobs["store_messages"]; !ok {
		t.Fatal("store_messages is not a registered job, so the tick cannot run it")
	}
}
