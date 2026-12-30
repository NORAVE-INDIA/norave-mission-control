package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Windows of Live: who is on the store now, and how far back the feed reaches.
const (
	nowWindow  = 5 * time.Minute
	feedWindow = 60 * time.Minute
	feedSize   = 50 // lines in the live feed, as many as the screen shows
	namesTTL   = 30 * time.Second
	maxDays    = 400
	// funnelDays is how long the store keeps raw events (EventKeepDays in the store), so a longer range would cut
	// the later steps. Six months, decided 2026-12-02.
	funnelDays = 186
)

// tooLong is the refusal of a range longer than the steps are kept.
const tooLong = "Choose 6 months or less. The steps are kept for 6 months."

// overYear is the refusal of a range longer than maxDays, on the lists that keep a year.
const overYear = "Choose a range of a year or less."

// ist is the store's day: every range the screens ask for is whole days in this zone.
var ist = time.FixedZone("IST", 5*3600+30*60)

var (
	dayRe  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// Service reads the visits the store records.
type Service struct {
	db       auth.DB
	q        *dbq.Queries
	now      func() time.Time
	storeKey []byte // STORE_SECRETS_KEY, for the team device key; nil when the Vault is not set up
	storeURL string // the store's public address, for team device links
	// mediaBase is the public address of product photos, for the Demand charts; "" shows none.
	mediaBase string

	mu       sync.Mutex
	names    Names
	namesAt  time.Time
	namesSet bool
}

// NewService builds the service. A nil now uses time.Now. storeKey and storeURL are only needed for team devices.
func NewService(d auth.DB, storeKey []byte, storeURL string, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), now: now, storeKey: storeKey, storeURL: strings.TrimRight(storeURL, "/")}
}

// WithMedia sets the public address of product photos, so Demand can show them.
func (s *Service) WithMedia(base string) *Service {
	s.mediaBase = base
	return s
}

// thumbWidth is the photo width the Demand charts ask for: small, they are shown at most a few hundred wide.
const thumbWidth = 320

// Visit is one visit as every screen shows it.
type Visit struct {
	ID               string    `json:"id"`
	StartedAt        time.Time `json:"started_at"`
	LastAt           time.Time `json:"last_at"`
	Source           string    `json:"source"`
	Campaign         string    `json:"campaign"`
	City             string    `json:"city"`
	Region           string    `json:"region"`
	Device           string    `json:"device"`
	LandingPath      string    `json:"landing_path"`
	LastPath         string    `json:"last_path"`
	Pages            int       `json:"pages"`
	ReturningVisitor bool      `json:"returning_visitor"`
	Consent          bool      `json:"consent"`
	Seconds          int       `json:"seconds"`
	// Side is which side of the store it opened (H7b): men, women, both, or "" for neither.
	Side string `json:"side"`
}

// Feed is one line of the live feed.
type Feed struct {
	At      time.Time `json:"at"`
	VisitID string    `json:"visit_id"`
	Text    string    `json:"text"`
}

// LiveView is the answer of GET /analytics/live.
type LiveView struct {
	Now    int     `json:"now"`
	Visits []Visit `json:"visits"`
	Feed   []Feed  `json:"feed"`
}

// VisitList is the answer of GET /analytics/visits.
type VisitList struct {
	Visits []Visit `json:"visits"`
	Total  int     `json:"total"`
}

// TimelineEvent is one step of a visit.
type TimelineEvent struct {
	At   time.Time `json:"at"`
	Name string    `json:"name"`
	Text string    `json:"text"`
}

// VisitDetail is the answer of GET /analytics/visits/{id}.
type VisitDetail struct {
	Visit  Visit           `json:"visit"`
	Events []TimelineEvent `json:"events"`
}

// FunnelStep is one step of the funnel.
type FunnelStep struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// FunnelCollection is the funnel of one collection.
type FunnelCollection struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Visits   int    `json:"visits"`
	Products int    `json:"products"`
	Sizes    int    `json:"sizes"`
}

// Funnel is the answer of GET /analytics/funnel.
type Funnel struct {
	Steps       []FunnelStep       `json:"steps"`
	Collections []FunnelCollection `json:"collections"`
}

// Filter is what the visitors list is asked for.
type Filter struct {
	From, To string // YYYY-MM-DD in IST, "" for today
	Source   string
	Device   string
	Did      string // one thing of the season (deeds), "" for every visit
	Side     string // men, women, both or none (sides), "" for every visit
	Page     int
	Size     int
}

// deeds are what the visitors list can be narrowed to (W6): the event, and what it must carry.
var deeds = map[string]struct{ name, props string }{
	"midnight_seen":    {"midnight", `{"step": "seen"}`},
	"midnight_skipped": {"midnight", `{"step": "skipped"}`},
}

// sides are what visits can be narrowed to by the side of the store they opened (H7b). A visit that opened both is on
// the men's list and the women's list, as it counts in both numbers.
var sides = map[string][]string{
	"men":   {"men", "both"},
	"women": {"women", "both"},
	"both":  {"both"},
	"none":  {"none"},
}

const badSide = "Use men, women, both or none."

func invalid(fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: fields}
}

// dayRange turns two IST days into the moments the range starts and ends (the end is the start of the day after).
func (s *Service) dayRange(from, to string) (time.Time, time.Time, error) {
	today := s.now().In(ist).Format("2006-01-02")
	if from == "" {
		from = today
	}
	if to == "" {
		to = today
	}
	bad := map[string]string{}
	parse := func(field, v string) time.Time {
		if !dayRe.MatchString(v) {
			bad[field] = "Use a day like 2026-11-15."
			return time.Time{}
		}
		t, err := time.ParseInLocation("2006-01-02", v, ist)
		if err != nil {
			bad[field] = "Use a day like 2026-11-15."
		}
		return t
	}
	f, t := parse("from", from), parse("to", to)
	if len(bad) == 0 && t.Before(f) {
		bad["to"] = "The last day cannot be before the first day."
	}
	if len(bad) == 0 && t.Sub(f) > maxDays*24*time.Hour {
		bad["to"] = overYear
	}
	if len(bad) > 0 {
		return time.Time{}, time.Time{}, invalid(bad)
	}
	return f, t.AddDate(0, 0, 1), nil
}

func tm(t pgtype.Timestamptz) time.Time { return t.Time.UTC() }

type visitRow struct {
	ID                                     string
	StartedAt, LastAt                      pgtype.Timestamptz
	Source, Campaign, City, Region, Device string
	LandingPath, LastPath                  string
	Pages                                  int32
	ReturningVisitor, Consent              bool
	Side                                   string
}

func visitOf(r visitRow) Visit {
	secs := int(r.LastAt.Time.Sub(r.StartedAt.Time).Seconds())
	if secs < 0 {
		secs = 0
	}
	return Visit{
		ID: r.ID, StartedAt: tm(r.StartedAt), LastAt: tm(r.LastAt), Source: r.Source, Campaign: r.Campaign, City: r.City,
		Region: r.Region, Device: r.Device, LandingPath: r.LandingPath, LastPath: r.LastPath, Pages: int(r.Pages),
		ReturningVisitor: r.ReturningVisitor, Consent: r.Consent, Seconds: secs, Side: r.Side,
	}
}

// loadNames reads the names of products, collections and content pages, kept for 30 seconds because Live asks
// every few seconds.
func (s *Service) loadNames(ctx context.Context) (Names, error) {
	s.mu.Lock()
	if s.namesSet && s.now().Sub(s.namesAt) < namesTTL {
		n := s.names
		s.mu.Unlock()
		return n, nil
	}
	s.mu.Unlock()
	n := Names{Products: map[string]string{}, Collections: map[string]string{}, Pages: map[string]string{}}
	prods, err := s.q.AnalyticsProductNames(ctx)
	if err != nil {
		return n, fmt.Errorf("read product names: %w", err)
	}
	for _, p := range prods {
		n.Products[p.Slug] = p.Name
	}
	cols, err := s.q.AnalyticsCollectionNames(ctx)
	if err != nil {
		return n, fmt.Errorf("read collection names: %w", err)
	}
	for _, c := range cols {
		n.Collections[c.Slug] = c.Name
	}
	pub, err := s.q.GetPublishedSite(ctx)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return n, fmt.Errorf("read page titles: %w", err)
	default:
		var doc struct {
			Pages struct {
				List []struct {
					Slug  string `json:"slug"`
					Title string `json:"title"`
				} `json:"list"`
			} `json:"pages"`
		}
		if json.Unmarshal(pub.Payload, &doc) == nil {
			for _, p := range doc.Pages.List {
				n.Pages[p.Slug] = p.Title
			}
		}
	}
	s.mu.Lock()
	s.names, s.namesAt, s.namesSet = n, s.now(), true
	s.mu.Unlock()
	return n, nil
}

// Live is who is on the store now and what they are doing, with every order moment of the same hour (S9a-4b).
// money is whether the caller may see amounts (money.view).
func (s *Service) Live(ctx context.Context, money bool) (LiveView, error) {
	now := s.now()
	out := LiveView{Visits: []Visit{}, Feed: []Feed{}}
	n, err := s.q.AnalyticsLiveCount(ctx, now.Add(-nowWindow))
	if err != nil {
		return out, fmt.Errorf("count live visits: %w", err)
	}
	out.Now = int(n)
	rows, err := s.q.AnalyticsLiveVisits(ctx, now.Add(-nowWindow))
	if err != nil {
		return out, fmt.Errorf("read live visits: %w", err)
	}
	for _, r := range rows {
		out.Visits = append(out.Visits, visitOf(visitRow(r)))
	}
	feed, err := s.q.AnalyticsLiveFeed(ctx, now.Add(-feedWindow))
	if err != nil {
		return out, fmt.Errorf("read live feed: %w", err)
	}
	names, err := s.loadNames(ctx)
	if err != nil {
		return out, err
	}
	lines := make([]line, 0, len(feed))
	for _, f := range feed {
		who := Who{City: f.City, Source: f.Source, Campaign: f.Campaign, Returning: f.ReturningVisitor}
		if text, ok := names.Feed(who, Event{Name: f.Name, Path: f.Path, Props: decodeProps(f.Props)}); ok {
			lines = append(lines, line{At: tm(f.OccurredAt), Visit: f.VisitID, Text: text})
		}
	}
	// The order lines are an addition: when they cannot be read, the shoppers' lines still show.
	orderLines, err := s.orderLines(ctx, now.Add(-feedWindow), money)
	if err != nil {
		slog.WarnContext(ctx, "Live could not read the order moments, showing the shoppers only", "error", err)
	}
	for _, l := range newestFirst(append(dedupe(lines), orderLines...), feedSize) {
		out.Feed = append(out.Feed, Feed{At: l.At, VisitID: l.Visit, Text: l.Text})
	}
	return out, nil
}

// List is the visits of a range of days, newest first.
func (s *Service) List(ctx context.Context, f Filter) (VisitList, error) {
	from, to, err := s.dayRange(f.From, f.To)
	if err != nil {
		return VisitList{}, err
	}
	bad := map[string]string{}
	if f.Device != "" && f.Device != "phone" && f.Device != "tablet" && f.Device != "computer" {
		bad["device"] = "Use phone, tablet or computer."
	}
	if len(f.Source) > 60 {
		bad["source"] = "That source is too long."
	}
	deed, known := deeds[f.Did]
	if f.Did != "" && !known {
		bad["did"] = "Use midnight_seen or midnight_skipped."
	}
	if f.Side != "" && sides[f.Side] == nil {
		bad["side"] = badSide
	}
	if len(bad) > 0 {
		return VisitList{}, invalid(bad)
	}
	var source, device, did *string
	var didProps []byte
	if f.Source != "" {
		source = &f.Source
	}
	if f.Device != "" {
		device = &f.Device
	}
	if known {
		did, didProps = &deed.name, []byte(deed.props)
	}
	total, err := s.q.AnalyticsCountVisits(ctx, dbq.AnalyticsCountVisitsParams{FromAt: from, ToAt: to, Source: source, Device: device, Sides: sides[f.Side], Did: did, DidProps: didProps})
	if err != nil {
		return VisitList{}, fmt.Errorf("count visits: %w", err)
	}
	rows, err := s.q.AnalyticsListVisits(ctx, dbq.AnalyticsListVisitsParams{
		FromAt: from, ToAt: to, Source: source, Device: device, Sides: sides[f.Side], Did: did, DidProps: didProps, PageSize: int32(f.Size), PageOffset: int32((f.Page - 1) * f.Size), //nolint:gosec // checked by the handler
	})
	if err != nil {
		return VisitList{}, fmt.Errorf("read visits: %w", err)
	}
	out := VisitList{Visits: make([]Visit, 0, len(rows)), Total: int(total)}
	for _, r := range rows {
		out.Visits = append(out.Visits, visitOf(visitRow(r)))
	}
	return out, nil
}

// Get is one visit with everything the shopper did in it, oldest first.
func (s *Service) Get(ctx context.Context, id string) (VisitDetail, error) {
	notFound := &httpapi.Problem{Status: http.StatusNotFound, Code: "VISIT_NOT_FOUND", Message: "That visit is not in the list."}
	if !uuidRe.MatchString(id) {
		return VisitDetail{}, notFound
	}
	row, err := s.q.AnalyticsGetVisit(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return VisitDetail{}, notFound
	}
	if err != nil {
		return VisitDetail{}, fmt.Errorf("read visit: %w", err)
	}
	evs, err := s.q.AnalyticsVisitEvents(ctx, id)
	if err != nil {
		return VisitDetail{}, fmt.Errorf("read visit events: %w", err)
	}
	names, err := s.loadNames(ctx)
	if err != nil {
		return VisitDetail{}, err
	}
	lines := make([]line, 0, len(evs))
	nameOf := make([]string, 0, len(evs))
	for _, e := range evs {
		if text, ok := names.Timeline(Event{Name: e.Name, Path: e.Path, Props: decodeProps(e.Props)}); ok {
			lines = append(lines, line{At: tm(e.OccurredAt), Text: text})
			nameOf = append(nameOf, e.Name)
		}
	}
	out := VisitDetail{Visit: visitOf(visitRow(row)), Events: []TimelineEvent{}}
	kept := dedupeIdx(lines)
	for _, i := range kept {
		out.Events = append(out.Events, TimelineEvent{At: lines[i].At, Name: nameOf[i], Text: lines[i].Text})
	}
	return out, nil
}

// Funnel counts the visits that reached each step in a range of days, overall and per collection: every visit, or
// only those of one side of the store.
func (s *Service) Funnel(ctx context.Context, from, to, side string) (Funnel, error) {
	if side != "" && sides[side] == nil {
		return Funnel{}, invalid(map[string]string{"side": badSide})
	}
	f, t, err := s.demandRange(from, to)
	if err != nil {
		return Funnel{}, err
	}
	row, err := s.q.AnalyticsFunnel(ctx, dbq.AnalyticsFunnelParams{FromAt: f, ToAt: t, Sides: sides[side]})
	if err != nil {
		return Funnel{}, fmt.Errorf("count the funnel: %w", err)
	}
	cols, err := s.q.AnalyticsFunnelCollections(ctx, dbq.AnalyticsFunnelCollectionsParams{FromAt: f, ToAt: t, Sides: sides[side]})
	if err != nil {
		return Funnel{}, fmt.Errorf("count the funnel by collection: %w", err)
	}
	names, err := s.loadNames(ctx)
	if err != nil {
		return Funnel{}, err
	}
	out := Funnel{
		Steps: []FunnelStep{
			{"visits", "Visits", int(row.Visits)},
			{"collection", "Opened a collection or the shop", int(row.Collections)},
			{"product", "Opened a product", int(row.Products)},
			{"size", "Picked a size", int(row.Sizes)},
			{"bag", "Joined a list or added to the bag", int(row.Bag)},
			{"checkout", "Opened checkout", int(row.Checkout)},
			{"paid", "Paid for an order", int(row.Paid)},
		},
		Collections: make([]FunnelCollection, 0, len(cols)),
	}
	for _, c := range cols {
		name := names.collection(c.Slug)
		if c.Slug == "/shop" {
			name = "The shop page"
		}
		out.Collections = append(out.Collections, FunnelCollection{Slug: c.Slug, Name: name, Visits: int(c.Visits), Products: int(c.Products), Sizes: int(c.Sizes)})
	}
	return out, nil
}
