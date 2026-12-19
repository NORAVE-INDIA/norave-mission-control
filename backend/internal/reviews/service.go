// Package reviews is the Reviews page (Phase 8b, PHASE-8-REVIEWS-PLAN.md): the reviews buyers write on the store
// (8a), read here from the store's tables, and the team's answer on each, written by the store through its signed call
// because the store owns them. Every role reads them (catalog.view); owners, admins and editors approve, hide and
// reply (reviews.manage). Nothing shows on the store until a review is approved.
package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// MaxReply is the most letters NORAVÉ's reply takes (the store's limit).
const MaxReply = 600

// HideReasons are the reasons a review may be hidden for, as the published review rules name them; the buyer reads
// the store's words for each.
var HideReasons = map[string]string{
	"abuse":       "Words our review rules do not allow",
	"personal":    "Personal details",
	"off_topic":   "Not about the piece",
	"advertising": "Points to another shop or offer",
}

var (
	uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	// tabs are the page's tabs and the state each reads; all reads every state.
	tabs = map[string]string{"waiting": "waiting", "shown": "shown", "hidden": "hidden", "all": ""}
)

// StorePost sends a signed call to the store and answers its status and body.
type StorePost func(ctx context.Context, path string, body []byte) (int, []byte, error)

// Actor is the team member answering.
type Actor struct {
	ID   string
	Name string
}

// Service reads reviews and sends the team's answers to the store.
type Service struct {
	q    *dbq.Queries
	post StorePost
}

// NewService reads reviews from the store's tables.
func NewService(d auth.DB) *Service { return &Service{q: dbq.New(d)} }

// WithStore lets the service answer reviews through the store, which owns them.
func (s *Service) WithStore(post StorePost) *Service {
	s.post = post
	return s
}

// Review is one review as the team sees it.
type Review struct {
	ID    string `json:"id"`
	Stars int    `json:"stars"`
	Body  string `json:"body"`
	// Fit is how the buyer says it fitted (store 00056, U5): small, true (to size) or large; "" for no answer. It is
	// the buyer's own and nobody here changes it.
	Fit string `json:"fit"`
	// State is waiting, shown or hidden; HideReason names the rule when hidden.
	State       string `json:"state"`
	HideReason  string `json:"hide_reason"`
	PhotosShown bool   `json:"photos_shown"`
	// Photos is how many came with it; GET /reviews/{id}/photos/{n} shows each.
	Photos    int        `json:"photos"`
	Reply     string     `json:"reply"`
	WrittenAt time.Time  `json:"written_at"`
	UpdatedAt time.Time  `json:"updated_at"` // the version read: sent back with a decision
	DecidedAt *time.Time `json:"decided_at"`
	// DecidedBy is who last approved or hid it, as the store keeps it.
	DecidedBy string `json:"decided_by"`
	// FirstName is the writer's first name ("Verified buyer, Aarav").
	FirstName string `json:"first_name"`
	// Verified is a buyer's review, written from an order. Without it the review was written from the piece's page by
	// someone who has not bought it (store 00053): no order, size or photo, and the store shows only the name.
	Verified  bool   `json:"verified"`
	ProductID string `json:"product_id"`
	Piece     string `json:"piece"`
	Size      string `json:"size"`
	Colour    string `json:"colour"`
	ImageKey  string `json:"image_key"`
	OrderID   string `json:"order_id"`
	Number    string `json:"number"`
	Test      bool   `json:"test"`
	// WentBack is a piece that was returned or is in a return: the store does not show its review whatever is decided.
	WentBack bool `json:"went_back"`
}

// Counts is how many reviews each tab holds.
type Counts struct {
	Waiting int `json:"waiting"`
	Shown   int `json:"shown"`
	Hidden  int `json:"hidden"`
	All     int `json:"all"`
}

// Page is one page of a tab.
type Page struct {
	Reviews []Review `json:"reviews"`
	Counts  Counts   `json:"counts"`
	Page    int      `json:"page"`
	Size    int      `json:"size"`
}

// Filter is the tab, the page and, when the page is opened from one, the product, order or person.
type Filter struct {
	Tab                            string
	ProductID, OrderID, CustomerID string
	Page, Size                     int
}

// List reads one page of a tab, with every tab's count.
func (s *Service) List(ctx context.Context, f Filter) (Page, error) {
	if f.Tab == "" {
		f.Tab = "waiting"
	}
	state, ok := tabs[f.Tab]
	if !ok {
		return Page{}, invalid("tab", "Choose waiting, shown, hidden or all.")
	}
	product, err := optionalID("product", f.ProductID)
	if err != nil {
		return Page{}, err
	}
	order, err := optionalID("order", f.OrderID)
	if err != nil {
		return Page{}, err
	}
	customer, err := optionalID("person", f.CustomerID)
	if err != nil {
		return Page{}, err
	}
	rows, err := s.q.ReviewsList(ctx, dbq.ReviewsListParams{State: state, ProductID: product, OrderID: order, CustomerID: customer,
		PageSize: int32(f.Size), PageOffset: int32((f.Page - 1) * f.Size)}) //nolint:gosec // page and size are checked by the handler
	if err != nil {
		return Page{}, fmt.Errorf("list reviews: %w", err)
	}
	c, err := s.q.ReviewCounts(ctx, dbq.ReviewCountsParams{ProductID: product, OrderID: order, CustomerID: customer})
	if err != nil {
		return Page{}, fmt.Errorf("count reviews: %w", err)
	}
	out := Page{Reviews: make([]Review, 0, len(rows)), Counts: Counts{Waiting: int(c.Waiting), Shown: int(c.Shown), Hidden: int(c.Hidden), All: int(c.Total)},
		Page: f.Page, Size: f.Size}
	for _, r := range rows {
		out.Reviews = append(out.Reviews, reviewOf(r))
	}
	return out, nil
}

func reviewOf(r dbq.ReviewsListRow) Review {
	out := Review{ID: v(r.ID), Body: v(r.Body), Fit: v(r.Fit), State: v(r.State), HideReason: v(r.HideReason), PhotosShown: r.PhotosShown == nil || *r.PhotosShown,
		Photos: int(r.Photos), Reply: v(r.Reply), WrittenAt: r.WrittenAt.Time, UpdatedAt: r.UpdatedAt.Time, DecidedBy: v(r.DecidedBy),
		FirstName: r.FirstName, ProductID: v(r.ProductID), Piece: r.ProductName, Size: v(r.Size), Colour: v(r.Colour), ImageKey: v(r.ImageKey),
		OrderID: v(r.OrderID), Number: v(r.Number), Test: r.IsTest != nil && *r.IsTest, Verified: r.Verified, WentBack: r.WentBack}
	if r.Stars != nil {
		out.Stars = int(*r.Stars)
	}
	if r.DecidedAt.Valid {
		t := r.DecidedAt.Time
		out.DecidedAt = &t
	}
	return out
}

// Photo is one of a review's photos (1 to 5, store 00054), a JPEG the store saved again from its pixels.
func (s *Service) Photo(ctx context.Context, id string, n int) ([]byte, error) {
	if !uuidRe.MatchString(id) || n < 1 || n > 5 {
		return nil, notFound()
	}
	img, err := s.q.ReviewPhoto(ctx, dbq.ReviewPhotoParams{ReviewID: strings.ToLower(id), Position: int16(n)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound()
	}
	if err != nil {
		return nil, fmt.Errorf("read review photo: %w", err)
	}
	return img, nil
}

// Decision is the team's answer: approve (with the photos), approve_words (without them), hide with a reason, or
// reply (empty words remove the reply). Seen is the version read (the review's updated_at); every action
// sends it, so the team never approves words a buyer changed after they were read.
type Decision struct {
	Action string    `json:"action" validate:"required,oneof=approve approve_words hide reply"`
	Reason string    `json:"reason" validate:"max=40"`
	Reply  string    `json:"reply" validate:"max=2400"` // letters are counted here (MaxReply)
	Seen   time.Time `json:"seen"`
}

// Decided is the review's state after the answer.
type Decided struct {
	State string `json:"state"`
}

// checkDecision checks an answer before the review is read: a listed reason to hide, a reply within its letters, and
// the version read for every action, so the team never answers words it has not read.
func checkDecision(in Decision) (string, error) {
	reply := strings.TrimSpace(in.Reply)
	if in.Seen.IsZero() {
		return "", fieldProblem("seen", "Open the review again, then answer it.")
	}
	switch in.Action {
	case "approve", "approve_words":
	case "hide":
		if _, ok := HideReasons[in.Reason]; !ok {
			return "", fieldProblem("reason", "Choose why it is hidden.")
		}
	case "reply":
		if utf8.RuneCountInString(reply) > MaxReply {
			return "", fieldProblem("reply", fmt.Sprintf("Write up to %d letters.", MaxReply))
		}
		return reply, nil
	default:
		return "", fieldProblem("action", "Choose approve, hide or reply.")
	}
	return "", nil
}

// Decide sends the team's answer on a review to the store and audits it. Who may: reviews.manage (owners, admins,
// editors), checked on the route.
func (s *Service) Decide(ctx context.Context, a Actor, id string, in Decision) (Decided, error) {
	if !uuidRe.MatchString(id) {
		return Decided{}, notFound()
	}
	id = strings.ToLower(id)
	reply, err := checkDecision(in)
	if err != nil {
		return Decided{}, err
	}
	if s.post == nil {
		return Decided{}, problem(http.StatusServiceUnavailable, "STORE_NOT_SET_UP", "Mission Control cannot reach the store yet, so the review cannot be answered here.")
	}
	r, err := s.q.ReviewForDecision(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Decided{}, notFound()
	}
	if err != nil {
		return Decided{}, fmt.Errorf("read review: %w", err)
	}
	body, err := json.Marshal(map[string]any{"actor": "mc:" + strings.ToLower(a.ID), "reason": in.Reason, "reply": reply, "seen": in.Seen})
	if err != nil {
		return Decided{}, err
	}
	name := r.ProductName
	if n := v(r.Number); n != "" {
		name += ", " + n
	}
	code, _, err := s.post(ctx, "/internal/v1/reviews/"+id+"/"+in.Action, body)
	if err != nil && code == 0 {
		slog.WarnContext(ctx, "The store did not answer a review decision", "review", name, "error", err)
		return Decided{}, problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store did not answer. Try again.")
	}
	switch {
	case code == http.StatusOK:
	case code == http.StatusConflict:
		return Decided{}, problem(http.StatusConflict, "REVIEW_CHANGED", "The buyer changed this review a moment ago. Read it again, then answer it.")
	case code == http.StatusNotFound:
		return Decided{}, notFound()
	case code >= 400 && code < 500 && code != http.StatusTooManyRequests:
		// A setup fault, not a passing one: trying again will not help.
		slog.ErrorContext(ctx, "The store refused a review decision", "review", name, "status", code)
		return Decided{}, problem(http.StatusBadGateway, "STORE_REFUSED", "The store refused this. Check the store connection in Integrations, then try again.")
	default:
		slog.WarnContext(ctx, "The store could not answer a review", "review", name, "status", code)
		return Decided{}, problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store could not answer just now. Try again.")
	}
	state, action, before, after := outcome(r, in, reply, name)
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: action, Entity: "review", EntityID: id,
		Before: before, After: after}); err != nil {
		slog.ErrorContext(ctx, "Review answered but its audit row was not written", "review", name, "error", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Review of %s %s by %s", name, words[in.Action], a.Name))
	return Decided{State: state}, nil
}

// outcome is the review's state after an answer, its audit action, and the audit's before and after.
func outcome(r dbq.ReviewForDecisionRow, in Decision, reply, name string) (string, string, map[string]any, map[string]any) {
	before := map[string]any{"piece": name, "stars": r.Stars, "state": v(r.State), "hide_reason": v(r.HideReason),
		"photos_shown": r.PhotosShown == nil || *r.PhotosShown, "reply": v(r.Reply)}
	after := map[string]any{"piece": name, "stars": r.Stars}
	switch in.Action {
	case "approve", "approve_words":
		after["state"], after["photos_shown"] = "shown", in.Action == "approve"
		return "shown", audit.ActionReviewApproved, before, after
	case "hide":
		after["state"], after["hide_reason"] = "hidden", in.Reason
		return "hidden", audit.ActionReviewHidden, before, after
	}
	after["reply"] = reply
	return v(r.State), audit.ActionReviewReplied, before, after
}

// words says each answer in the log line.
var words = map[string]string{"approve": "approved", "approve_words": "approved without its photos", "hide": "hidden", "reply": "answered"}

func optionalID(field, id string) (*string, error) {
	if id == "" {
		return nil, nil
	}
	if !uuidRe.MatchString(id) {
		return nil, invalid(field, "That link is not right. Open the reviews from the page again.")
	}
	id = strings.ToLower(id)
	return &id, nil
}

func v[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func problem(status int, code, msg string) error {
	return &httpapi.Problem{Status: status, Code: code, Message: msg}
}

func notFound() error {
	return problem(http.StatusNotFound, "REVIEW_NOT_FOUND", "That review is not here. The buyer may have removed it.")
}

func fieldProblem(field, msg string) error {
	return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "Please check the highlighted fields.", Fields: map[string]string{field: msg}}
}

func invalid(field, msg string) error {
	return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: map[string]string{field: msg}}
}
