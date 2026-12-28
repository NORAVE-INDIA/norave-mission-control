package campaigns

// Journeys (Phase 15, step 15f): emails that go on their own. Each is switched on or off (owners and admins,
// campaigns.send) and has its own words and wait (campaigns.edit); journeys_run.go finds who is due on every tick and
// hands their email to the store, which checks every rule of 15a when it sends. Plan:
// norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md 10.11.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The journeys, in the order the screen shows them.
const (
	JourneyBatchOpening = "batch_opening"
	JourneyBackInSize   = "back_in_size"
	JourneyCheckoutLeft = "checkout_left"
	JourneyWinBack      = "win_back"
	// JourneyReviewRequest asks a buyer for a review some days after delivery (Phase 8d).
	JourneyReviewRequest = "review_request"
	// Alerts the store promised (G3): a sold out size or piece can be bought, a saved piece costs less, a birthday.
	JourneyBackInStock = "back_in_stock"
	JourneySavedLess   = "saved_less"
	JourneyBirthday    = "birthday"
	// JourneyWelcome greets a person who made an account (G5).
	JourneyWelcome = "welcome"
)

// The store's channels a journey email goes out on: who may get it is checked against that yes when it is sent.
const (
	channelNewBatches = "new_batches"
	channelList       = "list"
	channelReviews    = "reviews"
	channelBirthday   = "birthday"
)

// noSwitch is what a person who may not switch a journey reads, next to the switch and from the server.
const noSwitch = "Only owners and admins switch journeys on or off."

// journeyDef is a journey's fixed facts: what starts it, who it may reach, its words to start from.
type journeyDef struct {
	Kind  string
	Title string
	When  string
	Who   string
	// Channel is the yes the store checks when it sends.
	Channel string
	// Code is the campaign code its links carry (utm_campaign).
	Code string
	// CampaignID groups the journey's emails at the store (its campaign_id); fixed, never a real campaign.
	CampaignID string
	// Batch journeys start when a product's batch opens: they fill in {product} and {batch} and open the product's page.
	Batch bool
	// Review is the review request: it fills in {product} (the first piece left to review) and opens the buyer's order.
	Review bool
	// Piece journeys are about one product: they fill in {product} and open its page.
	Piece bool
	// MinWait and MaxWait bound the wait in hours; both 0 means the email goes at once.
	MinWait, MaxWait int
	// Days says the wait is shown and typed in days.
	Days     bool
	Defaults EmailInput
}

var journeyDefs = []journeyDef{
	{Kind: JourneyBatchOpening, Title: "Batch opening", When: "A product's batch opens", Who: "The Every new batch list",
		Channel: channelNewBatches, Code: "batch-opening", CampaignID: "0f1a7c2e-15f0-4a00-8000-000000000001", Batch: true,
		Defaults: EmailInput{Subject: "{batch} of {product} is open",
			Body:        "{first_name},\n\n{batch} of {product} is open for pre-order. Every piece is made in a small batch and finished by hand, so the places are few.\n\nReserve yours before the batch closes.",
			ButtonLabel: "Reserve yours"}},
	{Kind: JourneyBackInSize, Title: "Back for your size", When: "A product's batch opens", Who: "That product's Notify me list",
		Channel: channelList, Code: "back-in-size", CampaignID: "0f1a7c2e-15f0-4a00-8000-000000000002", Batch: true,
		Defaults: EmailInput{Subject: "{product} is back",
			Body:        "{first_name},\n\nYou asked us to tell you when {product} came back. {batch} is open now, and your size can be reserved.\n\nThe places in a batch are few, so we wanted you to hear first.",
			ButtonLabel: "Reserve your size"}},
	{Kind: JourneyBackInStock, Title: "Back in stock", When: "A sold out size or piece can be bought again", Who: "People who asked to be told about it",
		Channel: channelList, Code: "back-in-stock", CampaignID: "0f1a7c2e-15f0-4a00-8000-000000000006", Piece: true,
		Defaults: EmailInput{Subject: "{product} is here",
			Body:        "{first_name},\n\nYou asked us to tell you when {product} came in. It is here now and ready to send.\n\nWe keep only a few of each, so we wanted you to hear first.",
			ButtonLabel: "See the piece"}},
	{Kind: JourneySavedLess, Title: "A saved piece costs less", When: "The price of a piece comes down", Who: "People who saved it, if they said yes to offers",
		Channel: channelOffers, Code: "saved-piece", CampaignID: "0f1a7c2e-15f0-4a00-8000-000000000007", Piece: true,
		Defaults: EmailInput{Subject: "{product} costs less now",
			Body:        "{first_name},\n\nYou saved {product}, and its price has come down.\n\nIf it is still on your mind, it is waiting for you.",
			ButtonLabel: "See the piece"}},
	{Kind: JourneyBirthday, Title: "Birthday note", When: "It is their birthday", Who: "People who gave us their birthday",
		Channel: channelBirthday, Code: "birthday", CampaignID: "0f1a7c2e-15f0-4a00-8000-000000000008",
		Defaults: EmailInput{Subject: "Happy birthday from NORAVÉ",
			Body:        "{first_name},\n\nHappy birthday. We hope the day is a good one, spent with the people you like best.\n\nThank you for being with us.",
			ButtonLabel: "Visit the store", ButtonPath: "/"}},
	{Kind: JourneyWelcome, Title: "Welcome", When: "Someone makes an account", Who: "That person, if they said yes to offers",
		Channel: channelOffers, Code: "welcome", CampaignID: "0f1a7c2e-15f0-4a00-8000-000000000009", MinWait: 1, MaxWait: 72,
		Defaults: EmailInput{Subject: "Welcome to NORAVÉ",
			Body:        "{first_name},\n\nWelcome to NORAVÉ. Our pieces are made in small batches and finished by hand, to be worn for years.\n\nTake your time and look around. When a question comes up about size or care, the Contact page reaches a person.",
			ButtonLabel: "See the pieces", ButtonPath: "/shop"}},
	{Kind: JourneyCheckoutLeft, Title: "Checkout left behind", When: "An order is left unpaid", Who: "That person, if they said yes to offers",
		Channel: channelOffers, Code: "checkout-reminder", CampaignID: "0f1a7c2e-15f0-4a00-8000-000000000003", MinWait: 1, MaxWait: 72,
		Defaults: EmailInput{Subject: "Your pieces are still waiting",
			Body:        "{first_name},\n\nYou left a few pieces at checkout. Every batch is small, so they are not kept for long.\n\nWhenever you are ready, your bag is where you left it.",
			ButtonLabel: "Return to your bag", ButtonPath: "/checkout"}},
	{Kind: JourneyWinBack, Title: "Win back", When: "A buyer's last order was a while ago", Who: "That person, if they said yes to offers",
		Channel: channelOffers, Code: "win-back", CampaignID: "0f1a7c2e-15f0-4a00-8000-000000000004", MinWait: 30 * 24, MaxWait: 365 * 24, Days: true,
		Defaults: EmailInput{Subject: "Something new at NORAVÉ",
			Body:        "{first_name},\n\nIt has been a while. New pieces have come in since your last order, each made in a small batch and finished by hand.\n\nWe would be glad to see you again.",
			ButtonLabel: "See what is new", ButtonPath: "/shop"}},
	{Kind: JourneyReviewRequest, Title: "Asks for a review", When: "An order was delivered", Who: "That buyer, unless they said no to review requests",
		Channel: channelReviews, Code: "review-request", CampaignID: "0f1a7c2e-15f0-4a00-8000-000000000005", Review: true,
		MinWait: 3 * 24, MaxWait: 30 * 24, Days: true,
		Defaults: EmailInput{Subject: "Your thoughts on {product}",
			Body:        "{first_name},\n\n{product} has been with you a few days now. We would like to know how it fits and feels.\n\nA few words from you help the next person choose their size, and they help us make the next batch better.",
			ButtonLabel: "Write a review"}},
}

func defOf(kind string) (journeyDef, bool) {
	for _, d := range journeyDefs {
		if d.Kind == kind {
			return d, true
		}
	}
	return journeyDef{}, false
}

// details are what a journey's words may fill in.
func (d journeyDef) details() []string {
	switch {
	case d.Batch:
		return []string{"first_name", "product", "batch"}
	case d.Review, d.Piece:
		return []string{"first_name", "product"}
	}
	return firstName
}

// Samples fill the details of the journeys that name a product in a preview and a test; the review request's
// button opens the buyer's orders there, as no order is named.
const (
	sampleProduct = "The Ranger"
	sampleBatch   = "Batch 02"
	sampleOrders  = "/account/orders"
)

// batchLabel is how a batch is named in an email.
func batchLabel(n int32) string { return fmt.Sprintf("Batch %02d", n) }

// pieceName is a product as an email names it, with the size and colour a person asked for: "The Ranger in Black, size
// M". A size that already says it is one ("One size") adds nothing.
func pieceName(name, size, colour string) string {
	var of []string
	if colour != "" {
		of = append(of, colour)
	}
	if size != "" && !strings.Contains(strings.ToLower(size), "size") {
		of = append(of, "size "+size)
	}
	if len(of) == 0 {
		return name
	}
	return name + " in " + strings.Join(of, ", ")
}

// fill puts a product and batch into a batch or piece journey's words, and the product and the order's page into the
// review request's (page is the product's slug, or the order's page for the review request); other words are returned
// as they are.
func (d journeyDef) fill(in EmailInput, product, batch, page string) EmailInput {
	if d.Review {
		r := strings.NewReplacer("{product}", product)
		in.Subject, in.Body = fit(r.Replace(in.Subject), MaxSubject), fit(r.Replace(in.Body), MaxBody)
		in.ButtonPath = sampleOrders
		if page != "" {
			in.ButtonPath = page
		}
		return in
	}
	if !d.Batch && !d.Piece {
		return in
	}
	r := strings.NewReplacer("{product}", product, "{batch}", batch)
	// A long product name can carry words saved within the limits past them, and the store refuses those: cut to fit.
	in.Subject, in.Body = fit(r.Replace(in.Subject), MaxSubject), fit(r.Replace(in.Body), MaxBody)
	in.ButtonPath = "/shop"
	if page != "" {
		in.ButtonPath = "/products/" + page
	}
	return in
}

// fit cuts s to at most max letters, ending in "…" when cut.
func fit(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:limit-1])) + "…"
}

// check cleans a journey's words: the batch and piece journeys' button opens the product's page and the review request's the
// buyer's order, so their page is not typed.
func (d journeyDef) check(in EmailInput) (EmailInput, map[string]string) {
	fixed := d.Batch || d.Review || d.Piece
	if fixed {
		in.ButtonPath = "/shop"
	}
	out, bad := checkEmailWith(in, d.details())
	if fixed {
		out.ButtonPath = ""
		if out.ButtonLabel == "" && bad["button_label"] == "" {
			bad["button_label"] = "Name the button. It opens " + d.opens() + "."
		}
		delete(bad, "button_path")
	}
	return out, bad
}

// opens is the page a journey's button opens when it is not typed.
func (d journeyDef) opens() string {
	if d.Review {
		return "the buyer's order, where they write the review"
	}
	return "the product's page"
}

// Journey is one journey as the screen shows it.
type Journey struct {
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	When      string     `json:"when"`
	Who       string     `json:"who"`
	On        bool       `json:"on"`
	OnSince   *time.Time `json:"on_since"`
	WaitHours int        `json:"wait_hours"`
	MinWait   int        `json:"min_wait"`
	MaxWait   int        `json:"max_wait"`
	WaitDays  bool       `json:"wait_days"`
	// Batch says the words may use {product} and {batch} and the button opens the product's page.
	Batch bool `json:"batch"`
	// Review says the words may use {product} and the button opens the buyer's order (the review request).
	Review bool `json:"review"`
	// Piece says the words may use {product} and the button opens the product's page.
	Piece     bool       `json:"piece"`
	Words     EmailInput `json:"words"`
	Defaults  EmailInput `json:"defaults"`
	Sent      int        `json:"sent"`
	Waiting   int        `json:"waiting"`
	Unsubbed  int        `json:"unsubscribed"`
	UpdatedBy string     `json:"updated_by"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// Journeys is the Journeys tab.
type Journeys struct {
	Items      []Journey `json:"items"`
	DailyShare int       `json:"daily_share"`
	TeamOnly   bool      `json:"team_only"`
	CanEdit    bool      `json:"can_edit"`
	CanSwitch  bool      `json:"can_switch"`
}

// JourneyInput is a journey's words and wait as saved.
type JourneyInput struct {
	EmailInput
	WaitHours int `json:"wait_hours" validate:"min=0,max=100000"`
	// Seen is the journey's updated_at when the screen read it: a save over a newer change is turned down.
	Seen time.Time `json:"updated_at" validate:"required"`
}

var errNoJourney = problem(http.StatusNotFound, "NOT_FOUND", "There is no such journey.", nil)

func str(p *string, fallback string) string {
	if p == nil {
		return fallback
	}
	return *p
}

// wordsOf are a journey's words, its defaults where nobody changed them.
func wordsOf(d journeyDef, r dbq.ContentJourney) EmailInput {
	return EmailInput{Subject: str(r.Subject, d.Defaults.Subject), Body: str(r.Body, d.Defaults.Body),
		ButtonLabel: str(r.ButtonLabel, d.Defaults.ButtonLabel), ButtonPath: str(r.ButtonPath, d.Defaults.ButtonPath)}
}

// Journeys answers every journey with what its emails did in the last 30 days.
func (s *Service) Journeys(ctx context.Context, a Actor) (Journeys, error) {
	if !s.mayView(a) {
		return Journeys{}, forbidden("Your role does not see campaigns.")
	}
	rows, err := s.q.Journeys(ctx)
	if err != nil {
		return Journeys{}, fmt.Errorf("read journeys: %w", err)
	}
	counts, err := s.q.JourneyCounts(ctx)
	if err != nil {
		return Journeys{}, fmt.Errorf("count journey emails: %w", err)
	}
	out := Journeys{Items: []Journey{}, DailyShare: DailyShare, TeamOnly: !s.everyone, CanEdit: s.mayEdit(a), CanSwitch: s.maySend(a)}
	for _, r := range rows {
		d, ok := defOf(r.Kind)
		if !ok {
			continue
		}
		j := Journey{Kind: d.Kind, Title: d.Title, When: d.When, Who: d.Who, On: r.IsOn, OnSince: r.OnSince, WaitHours: int(r.WaitHours),
			MinWait: d.MinWait, MaxWait: d.MaxWait, WaitDays: d.Days, Batch: d.Batch, Review: d.Review, Piece: d.Piece, Words: wordsOf(d, r), Defaults: d.Defaults,
			UpdatedBy: str(r.UpdatedByName, ""), UpdatedAt: r.UpdatedAt.UTC()}
		for _, c := range counts {
			if c.Kind == r.Kind {
				j.Sent, j.Waiting, j.Unsubbed = int(c.Sent), int(c.Waiting), int(c.Unsubscribed)
			}
		}
		out.Items = append(out.Items, j)
	}
	return out, nil
}

// lockJourney reads a journey for a change, or answers that there is none.
func lockJourney(ctx context.Context, q *dbq.Queries, kind string) (journeyDef, dbq.ContentJourney, error) {
	d, ok := defOf(kind)
	if !ok {
		return journeyDef{}, dbq.ContentJourney{}, errNoJourney
	}
	r, err := q.LockJourney(ctx, kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return journeyDef{}, dbq.ContentJourney{}, errNoJourney
	}
	return d, r, err
}

// SwitchJourney switches a journey on or off. Switched on, it starts with batches opened and orders left from now on,
// so nothing goes for what happened while it was off.
func (s *Service) SwitchJourney(ctx context.Context, a Actor, kind string, on bool) (Journeys, error) {
	if !s.maySend(a) {
		return Journeys{}, forbidden(noSwitch)
	}
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		d, r, err := lockJourney(ctx, q, kind)
		if err != nil || r.IsOn == on {
			return err
		}
		if err := q.SwitchJourney(ctx, dbq.SwitchJourneyParams{IsOn: on, UpdatedByName: &a.Name, Kind: kind}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionCampaignJourneySwitched,
			Entity: audit.EntityJourney, EntityID: kind, Before: map[string]any{"title": d.Title, "on": r.IsOn}, After: map[string]any{"title": d.Title, "on": on}})
	})
	if err != nil {
		return Journeys{}, err
	}
	return s.Journeys(ctx, a)
}

// nilIfSame keeps NULL for words that are the default, so a new default reaches them.
func nilIfSame(v, def string) *string {
	if v == def {
		return nil
	}
	return &v
}

// errJourneyStale turns down a save over a change someone made after the screen read the journey.
var errJourneyStale = problem(http.StatusConflict, "STALE_VERSION", "Someone changed this journey since the page opened. Refresh to see their change.", nil)

// SaveJourney saves a journey's words and wait.
func (s *Service) SaveJourney(ctx context.Context, a Actor, kind string, in JourneyInput) (Journeys, error) {
	if !s.mayEdit(a) {
		return Journeys{}, forbidden(noEdit)
	}
	d, ok := defOf(kind)
	if !ok {
		return Journeys{}, errNoJourney
	}
	words, bad := d.check(in.EmailInput)
	switch {
	case d.MaxWait == 0:
		in.WaitHours = 0
	case d.Days && in.WaitHours%24 != 0:
		bad["wait_hours"] = "Choose a whole number of days."
	case in.WaitHours < d.MinWait || in.WaitHours > d.MaxWait:
		bad["wait_hours"] = waitRange(d)
	}
	if len(bad) > 0 {
		return Journeys{}, invalid(bad)
	}
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		_, r, err := lockJourney(ctx, q, kind)
		if err != nil {
			return err
		}
		// The database keeps microseconds; the screen sends back what it was given.
		if !r.UpdatedAt.Round(time.Microsecond).Equal(in.Seen.Round(time.Microsecond)) {
			return errJourneyStale
		}
		before := wordsOf(d, r)
		p := dbq.SaveJourneyParams{WaitHours: int32(in.WaitHours), Subject: nilIfSame(words.Subject, d.Defaults.Subject), //nolint:gosec // checked above
			Body: nilIfSame(words.Body, d.Defaults.Body), ButtonLabel: nilIfSame(words.ButtonLabel, d.Defaults.ButtonLabel),
			ButtonPath: nilIfSame(words.ButtonPath, d.Defaults.ButtonPath), UpdatedByName: &a.Name, Kind: kind}
		if err := q.SaveJourney(ctx, p); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionCampaignJourneySaved,
			Entity: audit.EntityJourney, EntityID: kind,
			Before: map[string]any{"title": d.Title, "wait_hours": r.WaitHours, "subject": before.Subject, "body": before.Body, "button_label": before.ButtonLabel, "button_path": before.ButtonPath},
			After:  map[string]any{"title": d.Title, "wait_hours": in.WaitHours, "subject": words.Subject, "body": words.Body, "button_label": words.ButtonLabel, "button_path": words.ButtonPath}})
	})
	if err != nil {
		return Journeys{}, err
	}
	return s.Journeys(ctx, a)
}

func waitRange(d journeyDef) string {
	if d.Days {
		return fmt.Sprintf("Choose between %d and %d days.", d.MinWait/24, d.MaxWait/24)
	}
	return fmt.Sprintf("Choose between %d and %d hours.", d.MinWait, d.MaxWait)
}

// PreviewJourney shows a journey's email as shoppers get it, with a sample name, product and batch.
func (s *Service) PreviewJourney(ctx context.Context, a Actor, kind string, in EmailInput) (EmailPreview, error) {
	if !s.mayView(a) {
		return EmailPreview{}, forbidden("Your role does not see campaigns.")
	}
	d, ok := defOf(kind)
	if !ok {
		return EmailPreview{}, errNoJourney
	}
	words, bad := d.check(in)
	if len(bad) > 0 {
		return EmailPreview{}, invalid(bad)
	}
	return s.preview(ctx, d.Channel, d.Code, d.fill(words, sampleProduct, sampleBatch, ""), sampleName, picture{})
}

// TestJourney sends a journey's email to the member's own address, with their name and a sample product and batch,
// within the same five an hour as campaign tests.
func (s *Service) TestJourney(ctx context.Context, a Actor, kind string, in EmailInput) (TestResult, error) {
	if !s.mayEdit(a) {
		return TestResult{}, forbidden(noEdit)
	}
	d, ok := defOf(kind)
	if !ok {
		return TestResult{}, errNoJourney
	}
	words, bad := d.check(in)
	if len(bad) > 0 {
		return TestResult{}, invalid(bad)
	}
	return s.sendTest(ctx, a, d.Channel, d.Code, d.fill(words, sampleProduct, sampleBatch, ""), picture{}, audit.EntityJourney, kind, d.Title)
}
