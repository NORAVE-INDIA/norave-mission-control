// Package campaigns keeps NORAVÉ's campaigns (Phase 15, step 15b): a title, what it offers, its dates, the pieces it is
// about, a 16:9 thumbnail from the media library and the image prompt the Campaign image bot wrote. Every action is a
// service method with its permission and audit inside, so the MCP server can call it as the screens do. Emails, the
// audience and the discount follow in 15c and 15d. Plan: norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md
// section 10.7.
package campaigns

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/aiwrite"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// Limits of a campaign.
const (
	MaxTitle  = 80
	MaxOffer  = 300
	MaxPieces = 12
	MaxCode   = 60
)

// States a campaign is in, from its dates (IST days).
const (
	StateDraft     = "draft"
	StateScheduled = "scheduled"
	StateLive      = "live"
	StateEnded     = "ended"
)

// Actor is who is asking.
type Actor struct {
	ID   string
	Name string
	Role string
	// Email is the member's own address, where a test email goes.
	Email string
}

// Piece is a product the campaign is about.
type Piece struct {
	ProductID string  `json:"product_id"`
	Name      string  `json:"name"`
	Slug      string  `json:"slug"`
	Status    string  `json:"status"`
	ImageURL  *string `json:"image_url"`
}

// Discount is the redeem code a campaign names (15h). Its emails and links carry it only while Works: switched on,
// started and not ended. State says which: on, off, ended or not_started.
type Discount struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	State string `json:"state"`
	Works bool   `json:"works"`
}

// Campaign is a campaign on its card and, with Pieces and the prompt filled, in its sheet.
type Campaign struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Offer        string    `json:"offer"`
	Code         string    `json:"code"`
	StartsOn     *string   `json:"starts_on"` // 2026-12-24
	EndsOn       *string   `json:"ends_on"`
	State        string    `json:"state"`
	ThumbAssetID *string   `json:"thumb_asset_id"`
	ThumbURL     *string   `json:"thumb_url"`
	ThumbAlt     string    `json:"thumb_alt"`
	PieceCount   int       `json:"piece_count"`
	Pieces       []Piece   `json:"pieces"`
	ImagePrompt  string    `json:"image_prompt"`
	Discount     *Discount `json:"discount"`
	Version      int       `json:"version"`
	UpdatedAt    time.Time `json:"updated_at"`
	UpdatedBy    string    `json:"updated_by"`
	CanEdit      bool      `json:"can_edit"`
}

// List is the Campaigns page.
type List struct {
	Items   []Campaign `json:"items"`
	CanEdit bool       `json:"can_edit"`
}

// Input is a campaign as the sheet saves it, whole. Version is the one the sheet read (0 on create). An empty code on
// create is made from the title.
type Input struct {
	Version      int      `json:"version" validate:"min=0"`
	Title        string   `json:"title" validate:"max=400"`
	Offer        string   `json:"offer" validate:"max=2000"`
	Code         string   `json:"code" validate:"max=200"`
	StartsOn     string   `json:"starts_on" validate:"max=20"`
	EndsOn       string   `json:"ends_on" validate:"max=20"`
	ThumbAssetID string   `json:"thumb_asset_id" validate:"max=40"`
	ProductIDs   []string `json:"product_ids" validate:"max=50,dive,max=40"`
	// DiscountID is a redeem code from Discounts, "" for none (15h).
	DiscountID string `json:"discount_id" validate:"max=40"`
}

// Writer writes a campaign's image prompt (aiwrite.Writer).
type Writer interface {
	CampaignImagePrompt(ctx context.Context, f aiwrite.CampaignFacts) (aiwrite.TextDraft, error)
}

// Service reads and changes campaigns. It keeps no state.
type Service struct {
	db        auth.DB
	q         *dbq.Queries
	mediaBase string
	now       func() time.Time
	writer    Writer
	facts     aiwrite.FactsOf
	// Emails (15d): the store's signed calls, the test sender, and whether the store sends to every shopper.
	post     StorePost
	mailer   func(context.Context) (site.Mailer, error)
	everyone bool
	// appBase is Mission Control's own address, for calendar links (15e).
	appBase string
}

// NewService builds the service. writer and facts write the image prompt; facts reads a piece as the bot may know it.
func NewService(d auth.DB, mediaBase string, now func() time.Time, writer Writer, facts aiwrite.FactsOf) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), mediaBase: mediaBase, now: now, writer: writer, facts: facts}
}

func problem(status int, code, msg string, fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: msg, Fields: fields}
}

func forbidden(msg string) error { return problem(http.StatusForbidden, "FORBIDDEN", msg, nil) }

var (
	errNotFound = problem(http.StatusNotFound, "NOT_FOUND", "This campaign is not here any more. It may have been deleted.", nil)
	errStale    = problem(http.StatusConflict, "STALE_VERSION", "Someone changed this campaign since it opened. Close it and open it again to see the change.", nil)
)

// noEdit is what a person who may only look reads next to the controls, and from the server.
const noEdit = "Only owners, admins and editors change campaigns."

func (s *Service) mayView(a Actor) bool { return auth.Can(a.Role, auth.PermCampaignsView) }
func (s *Service) mayEdit(a Actor) bool { return auth.Can(a.Role, auth.PermCampaignsEdit) }

// url is the public address of the picture of that shape closest to the width, or nil.
func (s *Service) url(variants []byte, ratio string, want int) *string {
	key := media.PickKey(variants, ratio, want)
	if key == "" || s.mediaBase == "" {
		return nil
	}
	u := media.PublicURL(s.mediaBase, key)
	return &u
}

// day is a date as the page sends and reads it.
func day(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	v := d.Time.Format(time.DateOnly)
	return &v
}

// stateOf is a campaign's state on the IST day today: no start is a draft (scheduled when one of its emails waits
// for its time); before the start, scheduled; after the end, ended; otherwise live.
func stateOf(starts, ends pgtype.Date, emailWaits bool, now time.Time) string {
	if !starts.Valid {
		if emailWaits {
			return StateScheduled
		}
		return StateDraft
	}
	today := now.In(gst.IST).Format(time.DateOnly)
	switch {
	case today < starts.Time.Format(time.DateOnly):
		return StateScheduled
	case ends.Valid && today > ends.Time.Format(time.DateOnly):
		return StateEnded
	}
	return StateLive
}

func text(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// List answers the campaigns, newest first, matching the search on title or code.
func (s *Service) List(ctx context.Context, a Actor, search string) (List, error) {
	if !s.mayView(a) {
		return List{}, forbidden("Your role does not see campaigns.")
	}
	search = strings.TrimSpace(search)
	if utf8.RuneCountInString(search) > 80 {
		search = string([]rune(search)[:80])
	}
	rows, err := s.q.ListCampaigns(ctx, escapeLike(search))
	if err != nil {
		return List{}, fmt.Errorf("list campaigns: %w", err)
	}
	out := List{Items: make([]Campaign, 0, len(rows)), CanEdit: s.mayEdit(a)}
	now := s.now()
	for _, r := range rows {
		out.Items = append(out.Items, Campaign{
			ID: r.ID, Title: r.Title, Offer: r.Offer, Code: r.Code, StartsOn: day(r.StartsOn), EndsOn: day(r.EndsOn),
			State: stateOf(r.StartsOn, r.EndsOn, r.HasScheduled, now), ThumbAssetID: r.ThumbAssetID, ThumbURL: s.url(r.ThumbVariants, "16x9", 640),
			ThumbAlt: text(r.ThumbAlt), PieceCount: int(r.PieceCount), Pieces: []Piece{}, Version: int(r.Version),
			UpdatedAt: r.UpdatedAt.UTC(), UpdatedBy: r.UpdatedByName, CanEdit: out.CanEdit,
		})
	}
	return out, nil
}

// escapeLike makes the search match its own % and _ as letters.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// Get reads one campaign with its pieces and prompt.
func (s *Service) Get(ctx context.Context, a Actor, id string) (Campaign, error) {
	if !s.mayView(a) {
		return Campaign{}, forbidden("Your role does not see campaigns.")
	}
	return s.get(ctx, s.q, id, s.mayEdit(a))
}

func (s *Service) get(ctx context.Context, q *dbq.Queries, id string, canEdit bool) (Campaign, error) {
	if !auth.IsUUID(id) {
		return Campaign{}, errNotFound
	}
	r, err := q.GetCampaign(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Campaign{}, errNotFound
	}
	if err != nil {
		return Campaign{}, fmt.Errorf("read campaign: %w", err)
	}
	pieces, err := q.ListCampaignProducts(ctx, id)
	if err != nil {
		return Campaign{}, fmt.Errorf("read campaign pieces: %w", err)
	}
	c := Campaign{
		ID: r.ID, Title: r.Title, Offer: r.Offer, Code: r.Code, StartsOn: day(r.StartsOn), EndsOn: day(r.EndsOn),
		State: stateOf(r.StartsOn, r.EndsOn, r.HasScheduled, s.now()), ThumbAssetID: r.ThumbAssetID, ThumbURL: s.url(r.ThumbVariants, "16x9", 1280),
		ThumbAlt: text(r.ThumbAlt), PieceCount: len(pieces), Pieces: make([]Piece, 0, len(pieces)), ImagePrompt: r.ImagePrompt,
		Discount: discountOf(r, s.now()), Version: int(r.Version), UpdatedAt: r.UpdatedAt.UTC(), UpdatedBy: r.UpdatedByName, CanEdit: canEdit,
	}
	for _, p := range pieces {
		c.Pieces = append(c.Pieces, Piece{ProductID: p.ProductID, Name: p.Name, Slug: p.Slug, Status: p.Status, ImageURL: s.url(p.ImageVariants, "orig", 320)})
	}
	return c, nil
}

func (s *Service) inTx(ctx context.Context, fn func(q *dbq.Queries) error) error {
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error { return fn(dbq.New(tx)) })
}

// codeShape is the shape the store's campaign_emails.code accepts.
var codeShape = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,59}$`)

var notCode = regexp.MustCompile(`[^a-z0-9]+`)

// CodeFrom makes a campaign code from a title: lower case letters and digits joined by dashes, at most 60 long.
// A title with no such letters gives "campaign".
func CodeFrom(title string) string {
	c := strings.Trim(notCode.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if len(c) > MaxCode {
		c = strings.TrimRight(c[:MaxCode], "-")
	}
	if c == "" {
		return "campaign"
	}
	return c
}

// clean is a checked Input.
type clean struct {
	title, offer, code string
	starts, ends       pgtype.Date
	thumb              *string
	discount           *string
	products           []string
}

// check reads the sheet's fields against the rules; every problem is named on its field.
func check(in Input) (clean, map[string]string) {
	bad := map[string]string{}
	var c clean
	c.title = strings.TrimSpace(in.Title)
	switch n := utf8.RuneCountInString(c.title); {
	case n == 0:
		bad["title"] = "Give the campaign a title."
	case n > MaxTitle:
		bad["title"] = fmt.Sprintf("Use at most %d letters.", MaxTitle)
	case strings.ContainsAny(c.title, "\r\n"):
		bad["title"] = "Keep the title on one line."
	}
	c.offer = strings.TrimSpace(in.Offer)
	if utf8.RuneCountInString(c.offer) > MaxOffer {
		bad["offer"] = fmt.Sprintf("Use at most %d letters.", MaxOffer)
	}
	c.code = strings.ToLower(strings.TrimSpace(in.Code))
	if c.code != "" && !codeShape.MatchString(c.code) {
		bad["code"] = "Use small letters, digits and dashes, starting with a letter or digit, up to 60."
	}
	parse := func(field, v string) pgtype.Date {
		v = strings.TrimSpace(v)
		if v == "" {
			return pgtype.Date{}
		}
		t, err := time.ParseInLocation(time.DateOnly, v, gst.IST)
		if err != nil {
			bad[field] = "Choose a day, or leave it empty."
			return pgtype.Date{}
		}
		return pgtype.Date{Time: t, Valid: true}
	}
	c.starts, c.ends = parse("starts_on", in.StartsOn), parse("ends_on", in.EndsOn)
	switch {
	case c.ends.Valid && !c.starts.Valid && bad["starts_on"] == "":
		bad["starts_on"] = "Choose the first day too, or clear the last day."
	case c.ends.Valid && c.starts.Valid && c.ends.Time.Before(c.starts.Time):
		bad["ends_on"] = "The last day comes on or after the first day."
	}
	if t := strings.ToLower(strings.TrimSpace(in.ThumbAssetID)); t != "" {
		if auth.IsUUID(t) {
			c.thumb = &t
		} else {
			bad["thumb_asset_id"] = "Choose the picture again from the media library."
		}
	}
	if d := strings.ToLower(strings.TrimSpace(in.DiscountID)); d != "" {
		if auth.IsUUID(d) {
			c.discount = &d
		} else {
			bad["discount_id"] = "Choose the code again from Discounts."
		}
	}
	seen := map[string]bool{}
	for _, id := range in.ProductIDs {
		id = strings.ToLower(strings.TrimSpace(id))
		switch {
		case !auth.IsUUID(id):
			bad["product_ids"] = "Choose the pieces again from the list."
		case seen[id]:
			bad["product_ids"] = "A piece is chosen twice."
		}
		seen[id] = true
		c.products = append(c.products, id)
	}
	if len(c.products) > MaxPieces {
		bad["product_ids"] = fmt.Sprintf("Choose at most %d pieces.", MaxPieces)
	}
	return c, bad
}

// discountOf is the campaign's discount as it stands at now, or nil for none.
func discountOf(r dbq.GetCampaignRow, now time.Time) *Discount {
	if r.DiscountID == nil || r.DiscountCode == nil {
		return nil
	}
	d := Discount{ID: *r.DiscountID, Code: *r.DiscountCode, State: "on"}
	switch {
	case r.DiscountActive == nil || !*r.DiscountActive:
		d.State = "off"
	case r.DiscountEndsAt != nil && !r.DiscountEndsAt.After(now):
		d.State = "ended"
	case r.DiscountStartsAt != nil && r.DiscountStartsAt.After(now):
		d.State = "not_started"
	}
	d.Works = d.State == "on"
	return &d
}
