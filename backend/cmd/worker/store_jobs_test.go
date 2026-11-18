package main

import (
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
