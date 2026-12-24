package analytics

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// googleTop is how many searches and pages the Google search page lists.
const googleTop = 200

// GoogleDay is one of Google's days. AIShown is nil when Google did not say.
type GoogleDay struct {
	Day     string `json:"day"`
	Clicks  int    `json:"clicks"`
	Shown   int    `json:"shown"`
	AIShown *int   `json:"ai_shown"`
}

// GoogleRow is one search people typed, or one page Google showed (its path on the store, and its name for people).
type GoogleRow struct {
	Key    string  `json:"key"`
	Name   string  `json:"name"`
	Clicks int     `json:"clicks"`
	Shown  int     `json:"shown"`
	Place  float64 `json:"place"`
}

// GoogleSearchView is the answer of GET /analytics/google-search.
type GoogleSearchView struct {
	// Connected is a key saved in Integrations. Since is the first day Google showed the store, "" when it never did.
	// Through is the last day Google has settled, "" before the first read.
	Connected bool       `json:"connected"`
	Since     string     `json:"since"`
	Through   string     `json:"through"`
	ReadAt    *time.Time `json:"read_at"`
	Problem   string     `json:"problem"`

	Clicks int     `json:"clicks"`
	Shown  int     `json:"shown"`
	Place  float64 `json:"place"` // 0 when never shown
	// ByName, ByNeed and Private split Shown: searches with the brand's name, the rest, and those Google keeps private.
	ByName  int `json:"by_name"`
	ByNeed  int `json:"by_need"`
	Private int `json:"private"`

	Days     []GoogleDay `json:"days"`
	Searches []GoogleRow `json:"searches"`
	Pages    []GoogleRow `json:"pages"`
}

// GoogleSearch is what Google showed of the store in a range, from the last read.
func (s *Service) GoogleSearch(ctx context.Context, from, to string) (GoogleSearchView, error) {
	f, end, err := s.dayRange(from, to)
	if err != nil {
		return GoogleSearchView{}, err
	}
	from, to = f.Format("2006-01-02"), end.AddDate(0, 0, -1).Format("2006-01-02")
	state, err := s.q.GoogleSearchSync(ctx)
	if err != nil {
		return GoogleSearchView{}, fmt.Errorf("read the google search state: %w", err)
	}
	out := GoogleSearchView{Since: state.Since, Through: state.Through, ReadAt: state.LastOkAt, Problem: state.LastProblem, Days: []GoogleDay{}, Searches: []GoogleRow{}, Pages: []GoogleRow{}}
	_, err = s.q.GetIntegrationItem(ctx, integrations.GoogleSearchItem)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return GoogleSearchView{}, fmt.Errorf("find the google search key: %w", err)
	}
	out.Connected = err == nil
	if out.Through == "" {
		return out, nil
	}
	days, err := s.q.GoogleSearchDays(ctx, dbq.GoogleSearchDaysParams{Since: from, Until: to})
	if err != nil {
		return GoogleSearchView{}, fmt.Errorf("read google's days: %w", err)
	}
	var placed float64
	for _, d := range days {
		out.Clicks += int(d.Clicks)
		out.Shown += int(d.Shown)
		placed += d.Place * float64(d.Shown)
	}
	if out.Shown > 0 {
		out.Place = placed / float64(out.Shown)
	}
	out.Days = fillGoogleDays(max(from, out.Since), min(to, out.Through), days)
	split, err := s.q.GoogleSearchByName(ctx, dbq.GoogleSearchByNameParams{Since: from, Until: to})
	if err != nil {
		return GoogleSearchView{}, fmt.Errorf("split google's searches: %w", err)
	}
	out.ByName, out.ByNeed = int(split.ByName), int(split.ByNeed)
	out.Private = max(out.Shown-out.ByName-out.ByNeed, 0)
	names, err := s.loadNames(ctx)
	if err != nil {
		return GoogleSearchView{}, err
	}
	if out.Searches, err = s.googleTop(ctx, "search", from, to, func(key string) string { return key }); err != nil {
		return GoogleSearchView{}, err
	}
	if out.Pages, err = s.googleTop(ctx, "page", from, to, func(key string) string {
		if !strings.HasPrefix(key, "/") {
			return key // an address elsewhere on the domain stays as it is
		}
		return upperFirst(names.page(key))
	}); err != nil {
		return GoogleSearchView{}, err
	}
	return out, nil
}

func (s *Service) googleTop(ctx context.Context, kind, from, to string, name func(string) string) ([]GoogleRow, error) {
	rows, err := s.q.GoogleSearchTop(ctx, dbq.GoogleSearchTopParams{Kind: kind, Since: from, Until: to, Size: googleTop})
	if err != nil {
		return nil, fmt.Errorf("read google's top %s rows: %w", kind, err)
	}
	out := make([]GoogleRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, GoogleRow{Key: r.Key, Name: name(r.Key), Clicks: int(r.Clicks), Shown: int(r.Shown), Place: r.Place})
	}
	return out, nil
}

// fillGoogleDays gives every day of the range up to the last settled one: a day Google did not send is a day the store
// was not shown. Days before the first one Google sent are left out, since the store may not have been read then. Days after that are left out, since Google has not counted them yet. The AI number stays unknown on a
// quiet day only when Google never sent it.
func fillGoogleDays(from, to string, rows []dbq.GoogleSearchDaysRow) []GoogleDay {
	by := make(map[string]dbq.GoogleSearchDaysRow, len(rows))
	knowsAI := false
	for _, r := range rows {
		by[r.Day] = r
		knowsAI = knowsAI || r.AiShown != nil
	}
	out := []GoogleDay{}
	start, err := time.Parse("2006-01-02", from)
	if err != nil {
		return out
	}
	for d := start; d.Format("2006-01-02") <= to; d = d.AddDate(0, 0, 1) {
		r := by[d.Format("2006-01-02")]
		day := GoogleDay{Day: d.Format("2006-01-02"), Clicks: int(r.Clicks), Shown: int(r.Shown)}
		if knowsAI {
			n := 0
			if r.AiShown != nil {
				n = int(*r.AiShown)
			}
			day.AIShown = &n
		}
		out = append(out, day)
	}
	return out
}
