package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// BagPiece is one line in a bag left behind, at today's price (nil when the piece is no longer on the store).
type BagPiece struct {
	Name       string `json:"name"`
	Size       string `json:"size"`
	Colour     string `json:"colour"`
	Quantity   int    `json:"quantity"`
	PricePaise *int64 `json:"price_paise"`
}

// LeftBag is a bag nobody has changed for a day: what is in it, its value today and where its last visit came from.
// SignedIn says it belongs to an account (S8b-3). PersonID names that person only for roles that may see People;
// for everyone else it is left out of the answer.
type LeftBag struct {
	ID         string     `json:"id"`
	UpdatedAt  time.Time  `json:"updated_at"`
	SignedIn   bool       `json:"signed_in"`
	PersonID   string     `json:"person_id,omitempty"`
	Source     string     `json:"source"`
	City       string     `json:"city"`
	Device     string     `json:"device"`
	Pieces     int        `json:"pieces"`
	ValuePaise int64      `json:"value_paise"`
	Lines      []BagPiece `json:"lines"`
}

// BagsShown is the most bags the list holds, newest first. The totals always count every bag left behind.
const BagsShown = 200

// BagsLeft is the bags left behind screen: the totals over every bag on top, then the newest BagsShown bags.
type BagsLeft struct {
	Bags       []LeftBag `json:"bags"`
	Count      int       `json:"count"`
	Pieces     int       `json:"pieces"`
	ValuePaise int64     `json:"value_paise"`
}

// leftBag reads one row: its pieces, how many, and their value today (pieces no longer on the store add nothing).
// withPeople keeps whose bag it is; without it only the Signed in mark stays.
func leftBag(r dbq.BagsLeftBehindRow, withPeople bool) (LeftBag, error) {
	b := LeftBag{ID: r.ID, Source: SourceLabel(r.Source, r.Campaign), City: r.City, Device: r.Device, SignedIn: r.PersonID != ""}
	if withPeople {
		b.PersonID = r.PersonID
	}
	if r.UpdatedAt.Valid {
		b.UpdatedAt = r.UpdatedAt.Time
	}
	if err := json.Unmarshal(r.Lines, &b.Lines); err != nil {
		return LeftBag{}, fmt.Errorf("read the pieces of a bag: %w", err)
	}
	for _, l := range b.Lines {
		b.Pieces += l.Quantity
		if l.PricePaise != nil {
			b.ValuePaise += int64(l.Quantity) * *l.PricePaise
		}
	}
	return b, nil
}

// BagsLeft lists the newest bags left behind, with the totals over all of them. withPeople: the caller may see People,
// so an account's bag names its person.
func (s *Service) BagsLeft(ctx context.Context, withPeople bool) (BagsLeft, error) {
	rows, err := s.q.BagsLeftBehind(ctx)
	if err != nil {
		return BagsLeft{}, fmt.Errorf("list bags left behind: %w", err)
	}
	t, err := s.q.BagsLeftTotals(ctx)
	if err != nil {
		return BagsLeft{}, fmt.Errorf("count bags left behind: %w", err)
	}
	out := BagsLeft{Bags: make([]LeftBag, 0, len(rows)), Count: int(t.Bags), Pieces: int(t.Pieces), ValuePaise: t.ValuePaise}
	for _, r := range rows {
		b, err := leftBag(r, withPeople)
		if err != nil {
			return BagsLeft{}, err
		}
		out.Bags = append(out.Bags, b)
	}
	return out, nil
}
