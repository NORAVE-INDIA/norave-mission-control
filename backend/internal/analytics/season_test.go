package analytics

import (
	"reflect"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

func istAt(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, ist)
	if err != nil {
		panic(err)
	}
	return t
}

func run(look, from, to string) site.SeasonRun {
	return site.SeasonRun{Look: look, From: istAt(from), To: istAt(to)}
}

// A day belongs to the look on longest that day, and a quick try of under an hour claims none.
func TestSeasonLookDays(t *testing.T) {
	got := lookDays([]site.SeasonRun{
		run("christmas", "2026-12-18 10:00", "2026-12-18 10:20"),
		run("christmas", "2026-12-20 20:00", "2026-12-21 09:00"),
		run("new_year", "2026-12-21 09:00", "2026-12-21 10:30"),
		run("christmas", "2026-12-21 10:30", "2026-12-21 12:00"),
	})
	want := map[string]string{"2026-12-20": "christmas", "2026-12-21": "christmas"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func seasonRow(day string, visits, products, bags int64) dbq.SeasonDaysRow {
	return dbq.SeasonDaysRow{Day: day, Visits: visits, Products: products, Bags: bags}
}

// Both looks stand beside the days before the season began, never beside each other, and the days sum to the range
// Visitors and Funnel count.
func TestSeasonResult(t *testing.T) {
	now := istAt("2027-01-02 15:00")
	runs := []site.SeasonRun{run("christmas", "2026-12-29 00:00", "2027-01-01 00:00"), run("new_year", "2027-01-01 00:00", "2027-01-02 15:00")}
	rows := []dbq.SeasonDaysRow{
		seasonRow("2026-12-27", 4, 1, 0), seasonRow("2026-12-28", 6, 3, 1),
		seasonRow("2026-12-29", 10, 5, 1), {Day: "2026-12-31", Visits: 20, Products: 12, Bags: 4, LightsOff: 2, Seen: 3, Skipped: 1},
		seasonRow("2027-01-01", 30, 20, 6),
	}
	got := seasonResult(runs, rows, istAt("2026-07-01 00:00"), now)
	want := SeasonResult{
		Looks: []SeasonLookResult{
			// Three days before would be 26 to 28 December; the first visit ever came on the 27th.
			{Look: "christmas", SeasonSpan: SeasonSpan{"2026-12-29", "2026-12-31", 3, 30, 17, 5}, LightsOff: 2, Before: &SeasonSpan{"2026-12-27", "2026-12-28", 2, 10, 4, 1}},
			{Look: "new_year", Running: true, SeasonSpan: SeasonSpan{"2027-01-01", "2027-01-02", 2, 30, 20, 6}, Before: &SeasonSpan{"2026-12-27", "2026-12-28", 2, 10, 4, 1}},
		},
		// Someone there as the year turned came in the evening before, so the count reaches back a day.
		Midnight: &SeasonMidnight{From: "2026-12-31", To: "2027-01-02", Seen: 3, Skipped: 1},
	}
	days := got.Days
	got.Days = nil
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if len(days) != 7 || days[0] != (SeasonDay{Day: "2026-12-27", Visits: 4}) || days[4] != (SeasonDay{"2026-12-31", "christmas", 20}) || days[6] != (SeasonDay{"2027-01-02", "new_year", 0}) {
		t.Errorf("days = %+v", days)
	}
}

func TestSeasonResultEmptyAndFirstSeason(t *testing.T) {
	now := istAt("2026-12-26 20:00")
	if got := seasonResult(nil, nil, istAt("2026-07-01 00:00"), now); len(got.Looks) != 0 || got.Looks == nil || got.Days == nil || got.Midnight != nil {
		t.Errorf("no season yet: %+v", got)
	}
	// A store with no visits before its first season has nothing to stand it beside, and says so.
	got := seasonResult([]site.SeasonRun{run("christmas", "2026-12-26 09:00", "2026-12-26 20:00")}, []dbq.SeasonDaysRow{seasonRow("2026-12-26", 5, 2, 0)}, istAt("2026-07-01 00:00"), now)
	if len(got.Looks) != 1 || got.Looks[0].Before != nil || !got.Looks[0].Running || len(got.Days) != 1 {
		t.Errorf("first season: %+v", got)
	}
	// Last month's try is not this season: a look's days are its latest unbroken run.
	got = seasonResult([]site.SeasonRun{run("christmas", "2026-11-03 09:00", "2026-11-04 20:00"), run("christmas", "2026-12-24 09:00", "2026-12-26 20:00")}, nil, istAt("2026-07-01 00:00"), now)
	if l := got.Looks[0]; l.From != "2026-12-24" || l.Days != 3 {
		t.Errorf("latest run: %+v", l)
	}
}

// A look left on longer than the steps of a visit are kept claims no days without numbers.
func TestSeasonResultStopsWhereStepsAreKept(t *testing.T) {
	got := seasonResult([]site.SeasonRun{run("christmas", "2026-12-01 00:00", "2027-08-01 10:00")},
		[]dbq.SeasonDaysRow{seasonRow("2027-07-30", 4, 2, 1)}, istAt("2027-07-30 00:00"), istAt("2027-08-01 10:00"))
	if l := got.Looks[0]; l.From != "2027-07-30" || l.Days != 3 || l.Before != nil || len(got.Days) != 3 {
		t.Errorf("got %+v and %d days", l, len(got.Days))
	}
}
