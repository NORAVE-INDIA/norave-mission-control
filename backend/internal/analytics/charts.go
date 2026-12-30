package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The series behind the charts on Live, Visitors, Funnel, Demand and the dashboard. Every gap (a quiet minute, a
// day with no visits, an hour nobody came) is filled with zero here, so a chart never skips a point.

const liveMinutes = 60

// MinutePoint is one minute of the Live line.
type MinutePoint struct {
	At     time.Time `json:"at"`
	Visits int       `json:"visits"`
}

// Minutes is the answer of GET /analytics/live/minutes.
type Minutes struct {
	Minutes []MinutePoint `json:"minutes"`
}

// DayPoint is one IST day of a range.
type DayPoint struct {
	Day           string `json:"day"`
	Visits        int    `json:"visits"`
	ProductVisits int    `json:"product_visits"`
	Joins         int    `json:"joins"`
	// Men and Women are the visits that opened each side of the store (H7b); a visit to both counts in each.
	Men   int `json:"men"`
	Women int `json:"women"`
}

// Days is the answer of GET /analytics/days.
type Days struct {
	Days []DayPoint `json:"days"`
}

// HeatCell is the visits of one hour of one day of the week, in IST.
type HeatCell struct {
	Weekday int `json:"weekday"`
	Hour    int `json:"hour"`
	Visits  int `json:"visits"`
}

// Heat is the answer of GET /analytics/heat: 168 cells, Monday 12 AM first.
type Heat struct {
	Max   int        `json:"max"`
	Cells []HeatCell `json:"cells"`
}

// Minutes is how many visits did something in each of the last 60 minutes, oldest first.
func (s *Service) Minutes(ctx context.Context) (Minutes, error) {
	end := s.now().UTC().Truncate(time.Minute)
	start := end.Add(-(liveMinutes - 1) * time.Minute)
	rows, err := s.q.ChartLiveMinutes(ctx, start)
	if err != nil {
		return Minutes{}, fmt.Errorf("count visits per minute: %w", err)
	}
	return Minutes{Minutes: fillMinutes(start, rows)}, nil
}

func fillMinutes(start time.Time, rows []dbq.ChartLiveMinutesRow) []MinutePoint {
	byMinute := make(map[int64]int, len(rows))
	for _, r := range rows {
		byMinute[r.At.UTC().Truncate(time.Minute).Unix()] = int(r.Visits)
	}
	out := make([]MinutePoint, 0, liveMinutes)
	for i := range liveMinutes {
		at := start.Add(time.Duration(i) * time.Minute)
		out = append(out, MinutePoint{At: at, Visits: byMinute[at.Unix()]})
	}
	return out
}

// Days is the visits of every IST day of a range, up to a year.
func (s *Service) Days(ctx context.Context, from, to string) (Days, error) {
	f, t, err := s.dayRange(from, to)
	if err != nil {
		return Days{}, err
	}
	rows, err := s.q.ChartDays(ctx, dbq.ChartDaysParams{FromAt: f, ToAt: t})
	if err != nil {
		return Days{}, fmt.Errorf("count visits per day: %w", err)
	}
	return Days{Days: fillDays(f, t, rows)}, nil
}

func fillDays(from, to time.Time, rows []dbq.ChartDaysRow) []DayPoint {
	byDay := make(map[string]dbq.ChartDaysRow, len(rows))
	for _, r := range rows {
		byDay[r.Day] = r
	}
	out := []DayPoint{}
	for d := from.In(ist); d.Before(to); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		r := byDay[key]
		out = append(out, DayPoint{Day: key, Visits: int(r.Visits), ProductVisits: int(r.ProductVisits), Joins: int(r.Joins), Men: int(r.Men), Women: int(r.Women)})
	}
	return out
}

// Heat is the visits of a range by day of the week and hour, in IST, up to a year.
func (s *Service) Heat(ctx context.Context, from, to string) (Heat, error) {
	f, t, err := s.dayRange(from, to)
	if err != nil {
		return Heat{}, err
	}
	rows, err := s.q.ChartHeat(ctx, dbq.ChartHeatParams{FromAt: f, ToAt: t})
	if err != nil {
		return Heat{}, fmt.Errorf("count visits by hour and day: %w", err)
	}
	return fillHeat(rows), nil
}

func fillHeat(rows []dbq.ChartHeatRow) Heat {
	var grid [7][24]int
	for _, r := range rows {
		if r.Weekday >= 1 && r.Weekday <= 7 && r.Hour >= 0 && r.Hour <= 23 {
			grid[r.Weekday-1][r.Hour] = int(r.Visits)
		}
	}
	out := Heat{Cells: make([]HeatCell, 0, 7*24)}
	for d := range 7 {
		for h := range 24 {
			v := grid[d][h]
			out.Max = max(out.Max, v)
			out.Cells = append(out.Cells, HeatCell{Weekday: d + 1, Hour: h, Visits: v})
		}
	}
	return out
}
