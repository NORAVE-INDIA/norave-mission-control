package expenses

import (
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func d(y int, m time.Month, dd int) time.Time { return time.Date(y, m, dd, 0, 0, 0, 0, gst.IST) }

func TestDueDays(t *testing.T) {
	for _, c := range []struct {
		name string
		got  time.Time
		want time.Time
	}{
		{"31st in February is its last day", dueIn(2027, time.February, 31), d(2027, time.February, 28)},
		{"in a leap year too", dueIn(2028, time.February, 30), d(2028, time.February, 29)},
		{"December rolls into January", dueIn(2026, time.December+1, 15), d(2027, time.January, 15)},
		{"today counts", firstDue(d(2026, time.December, 15), 15), d(2026, time.December, 15)},
		{"after this month's day, next month's", firstDue(d(2026, time.December, 16), 15), d(2027, time.January, 15)},
		{"the 31st from the 1st of February", firstDue(d(2027, time.February, 1), 31), d(2027, time.February, 28)},
	} {
		if !c.got.Equal(c.want) {
			t.Errorf("%s: %s, want %s", c.name, c.got.Format(time.DateOnly), c.want.Format(time.DateOnly))
		}
	}
	today := d(2026, time.December, 15)
	if n := nextDue(today, d(2026, time.November, 1), nil, 10); n == nil || !n.Equal(d(2027, time.January, 10)) {
		t.Errorf("a start in the past never adds a month gone by: %v", n)
	}
	if n := nextDue(today, d(2027, time.January, 20), nil, 5); n == nil || !n.Equal(d(2027, time.February, 5)) {
		t.Errorf("a later start begins on its first due day: %v", n)
	}
	end := d(2027, time.January, 9)
	if n := nextDue(today, d(2026, time.November, 1), &end, 10); n != nil {
		t.Errorf("past its last day there is nothing due: %v", n)
	}
}

func TestPauseReason(t *testing.T) {
	for field, want := range map[string]string{
		"paid_by_partner": "The partner who pays it is no longer a partner.",
		"split":           "There are no partners to split it between.",
		"category_id":     "Its category was archived.",
		"vendor_id":       "Its vendor was switched off.",
		"other":           "A month could not be added. Open it, check it and resume.",
	} {
		if got := pauseReason(&httpapi.Problem{Fields: map[string]string{field: "x"}}); got != want {
			t.Errorf("%s: %q, want %q", field, got, want)
		}
	}
}
