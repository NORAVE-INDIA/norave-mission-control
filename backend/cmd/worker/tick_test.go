package main

import (
	"context"
	"errors"
	"fmt"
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
	}
	never := func(time.Time) bool { return false }
	entries := []tickEntry{
		{"broken", everyTick}, {"ok", everyTick}, {"not_ready", everyTick}, {"later", never}, {"missing", everyTick},
	}
	err := runTick(context.Background(), time.Now(), entries, registry)
	if got := strings.Join(ran, ","); got != "broken,ok,not_ready" {
		t.Fatalf("ran %q: a failing job must not stop the rest, and jobs not due must not run", got)
	}
	if err == nil || !strings.Contains(err.Error(), "broken") || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("want the broken and unknown jobs named in the error, got %v", err)
	}
	if strings.Contains(err.Error(), "not_ready") {
		t.Fatalf("a job that is not set up yet is skipped, not a failure: %v", err)
	}

	ran = nil
	if err := runTick(context.Background(), time.Now(), []tickEntry{{"ok", everyTick}, {"not_ready", everyTick}}, registry); err != nil {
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
