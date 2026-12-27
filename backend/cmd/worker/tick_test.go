package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRunTick(t *testing.T) {
	var ran []string
	job := func(name string, err error) func(context.Context) error {
		return func(context.Context) error { ran = append(ran, name); return err }
	}
	registry := map[string]func(context.Context) error{
		"ok":        job("ok", nil),
		"broken":    job("broken", errors.New("storage down")),
		"not_ready": job("not_ready", fmt.Errorf("media storage: %w", errNotSetUp)),
		"later":     job("later", nil),
		"panics":    func(context.Context) error { ran = append(ran, "panics"); panic("boom") },
	}
	recorded := map[string]string{}
	rec := func(name string, _ time.Time, _ time.Duration, err error) {
		outcome, _ := outcomeOf(err)
		recorded[name] = outcome
	}
	never := func(time.Time) bool { return false }
	entries := []tickEntry{
		{"broken", everyTick}, {"ok", everyTick}, {"not_ready", everyTick}, {"later", never}, {"missing", everyTick}, {"panics", everyTick},
	}
	err := runTick(context.Background(), time.Now(), entries, registry, rec)
	if got := strings.Join(ran, ","); got != "broken,ok,not_ready,panics" {
		t.Fatalf("ran %q: a failing job must not stop the rest, and jobs not due must not run", got)
	}
	if err == nil || !strings.Contains(err.Error(), "broken") || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("want the broken and unknown jobs named in the error, got %v", err)
	}
	if strings.Contains(err.Error(), "not_ready") {
		t.Fatalf("a job that is not set up yet is skipped, not a failure: %v", err)
	}
	// Each run is recorded (13a1); a panic is a failure, never done; a job not due or unknown is not recorded.
	want := map[string]string{"broken": "failed", "ok": "done", "not_ready": "skipped", "panics": "failed"}
	if fmt.Sprint(recorded) != fmt.Sprint(want) {
		t.Fatalf("recorded %v, want %v", recorded, want)
	}
	if !strings.Contains(err.Error(), "panics") {
		t.Fatalf("a panicking job must fail the tick: %v", err)
	}

	ran = nil
	if err := runTick(context.Background(), time.Now(), []tickEntry{{"ok", everyTick}, {"not_ready", everyTick}}, registry, rec); err != nil {
		t.Fatalf("a clean tick must succeed, got %v", err)
	}
}

func TestTickIsRegisteredAndCoversMediaCleanup(t *testing.T) {
	if _, ok := jobs["tick"]; !ok {
		t.Fatal("the tick job must be runnable as: worker tick")
	}
	for _, e := range tickJobs {
		if _, ok := jobs[e.name]; !ok {
			t.Fatalf("tick lists %q, which is not a job", e.name)
		}
	}
	if tickJobs[0].name != "media_cleanup" {
		t.Fatal("media_cleanup must run on every tick")
	}
}

// A recorded reason is scrubbed of secrets and cut to 300 letters, so a job's error cannot leak a key into System.
func TestOutcomeOf(t *testing.T) {
	if o, r := outcomeOf(nil); o != "done" || r != "" {
		t.Fatalf("nil: %q %q", o, r)
	}
	_, r := outcomeOf(errors.New("dial postgres://mc_api:hunter2@db.example/x " + strings.Repeat("é", 400)))
	if strings.Contains(r, "hunter2") {
		t.Fatalf("the password reached the reason: %q", r)
	}
	if n := len([]rune(r)); n > reasonMax {
		t.Fatalf("reason is %d letters, want at most %d", n, reasonMax)
	}
}

// The tick runs every tick and daily job of system.Jobs in its order, never the backup's own check.
func TestTickFollowsTheSharedList(t *testing.T) {
	names := []string{}
	for _, e := range tickJobs {
		names = append(names, e.name)
	}
	for _, n := range []string{"recurring_costs", "job_runs_purge", "razorpay_settlements"} {
		if !slices.Contains(names, n) {
			t.Errorf("tick misses %s", n)
		}
	}
	if slices.Contains(names, "orphan_check") {
		t.Error("orphan_check runs with the backup, not the tick")
	}
	if !slices.Equal(names[len(names)-2:], []string{"razorpay_settlements", "media_lighten"}) {
		t.Error("razorpay_settlements then media_lighten must stay last, so a slow Razorpay or large photos hold up nothing else")
	}
	if _, ok := jobs["orphan_check"]; !ok {
		t.Error("orphan_check must stay runnable on its own")
	}
}
