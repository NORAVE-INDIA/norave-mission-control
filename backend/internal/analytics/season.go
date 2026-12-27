package analytics

import (
	"context"
	"fmt"
	"maps"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// What the season did (W6): the visits of each look's days beside the same number of days before the season began. A
// look's numbers cover whole days in a row, so Visitors and Funnel count the same on the range they are opened with.

// lookNeeds is how long a look must have been on for a day to be its own, so a quick try claims nothing.
const lookNeeds = time.Hour

const dayLayout = "2006-01-02"

// SeasonSpan is a run of whole IST days and what visitors did in them: visits, those that opened a product, and those
// that joined a list or added to the bag (the Funnel's own steps).
type SeasonSpan struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Days     int    `json:"days"`
	Visits   int    `json:"visits"`
	Products int    `json:"products"`
	Bags     int    `json:"bags"`
}

// SeasonLookResult is one look's days. Before is nil when nobody came in the days before.
type SeasonLookResult struct {
	Look    string `json:"look"`
	Running bool   `json:"running"`
	SeasonSpan
	LightsOff int         `json:"lights_off"`
	Before    *SeasonSpan `json:"before"`
}

// SeasonMidnight is how many were there as Christmas turned to the New Year, and how many of them hurried it.
type SeasonMidnight struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Seen    int    `json:"seen"`
	Skipped int    `json:"skipped"`
}

// SeasonDay is one bar of the chart. Look is "" on an everyday day.
type SeasonDay struct {
	Day    string `json:"day"`
	Look   string `json:"look"`
	Visits int    `json:"visits"`
}

// SeasonResult is the answer of GET /analytics/season.
type SeasonResult struct {
	Looks    []SeasonLookResult `json:"looks"`
	Midnight *SeasonMidnight    `json:"midnight"`
	Days     []SeasonDay        `json:"days"`
}

// Season is what the season did, as far back as the steps of a visit are kept.
func (s *Service) Season(ctx context.Context) (SeasonResult, error) {
	now := s.now().In(ist)
	since := startOfDay(now).AddDate(0, 0, 1-funnelDays)
	runs, err := site.SeasonRuns(ctx, s.q, since, now)
	if err != nil {
		return SeasonResult{}, err
	}
	var rows []dbq.SeasonDaysRow
	if len(runs) > 0 {
		if rows, err = s.q.SeasonDays(ctx, dbq.SeasonDaysParams{FromAt: since, ToAt: startOfDay(now).AddDate(0, 0, 1)}); err != nil {
			return SeasonResult{}, fmt.Errorf("count the season's days: %w", err)
		}
	}
	return seasonResult(runs, rows, since, now), nil
}

func startOfDay(t time.Time) time.Time {
	t = t.In(ist)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, ist)
}

func dayOf(t time.Time) string { return t.In(ist).Format(dayLayout) }

// lookDays is the look each IST day belongs to: the one on longest that day.
func lookDays(runs []site.SeasonRun) map[string]string {
	on := map[string]map[string]time.Duration{}
	for _, r := range runs {
		for from := r.From; from.Before(r.To); {
			next := startOfDay(from).AddDate(0, 0, 1)
			if next.After(r.To) {
				next = r.To
			}
			day := dayOf(from)
			if on[day] == nil {
				on[day] = map[string]time.Duration{}
			}
			on[day][r.Look] += next.Sub(from)
			from = next
		}
	}
	out := map[string]string{}
	for day, looks := range on {
		look := "christmas"
		if looks["new_year"] > looks[look] {
			look = "new_year"
		}
		if looks[look] >= lookNeeds {
			out[day] = look
		}
	}
	return out
}

func seasonResult(runs []site.SeasonRun, rows []dbq.SeasonDaysRow, since, now time.Time) SeasonResult {
	out := SeasonResult{Looks: []SeasonLookResult{}, Days: []SeasonDay{}}
	looks, counts := lookDays(runs), map[string]dbq.SeasonDaysRow{}
	// A look left on for longer than the steps are kept has no numbers for its first days.
	maps.DeleteFunc(looks, func(day, _ string) bool { return day < dayOf(since) })
	firstVisit := ""
	for _, r := range rows {
		counts[r.Day] = r
		if firstVisit == "" || r.Day < firstVisit {
			firstVisit = r.Day
		}
	}
	sum := func(from, to time.Time) (SeasonSpan, dbq.SeasonDaysRow) {
		span, all := SeasonSpan{From: dayOf(from), To: dayOf(to)}, dbq.SeasonDaysRow{}
		for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
			r := counts[dayOf(d)]
			span.Days, span.Visits, span.Products, span.Bags = span.Days+1, span.Visits+int(r.Visits), span.Products+int(r.Products), span.Bags+int(r.Bags)
			all.LightsOff, all.Seen, all.Skipped = all.LightsOff+r.LightsOff, all.Seen+r.Seen, all.Skipped+r.Skipped
		}
		return span, all
	}

	var first, last time.Time // the chart's days
	today := startOfDay(now)
	for _, look := range []string{"christmas", "new_year"} {
		// Its latest unbroken run of days, then back to where the season itself began.
		to := today
		for !to.Before(since) && looks[dayOf(to)] != look {
			to = to.AddDate(0, 0, -1)
		}
		if to.Before(since) {
			continue
		}
		from := to
		for looks[dayOf(from.AddDate(0, 0, -1))] == look {
			from = from.AddDate(0, 0, -1)
		}
		began := from
		for looks[dayOf(began.AddDate(0, 0, -1))] != "" {
			began = began.AddDate(0, 0, -1)
		}
		span, all := sum(from, to)
		result := SeasonLookResult{Look: look, SeasonSpan: span, LightsOff: int(all.LightsOff)}
		result.Running = len(runs) > 0 && runs[len(runs)-1].Look == look && runs[len(runs)-1].To.Equal(now)

		// As many days before the season, never further back than the first visit or than the steps are kept.
		start := later(began.AddDate(0, 0, -span.Days), since)
		for start.Before(began) && (firstVisit == "" || dayOf(start) < firstVisit) {
			start = start.AddDate(0, 0, 1)
		}
		if start.Before(began) {
			before, _ := sum(start, began.AddDate(0, 0, -1))
			result.Before = &before
		}
		if first.IsZero() || start.Before(first) {
			first = start
		}
		last = later(last, to)
		out.Looks = append(out.Looks, result)

		if look == "new_year" {
			// Whoever was there as the year turned had come in before midnight.
			eve := later(from.AddDate(0, 0, -1), since)
			if _, m := sum(eve, to); m.Seen+m.Skipped > 0 {
				out.Midnight = &SeasonMidnight{From: dayOf(eve), To: dayOf(to), Seen: int(m.Seen), Skipped: int(m.Skipped)}
			}
		}
	}
	if len(out.Looks) > 0 {
		for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
			day := dayOf(d)
			out.Days = append(out.Days, SeasonDay{Day: day, Look: looks[day], Visits: int(counts[day].Visits)})
		}
	}
	return out
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
