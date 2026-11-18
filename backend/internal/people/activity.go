package people

import (
	"context"
	"fmt"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// ProductViewed is a product a person looked at, and on how many of their visits.
type ProductViewed struct {
	Name   string    `json:"name"`
	Slug   string    `json:"slug"`
	Visits int       `json:"visits"`
	LastAt time.Time `json:"last_at"`
}

// Activity is how active a person is on the store, over the visits linked to them (the same ones the sheet lists):
// how many visits, when they were last there, pages seen and the products they looked at most.
type Activity struct {
	Visits     int             `json:"visits"`
	LastSeenAt *time.Time      `json:"last_seen_at"`
	Pages      int             `json:"pages"`
	Products   []ProductViewed `json:"products"`
}

// BagLine is one piece in an account's bag, at today's price (nil when it is no longer on the store).
type BagLine struct {
	Name       string `json:"name"`
	Size       string `json:"size"`
	Colour     string `json:"colour"`
	Quantity   int    `json:"quantity"`
	PricePaise *int64 `json:"price_paise"`
}

// activityOf reads a person's activity.
func activityOf(ctx context.Context, q *dbq.Queries, id string) (Activity, error) {
	r, err := q.PeopleActivity(ctx, id)
	if err != nil {
		return Activity{}, fmt.Errorf("read the activity of the person: %w", err)
	}
	out := Activity{Visits: int(r.Visits), Pages: int(r.Pages), Products: []ProductViewed{}}
	if t, ok := r.LastSeenAt.(time.Time); ok {
		u := t.UTC()
		out.LastSeenAt = &u
	}
	products, err := q.PeopleProductsViewed(ctx, id)
	if err != nil {
		return Activity{}, fmt.Errorf("read the products the person looked at: %w", err)
	}
	for _, p := range products {
		out.Products = append(out.Products, ProductViewed{Name: p.Name, Slug: p.Slug, Visits: int(p.Visits), LastAt: p.LastAt.UTC()})
	}
	return out, nil
}

// bagLinesOf reads the pieces in a person's account bag.
func bagLinesOf(ctx context.Context, q *dbq.Queries, id string) ([]BagLine, error) {
	rows, err := q.PeopleBagLines(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read the pieces in the bag: %w", err)
	}
	out := make([]BagLine, 0, len(rows))
	for _, r := range rows {
		n := 0
		if r.Quantity != nil {
			n = int(*r.Quantity)
		}
		out = append(out, BagLine{Name: r.Name, Size: r.Size, Colour: r.Colour, Quantity: n, PricePaise: r.PricePaise})
	}
	return out, nil
}
