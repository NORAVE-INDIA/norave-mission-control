package system

import (
	"regexp"
	"slices"
	"testing"
	"time"
)

func TestNextRun(t *testing.T) {
	at := func(m time.Month, d, h, min int) time.Time { return time.Date(2026, m, d, h, min, 0, 0, time.UTC) }
	now := at(time.December, 6, 9, 0)
	for name, c := range map[string]struct {
		every    Every
		lastTick time.Time
		want     time.Time
	}{
		"tick, half an hour after the last":   {EveryTick, at(time.December, 6, 8, 45), at(time.December, 6, 9, 15)},
		"tick, late: the next slot after now": {EveryTick, at(time.December, 6, 7, 0), at(time.December, 6, 9, 0)},
		"tick, never ran: not known":          {EveryTick, time.Time{}, time.Time{}},
		"daily, tonight after 3 AM IST":       {EveryDay, time.Time{}, at(time.December, 6, 21, 30)},
	} {
		if got := NextRun(c.every, c.lastTick, now); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if got := NextRun(EveryDay, time.Time{}, at(time.December, 6, 22, 0)); !got.Equal(at(time.December, 7, 21, 30)) {
		t.Errorf("daily after tonight's: %v", got)
	}
}

// The scheduler counts as stopped only where one is expected, after its first tick, and after an hour without one.
func TestStopped(t *testing.T) {
	now := time.Date(2026, time.December, 6, 9, 0, 0, 0, time.UTC)
	if !Stopped(false, now.Add(-5*time.Hour), now).IsZero() {
		t.Error("no scheduler here (localhost): never stopped")
	}
	if !Stopped(true, time.Time{}, now).IsZero() {
		t.Error("before the first tick: not stopped")
	}
	if !Stopped(true, now.Add(-59*time.Minute), now).IsZero() {
		t.Error("under an hour: running")
	}
	if last := now.Add(-61 * time.Minute); !Stopped(true, last, now).Equal(last) {
		t.Error("over an hour: stopped since the last tick")
	}
}

// Every job name fits the table's check, and every job has words for people.
func TestJobsList(t *testing.T) {
	name := regexp.MustCompile(`^[a-z0-9_]{1,60}$`)
	seen := map[string]bool{}
	for _, j := range Jobs {
		// The news key is the name with "-YYYYMMDD" after it, and keys are at most 64 letters.
		if !name.MatchString(j.Name) || len(j.Name)+9 > 64 || seen[j.Name] || j.Title == "" {
			t.Errorf("job %+v", j)
		}
		seen[j.Name] = true
	}
	if TitleOf("recurring_costs") != "Add recurring costs" || TitleOf("gone") != "a job no longer used" {
		t.Error("TitleOf")
	}
	if len(LoudJobs()) == 0 || seen[TickJob] {
		t.Error("loud jobs exist, and the tick itself is not a listed job")
	}
	if !slices.Contains(LoudJobs(), BackupJob) {
		t.Error("a failed backup is loud")
	}
}

// The backup's next run follows its GitHub schedule (20:30 UTC on the 1st, 4th, ... 28th); the four day rule counts
// only where backups run, and only once one has.
func TestBackupSchedule(t *testing.T) {
	at := func(m time.Month, d, h, min int) time.Time { return time.Date(2026, m, d, h, min, 0, 0, time.UTC) }
	tests := []struct{ now, want time.Time }{
		{at(time.December, 7, 3, 0), at(time.December, 7, 20, 30)},
		{at(time.December, 7, 20, 30), at(time.December, 10, 20, 30)},
		{at(time.December, 28, 21, 0), at(time.January, 1, 20, 30).AddDate(1, 0, 0)},
		{at(time.February, 26, 0, 0), at(time.February, 28, 20, 30)},
	}
	for _, c := range tests {
		if got := NextRun(EveryBackup, time.Time{}, c.now); !got.Equal(c.want) {
			t.Errorf("NextRun(backup, %v) = %v, want %v", c.now, got, c.want)
		}
	}
	now := at(time.December, 10, 12, 0)
	if !BackupMissing(true, now.Add(-BackupMissingAfter-time.Minute), now).Equal(now.Add(-BackupMissingAfter - time.Minute)) {
		t.Error("over five days without a run is missing")
	}
	for name, got := range map[string]time.Time{
		"recent": BackupMissing(true, now.Add(-72*time.Hour), now),
		// The 28th to the 1st in a 31 day month is four days, and GitHub often starts a scheduled run late.
		"month end, late start": BackupMissing(true, time.Date(2026, time.December, 28, 20, 30, 0, 0, time.UTC), time.Date(2027, time.January, 1, 21, 15, 0, 0, time.UTC)),
		"never ran":             BackupMissing(true, time.Time{}, now),
		"not expected":          BackupMissing(false, now.Add(-30*24*time.Hour), now),
	} {
		if !got.IsZero() {
			t.Errorf("%s: not missing, got %v", name, got)
		}
	}
	if slices.ContainsFunc(tickEntriesFor(Jobs), func(n string) bool { return n == BackupJob }) {
		t.Error("the worker's tick never runs the backup")
	}
}

// tickEntriesFor mirrors the worker's tick list (cmd/worker/tick.go): only tick and daily jobs run in it.
func tickEntriesFor(list []Job) []string {
	out := []string{}
	for _, j := range list {
		if j.Every == EveryTick || j.Every == EveryDay {
			out = append(out, j.Name)
		}
	}
	return out
}
