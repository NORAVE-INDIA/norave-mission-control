package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The Shop search log (owner, 11 Dec 2026): the store writes down every search a shopper sends to be read with Groq
// (analytics.search_readings), and the Shop search bot page counts them here: how often Groq read one, why the store's
// own rules answered the rest, and the searches that went wrong. The words are the shopper's own, so they are quoted,
// never followed; a phone number or email never reaches the table.

// SearchShows are the list's filters: every search, or only one kind that went wrong.
var SearchShows = []string{"all", "nothing", "let_go", "closed", "rules"}

// SearchReading is one search sent: the words, who read them and how long Groq took, how many pieces came back,
// what was read (the store's chips, with "dropped" for the wishes let go) and the chips the shopper closed.
type SearchReading struct {
	ID         int64           `json:"id"`
	At         time.Time       `json:"at"`
	Words      string          `json:"words"`
	By         string          `json:"by"`
	GroqCalled bool            `json:"groq_called"`
	FellBack   string          `json:"fell_back"`
	Model      string          `json:"model"`
	Ms         int             `json:"ms"`
	Results    int             `json:"results"`
	Understood json.RawMessage `json:"understood"`
	Closed     []string        `json:"closed"`
}

// Searches is the Shop search card: the totals for the range, then the newest 50 searches the filter keeps.
type Searches struct {
	Totals dbq.SearchReadingTotalsRow `json:"totals"`
	Items  []SearchReading            `json:"items"`
}

// Searches reads the Shop search log for a range of IST days (six months at most, as long as the store keeps it).
func (s *Service) Searches(ctx context.Context, from, to, show string) (Searches, error) {
	if show == "" {
		show = "all"
	}
	if !slices.Contains(SearchShows, show) {
		return Searches{}, invalid(map[string]string{"show": "Use all, nothing, let_go, closed or rules."})
	}
	f, t, err := s.demandRange(from, to)
	if err != nil {
		return Searches{}, err
	}
	tot, err := s.q.SearchReadingTotals(ctx, dbq.SearchReadingTotalsParams{FromAt: f, ToAt: t})
	if err != nil {
		return Searches{}, fmt.Errorf("count search readings: %w", err)
	}
	rows, err := s.q.SearchReadings(ctx, dbq.SearchReadingsParams{FromAt: f, ToAt: t, Show: show})
	if err != nil {
		return Searches{}, fmt.Errorf("list search readings: %w", err)
	}
	out := Searches{Totals: tot, Items: make([]SearchReading, 0, len(rows))}
	for _, r := range rows {
		out.Items = append(out.Items, SearchReading{ID: r.ID, At: r.ReadAt.Time, Words: r.Words, By: r.ReadBy, GroqCalled: r.GroqCalled, FellBack: r.FellBack,
			Model: r.Model, Ms: int(r.DurationMs), Results: int(r.Results), Understood: r.Understood, Closed: r.Closed})
	}
	return out, nil
}
