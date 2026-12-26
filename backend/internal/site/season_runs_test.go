package site

import (
	"testing"
	"time"
)

func istAt(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, ist)
	if err != nil {
		panic(err)
	}
	return t
}

func dates(from, to string) SeasonDates {
	return SeasonDates{From: istAt(from).UTC().Format(time.RFC3339), To: istAt(to).UTC().Format(time.RFC3339)}
}

// Each published version was on the store until the next one, and a look by its dates only while they run.
func TestSeasonRuns(t *testing.T) {
	byDates := Season{Look: seasonByDates, Christmas: dates("2026-12-20 00:00", "2026-12-31 23:59"), NewYear: dates("2027-01-01 00:00", "2027-01-10 23:59")}
	now := istAt("2027-01-05 15:00")
	got := seasonRuns([]seasonVersion{
		{istAt("2026-12-01 10:00"), Season{Look: seasonOff}},
		{istAt("2026-12-10 10:00"), Season{Look: seasonChristmas}},
		{istAt("2026-12-10 12:00"), Season{Look: seasonOff}},
		{istAt("2026-12-15 09:00"), byDates},
		{istAt("2026-12-25 09:00"), byDates}, // published again with nothing changed about the season
	}, now)
	want := []SeasonRun{
		{seasonChristmas, istAt("2026-12-10 10:00"), istAt("2026-12-10 12:00")},
		{seasonChristmas, istAt("2026-12-20 00:00"), istAt("2026-12-25 09:00")},
		{seasonChristmas, istAt("2026-12-25 09:00"), istAt("2027-01-01 00:00")}, // the minute it ends is part of it
		{seasonNewYear, istAt("2027-01-01 00:00"), now},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if g := got[i]; g.Look != w.Look || !g.From.Equal(w.From) || !g.To.Equal(w.To) {
			t.Errorf("run %d = %+v, want %+v", i, g, w)
		}
	}
	if none := seasonRuns(nil, now); len(none) != 0 {
		t.Errorf("no versions: %+v", none)
	}
}

// By its dates a look leaves by itself; one put on by hand past its time is for a person to take down.
func TestSeasonOverdue(t *testing.T) {
	for name, c := range map[string]struct {
		look, now, since string
	}{
		"christmas in december":     {seasonChristmas, "2026-12-31 23:59", ""},
		"christmas in january":      {seasonChristmas, "2027-01-01 00:00", "2027-01-01 00:00"},
		"christmas still on in may": {seasonChristmas, "2027-05-03 10:00", "2027-01-01 00:00"},
		"new year on the tenth":     {seasonNewYear, "2027-01-10 23:59", ""},
		"new year on the eleventh":  {seasonNewYear, "2027-01-11 00:00", "2027-01-11 00:00"},
		"new year early, december":  {seasonNewYear, "2026-12-26 10:00", ""},
		"christmas up in november":  {seasonChristmas, "2027-11-20 10:00", ""},
		"new year up in november":   {seasonNewYear, "2027-11-20 10:00", ""},
		"by dates":                  {seasonByDates, "2027-03-01 10:00", ""},
		"off":                       {seasonOff, "2027-03-01 10:00", ""},
	} {
		since, over := seasonOverdue(c.look, istAt(c.now))
		if over != (c.since != "") || (over && !since.Equal(istAt(c.since))) {
			t.Errorf("%s: %v %v", name, since, over)
		}
	}
}
