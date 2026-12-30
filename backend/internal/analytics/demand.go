package analytics

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Threshold is how many visits a row needs before it says anything: below it the board greys the row.
const Threshold = 100

// DemandTotals is the top line of the board.
type DemandTotals struct {
	Visits        int `json:"visits"`
	ProductVisits int `json:"product_visits"`
	Joins         int `json:"joins"`
}

// DemandCollection is one collection on the board. Pieces is 0 for a collection with nothing live in it, which the
// board shows as empty, not as zero demand.
type DemandCollection struct {
	ID            string `json:"id"`
	Slug          string `json:"slug"`
	Name          string `json:"name"`
	Pieces        int    `json:"pieces"`
	Visits        int    `json:"visits"`
	ProductVisits int    `json:"product_visits"`
	Seconds       int    `json:"seconds"`
	Joins         int    `json:"joins"`
	// ThumbURL is the cover photo, "" when it has none.
	ThumbURL string `json:"thumb_url"`
}

// DemandProduct is one live product on the board, also when nobody opened it.
type DemandProduct struct {
	ID        string `json:"id"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	SellState string `json:"sell_state"`
	Visits    int    `json:"visits"`
	Seconds   int    `json:"seconds"`
	Sizes     int    `json:"sizes"`
	Joins     int    `json:"joins"`
	// BagAdds is how many times a size of it went into a bag (S8a).
	BagAdds int `json:"bag_adds"`
	// Wanted is how many visits put a size of it in the bag or joined its list, each visit once. A join from a
	// collection page, without opening the product, can still make it more than Visits.
	Wanted int `json:"wanted"`
	// Reserved is how many of its pieces were reserved in a batch in the range and are still held (S8c).
	Reserved int `json:"reserved"`
	// Paid is how many of its pieces were paid for in the range, test orders left out (S9a-4c).
	Paid int `json:"paid"`
	// Saved is how many shoppers have it saved with the heart right now (Phase 4, step 4c).
	Saved int `json:"saved"`
	// Reviews is how many reviews the store shows on it right now (Phase 8c), and Stars their average to one decimal,
	// null when it shows none.
	Reviews int      `json:"reviews"`
	Stars   *float64 `json:"stars"`
	// ThumbURL is the main photo, "" when it has none.
	ThumbURL string `json:"thumb_url"`
}

// DemandOption is one size or colour people picked on a product.
type DemandOption struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Visits int    `json:"visits"`
	// ThumbURL is the product's main photo, "" when it has none or the product is not live.
	ThumbURL string `json:"thumb_url"`
}

// DemandFilter is one choice shoppers filtered a list by (19e): a price range, Deals, a sell state, a least discount,
// in stock, a size or a colour, with how many visits set it. Query is that one choice as the store's own list address
// takes it (store collection-query.ts queryString), so the team can open what shoppers saw.
type DemandFilter struct {
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Query  string `json:"query"`
	Visits int    `json:"visits"`
}

// Demand is the answer of GET /analytics/demand.
type Demand struct {
	Threshold   int                `json:"threshold"`
	Totals      DemandTotals       `json:"totals"`
	Collections []DemandCollection `json:"collections"`
	Products    []DemandProduct    `json:"products"`
	Options     []DemandOption     `json:"options"`
	Filters     []DemandFilter     `json:"filters"`
}

// TopProduct is the piece a group of visits opened most.
type TopProduct struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Visits int    `json:"visits"`
}

// AudienceRow is one group of visits: one source, campaign, city, device, hour or day of the week.
type AudienceRow struct {
	Key           string      `json:"key"`
	Label         string      `json:"label"`
	Visits        int         `json:"visits"`
	ProductVisits int         `json:"product_visits"`
	Joins         int         `json:"joins"`
	TopProduct    *TopProduct `json:"top_product"`
}

// Audience is the answer of GET /analytics/demand/audience.
type Audience struct {
	By        string        `json:"by"`
	Threshold int           `json:"threshold"`
	Rows      []AudienceRow `json:"rows"`
}

// Today is the answer of GET /analytics/today, for the dashboard cards.
type Today struct {
	Live       int         `json:"live"`
	Visitors   int         `json:"visitors"`
	Joins      int         `json:"joins"`
	TopProduct *TopProduct `json:"top_product"`
}

// audienceBy is every way the audience can be split.
var audienceBy = map[string]bool{"source": true, "campaign": true, "city": true, "device": true, "side": true, "hour": true, "weekday": true}

// demandRange is the range of Demand and the Funnel: whole IST days, at most six months because raw events are kept that long.
func (s *Service) demandRange(from, to string) (time.Time, time.Time, error) {
	f, t, err := s.dayRange(from, to)
	var p *httpapi.Problem
	if errors.As(err, &p) && p.Fields["to"] == overYear {
		// These screens keep six months, so a range over a year is told their own limit.
		return f, t, invalid(map[string]string{"to": tooLong})
	}
	if err != nil {
		return f, t, err
	}
	if t.Sub(f) > funnelDays*24*time.Hour {
		return f, t, invalid(map[string]string{"to": tooLong})
	}
	return f, t, nil
}

// avgSeconds is the time on a page per visit that opened it, in whole seconds.
func avgSeconds(ms, visits int64) int {
	if visits <= 0 || ms <= 0 {
		return 0
	}
	return int(ms / visits / 1000)
}

// Demand ranks collections, products and options for a range of days.
func (s *Service) Demand(ctx context.Context, from, to string) (Demand, error) {
	f, t, err := s.demandRange(from, to)
	if err != nil {
		return Demand{}, err
	}
	tot, err := s.q.DemandTotals(ctx, dbq.DemandTotalsParams{FromAt: f, ToAt: t})
	if err != nil {
		return Demand{}, fmt.Errorf("count demand totals: %w", err)
	}
	cols, err := s.q.DemandCollections(ctx, dbq.DemandCollectionsParams{FromAt: f, ToAt: t})
	if err != nil {
		return Demand{}, fmt.Errorf("rank collections: %w", err)
	}
	prods, err := s.q.DemandProducts(ctx, dbq.DemandProductsParams{FromAt: f, ToAt: t})
	if err != nil {
		return Demand{}, fmt.Errorf("rank products: %w", err)
	}
	opts, err := s.q.DemandOptions(ctx, dbq.DemandOptionsParams{FromAt: f, ToAt: t})
	if err != nil {
		return Demand{}, fmt.Errorf("rank options: %w", err)
	}
	filters, err := s.q.DemandFilters(ctx, dbq.DemandFiltersParams{FromAt: f, ToAt: t})
	if err != nil {
		return Demand{}, fmt.Errorf("rank filters: %w", err)
	}
	names, err := s.loadNames(ctx)
	if err != nil {
		return Demand{}, err
	}
	out := Demand{
		Filters:     demandFilters(filters),
		Threshold:   Threshold,
		Totals:      DemandTotals{Visits: int(tot.Visits), ProductVisits: int(tot.ProductVisits), Joins: int(tot.Joins)},
		Collections: make([]DemandCollection, 0, len(cols)),
		Products:    make([]DemandProduct, 0, len(prods)),
		Options:     make([]DemandOption, 0, len(opts)),
	}
	for _, c := range cols {
		out.Collections = append(out.Collections, DemandCollection{
			ID: c.ID, Slug: c.Slug, Name: c.Name, Pieces: int(c.Pieces), Visits: int(c.Visits),
			ProductVisits: int(c.ProductVisits), Seconds: avgSeconds(c.Ms, c.Visits), Joins: int(c.Joins),
			ThumbURL: catalog.ImageURL(s.mediaBase, c.ThumbVariants, thumbWidth),
		})
	}
	thumbs := make(map[string]string, len(prods))
	for _, p := range prods {
		thumb := catalog.ImageURL(s.mediaBase, p.ThumbVariants, thumbWidth)
		thumbs[p.Slug] = thumb
		out.Products = append(out.Products, DemandProduct{
			ID: p.ID, Slug: p.Slug, Name: p.Name, SellState: p.SellState, Visits: int(p.Visits),
			Seconds: avgSeconds(p.Ms, p.Visits), Sizes: int(p.Sizes), Joins: int(p.Joins), BagAdds: int(p.BagAdds), Wanted: int(p.Wanted), Reserved: int(p.Reserved), Paid: int(p.Paid), Saved: int(p.Saved),
			Reviews: int(p.Reviews), Stars: averageStars(p.Reviews, p.Stars), ThumbURL: thumb,
		})
	}
	for _, o := range opts {
		out.Options = append(out.Options, DemandOption{Slug: o.Slug, Name: names.product(o.Slug), Kind: o.Kind, Value: o.Value, Visits: int(o.Visits), ThumbURL: thumbs[o.Slug]})
	}
	return out, nil
}

// Audience splits the visits of a range by one thing about them, up to a year (visits are kept for good; the product
// opens and joins in each group only reach back six months, as raw events do).
func (s *Service) Audience(ctx context.Context, from, to, by string) (Audience, error) {
	if !audienceBy[by] {
		return Audience{}, invalid(map[string]string{"by": "Use source, campaign, city, device, side, hour or weekday."})
	}
	f, t, err := s.dayRange(from, to)
	if err != nil {
		return Audience{}, err
	}
	rows, err := s.q.DemandAudience(ctx, dbq.DemandAudienceParams{By: by, FromAt: f, ToAt: t})
	if err != nil {
		return Audience{}, fmt.Errorf("split the audience: %w", err)
	}
	tops, err := s.q.DemandAudienceTop(ctx, dbq.DemandAudienceTopParams{By: by, FromAt: f, ToAt: t})
	if err != nil {
		return Audience{}, fmt.Errorf("find each group's top product: %w", err)
	}
	names, err := s.loadNames(ctx)
	if err != nil {
		return Audience{}, err
	}
	return Audience{By: by, Threshold: Threshold, Rows: audienceRows(by, rows, tops, names)}, nil
}

// audienceRows names each group and adds its top product. Hours and days of the week come in their own order with
// every one present, so a quiet hour shows as a quiet hour.
func audienceRows(by string, rows []dbq.DemandAudienceRow, tops []dbq.DemandAudienceTopRow, names Names) []AudienceRow {
	top := make(map[string]*TopProduct, len(tops))
	for _, t := range tops {
		top[t.Key] = &TopProduct{Slug: t.Slug, Name: names.product(t.Slug), Visits: int(t.Visits)}
	}
	row := func(key string, r dbq.DemandAudienceRow) AudienceRow {
		return AudienceRow{Key: key, Label: audienceLabel(by, key), Visits: int(r.Visits), ProductVisits: int(r.ProductVisits), Joins: int(r.Joins), TopProduct: top[key]}
	}
	var keys []string
	switch by {
	case "hour":
		for h := range 24 {
			keys = append(keys, strconv.Itoa(h))
		}
	case "weekday":
		for d := 1; d <= 7; d++ {
			keys = append(keys, strconv.Itoa(d))
		}
	}
	if keys == nil {
		out := make([]AudienceRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, row(r.Key, r))
		}
		return out
	}
	byKey := make(map[string]dbq.DemandAudienceRow, len(rows))
	for _, r := range rows {
		byKey[r.Key] = r
	}
	out := make([]AudienceRow, 0, len(keys))
	for _, k := range keys {
		out = append(out, row(k, byKey[k]))
	}
	return out
}

var weekdays = [...]string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}

// sideWords name the four ways a visit can stand between the two sides of the store. Each visit is in one.
var sideWords = map[string]string{"men": "Men only", "women": "Women only", "both": "Both sides", "none": "Neither side"}

// audienceLabel says a group's key in plain words: "Instagram", "Not tagged", "7 PM", "Saturday".
func audienceLabel(by, key string) string {
	switch by {
	case "source":
		return upperFirst(SourceLabel(key, ""))
	case "campaign", "city", "device":
		if key == "" {
			if by == "campaign" {
				return "Not tagged"
			}
			return "Not known"
		}
		if by == "device" {
			return upperFirst(key)
		}
		return key
	case "side":
		if w := sideWords[key]; w != "" {
			return w
		}
	case "hour":
		h, err := strconv.Atoi(key)
		if err != nil || h < 0 || h > 23 {
			return key
		}
		return time.Date(2026, 1, 1, h, 0, 0, 0, time.UTC).Format("3 PM")
	case "weekday":
		d, err := strconv.Atoi(key)
		if err != nil || d < 1 || d > 7 {
			return key
		}
		return weekdays[d-1]
	}
	return key
}

// Today is the dashboard's cards: who is on the store now, and today's visitors, list joins and top product. It
// counts today the way the board does, so the two agree.
func (s *Service) Today(ctx context.Context) (Today, error) {
	f, t, err := s.dayRange("", "")
	if err != nil {
		return Today{}, err
	}
	live, err := s.q.AnalyticsLiveCount(ctx, s.now().Add(-nowWindow))
	if err != nil {
		return Today{}, fmt.Errorf("count live visits: %w", err)
	}
	visitors, err := s.q.DemandVisitors(ctx, dbq.DemandVisitorsParams{FromAt: f, ToAt: t})
	if err != nil {
		return Today{}, fmt.Errorf("count today's visitors: %w", err)
	}
	tot, err := s.q.DemandTotals(ctx, dbq.DemandTotalsParams{FromAt: f, ToAt: t})
	if err != nil {
		return Today{}, fmt.Errorf("count today's joins: %w", err)
	}
	top, err := s.q.DemandTopProduct(ctx, dbq.DemandTopProductParams{FromAt: f, ToAt: t})
	if err != nil {
		return Today{}, fmt.Errorf("find today's top product: %w", err)
	}
	out := Today{Live: int(live), Visitors: int(visitors), Joins: int(tot.Joins)}
	if len(top) > 0 && top[0].Visits > 0 {
		out.TopProduct = &TopProduct{Slug: top[0].Slug, Name: top[0].Name, Visits: int(top[0].Visits)}
	}
	return out, nil
}

// averageStars is the average to one decimal, or nil when there are no reviews to average.
func averageStars(n int64, avg float64) *float64 {
	if n == 0 {
		return nil
	}
	v := math.Round(avg*10) / 10
	return &v
}

// demandFilters words each filter choice and gives its store address, leaving out any the store would not have sent.
func demandFilters(rows []dbq.DemandFiltersRow) []DemandFilter {
	out := make([]DemandFilter, 0, len(rows))
	for _, r := range rows {
		label, q := filterChoice(r.Kind, r.Value)
		if label == "" {
			continue
		}
		out = append(out, DemandFilter{Kind: r.Kind, Label: label, Query: q.Encode(), Visits: int(r.Visits)})
	}
	return out
}

// filterChoice is one filter choice in words, like the sentences on Live say it, and as the store's query string.
func filterChoice(kind, value string) (string, url.Values) {
	q := url.Values{}
	switch kind {
	case "size":
		q.Set("size", value)
		return "Size " + clip(value, 30), q
	case "colour":
		q.Set("colour", value)
		return "Colour " + clip(value, 30), q
	case "state":
		if w := stateWords[value]; w != "" {
			q.Set("state", value)
			return upperFirst(w), q
		}
	case "offers":
		q.Set("offers", "1")
		return "Deals", q
	case "available":
		q.Set("available", "1")
		return "In stock", q
	case "discount":
		if d, ok := num(value); ok && d >= 1 && d <= 100 {
			q.Set("discount", strconv.Itoa(int(d)))
			return fmt.Sprintf("At least %d%% off", int(d)), q
		}
	case "price":
		lo, hi, _ := strings.Cut(value, "-")
		if w := priceRange(lo, hi); w != "" {
			for k, v := range map[string]string{"min_price": lo, "max_price": hi} {
				if n, ok := num(v); ok && n > 0 && n <= maxFilterRupees {
					q.Set(k, strconv.Itoa(int(n)))
				}
			}
			return upperFirst(w), q
		}
	}
	return "", nil
}
