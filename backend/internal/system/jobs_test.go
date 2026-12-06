package system

import (
	"regexp"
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
		"backup, the next of its days":        {EveryBackup, time.Time{}, at(time.December, 7, 20, 30)},
	} {
		if got := NextRun(c.every, c.lastTick, now); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if got := NextRun(EveryDay, time.Time{}, at(time.December, 6, 22, 0)); !got.Equal(at(time.December, 7, 21, 30)) {
		t.Errorf("daily after tonight's: %v", got)
	}
	if got := NextRun(EveryBackup, time.Time{}, at(time.December, 28, 21, 0)); !got.Equal(at(time.January, 1, 20, 30).AddDate(1, 0, 0)) {
		t.Errorf("backup across the year: %v", got)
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
		if !name.MatchString(j.Name) || seen[j.Name] || j.Title == "" {
			t.Errorf("job %+v", j)
		}
		seen[j.Name] = true
	}
	if TitleOf("recurring_costs") != "Add recurring costs" || TitleOf("gone") != "gone" {
		t.Error("TitleOf")
	}
	if len(LoudJobs()) == 0 || seen[TickJob] {
		t.Error("loud jobs exist, and the tick itself is not a listed job")
	}
}
