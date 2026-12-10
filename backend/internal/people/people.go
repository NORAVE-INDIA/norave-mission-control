package people

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// ListRow is one product or collection with people on it.
type ListRow struct {
	Kind       string     `json:"kind"`
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Slug       string     `json:"slug"`
	People     int        `json:"people"`
	Agreed     int        `json:"agreed"`
	Today      int        `json:"today"`
	Week       int        `json:"week"`
	Untold     int        `json:"untold"`
	LastToldAt *time.Time `json:"last_told_at"`
}

// DayCount is the joins of one IST day.
type DayCount struct {
	Day   string `json:"day"`
	Joins int    `json:"joins"`
}

// DaysView is the joins per day of one list.
type DaysView struct {
	Name  string     `json:"name"`
	Total int        `json:"total"`
	Days  []DayCount `json:"days"`
}

// Join is one list a person is on.
type Join struct {
	Kind     string     `json:"kind"`
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Slug     string     `json:"slug"`
	JoinedAt time.Time  `json:"joined_at"`
	ToldAt   *time.Time `json:"told_at"`
}

// Person is one person. Phone is written for reading, +91 98765 43210. The list (List) returns phone and email
// masked for every role; only the single person view (Get) for someone who may manage people, and the download,
// carry the full contact, and both are written to the audit log.
type Person struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Account   *AccountBrief `json:"account"`
	Phone     string        `json:"phone"`
	Email     string        `json:"email"`
	ContactOK bool          `json:"contact_ok"`
	JoinedAt  time.Time     `json:"joined_at"`
	Source    string        `json:"source"`
	City      string        `json:"city"`
	// SignupPage is the address word of the page they signed up for every new batch on ("home"), or empty.
	SignupPage string `json:"signup_page"`
	Lists      []Join `json:"lists"`
}

// PersonList is a page of people.
type PersonList struct {
	People []Person `json:"people"`
	Total  int      `json:"total"`
}

// PersonVisit is one visit of a person. It opens as the usual visit timeline.
type PersonVisit struct {
	ID          string    `json:"id"`
	StartedAt   time.Time `json:"started_at"`
	LastAt      time.Time `json:"last_at"`
	Source      string    `json:"source"`
	City        string    `json:"city"`
	Device      string    `json:"device"`
	LandingPath string    `json:"landing_path"`
	Pages       int       `json:"pages"`
}

// PersonDetail is one person with their account (nil without one) and their visits.
type PersonDetail struct {
	Person      Person        `json:"person"`
	ContactOKAt *time.Time    `json:"contact_ok_at"`
	Account     *Account      `json:"account"`
	Activity    Activity      `json:"activity"`
	Visits      []PersonVisit `json:"visits"`
	Orders      PersonOrders  `json:"orders"`
	Choices     Choices       `json:"choices"`
	// Complaints (Phase 6c) on the person's orders, newest first; nil for a role that may not look at complaints.
	Complaints *[]PersonTicket `json:"complaints"`
}

// PersonTicket is one of a person's complaints, opening the complaint.
type PersonTicket struct {
	ID          string    `json:"id"`
	Number      string    `json:"number"`
	Topic       string    `json:"topic"`
	State       string    `json:"state"`
	OpenedAt    time.Time `json:"opened_at"`
	OrderNumber string    `json:"order_number"`
}

// Sees is what the person looking may see on a person: the full contact (people.manage), money (money.view) and
// complaints (support.view).
type Sees struct {
	Contact, Money, Complaints bool
}

// Choices is what a person chose to hear about (Phase 6a), read only: nobody in Mission Control changes a shopper's
// choice. History is their choice record, newest first (at most 50): every yes and no with the words they were shown.
type Choices struct {
	NewBatches   bool       `json:"new_batches"`
	NewBatchesAt *time.Time `json:"new_batches_at"`
	Offers       bool       `json:"offers"`
	OffersAt     *time.Time `json:"offers_at"`
	// Reviews is the yes to review requests (8d): on until the shopper says no; ReviewsAt is its last change.
	Reviews   bool       `json:"reviews"`
	ReviewsAt *time.Time `json:"reviews_at"`
	History   []Choice   `json:"history"`
}

// Choice is one yes or no. Channel is new_batches, offers, reviews or list (a Notify me yes for ListName only); place
// is account, welcome, notify, signup or email.
type Choice struct {
	ID       string    `json:"id"`
	Channel  string    `json:"channel"`
	Yes      bool      `json:"yes"`
	Place    string    `json:"place"`
	Words    string    `json:"words"`
	ListName string    `json:"list_name"`
	At       time.Time `json:"at"`
}

// PersonOrders is what a person bought (S9a-4e): how many real orders they paid for, what they spent (paid totals
// less money refunded, nil without money.view) and their last ten paid orders, test ones marked.
type PersonOrders struct {
	Count      int           `json:"count"`
	SpentPaise *int64        `json:"spent_paise"`
	Recent     []PersonOrder `json:"recent"`
}

// PersonOrder is one of a person's paid orders. TotalPaise is nil without money.view.
type PersonOrder struct {
	ID         string    `json:"id"`
	Number     string    `json:"number"`
	Status     string    `json:"status"`
	Test       bool      `json:"test"`
	TotalPaise *int64    `json:"total_paise"`
	PaidAt     time.Time `json:"paid_at"`
	// ReturnState is the step of a return or exchange in progress, empty when none (5b2).
	ReturnState    string `json:"return_state"`
	ReturnExchange bool   `json:"return_exchange"`
}

// Filter is what the people list is asked for.
type Filter struct {
	List     string // "", product:<id> or collection:<id>
	Account  string // "", "yes" (has an account) or "no" (Notify me only)
	Q        string
	From, To string // YYYY-MM-DD in IST, "" for no limit
	Page     int
	Size     int
}

var digitsRe = regexp.MustCompile(`\D`)

// FormatPhone writes +919876543210 as +91 98765 43210. Anything else is returned as it is.
func FormatPhone(p string) string {
	if len(p) == 13 && strings.HasPrefix(p, "+91") {
		return p[:3] + " " + p[3:8] + " " + p[8:]
	}
	return p
}

// MaskPhone hides the middle of a number for the list: +919876543210 becomes +91 98••• ••210. Anything that is not
// a +91 number keeps only its last three digits.
func MaskPhone(p string) string {
	if p == "" {
		return ""
	}
	if len(p) == 13 && strings.HasPrefix(p, "+91") {
		return p[:3] + " " + p[3:5] + "••• ••" + p[10:]
	}
	if len(p) > 6 {
		return "•••" + p[len(p)-3:]
	}
	return "•••"
}

// MaskEmail hides all but the first letter of the name: sana@gmail.com becomes s•••@gmail.com.
func MaskEmail(e string) string {
	if e == "" {
		return ""
	}
	name, domain, ok := strings.Cut(e, "@")
	if !ok || name == "" {
		return "•••"
	}
	return string([]rune(name)[:1]) + "•••@" + domain
}

func utcOf(t pgtype.Timestamptz) time.Time { return t.Time.UTC() }

func toldOf(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	u := t.Time.UTC()
	return &u
}

func campaignOr(source, campaign string) string {
	return sourceLabel(source, campaign)
}

// sourceLabel says where a person first came from in plain words (the same words the visits use).
func sourceLabel(source, campaign string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "instagram", "ig":
		return "Instagram"
	case "whatsapp":
		return "WhatsApp"
	case "google":
		return "Google"
	case "facebook", "fb":
		return "Facebook"
	case "", "direct", "(direct)":
		return "A typed address"
	}
	if c := strings.TrimSpace(campaign); c != "" {
		return c
	}
	return strings.TrimSpace(source)
}

func joinsOf(rows []dbq.PeopleJoinsRow) map[string][]Join {
	by := map[string][]Join{}
	for _, r := range rows {
		by[r.CustomerID] = append(by[r.CustomerID], Join{
			Kind: r.ListKind, ID: r.ListID, Name: nameOrFallback(r.Name, r.ListKind), Slug: r.Slug, JoinedAt: utcOf(r.JoinedAt), ToldAt: toldOf(r.ToldAt),
		})
	}
	return by
}

// List is one page of people, newest first, each with the lists they are on.
func (s *Service) List(ctx context.Context, f Filter) (PersonList, error) {
	params := dbq.PeopleListParams{PageSize: int32(f.Size), PageOffset: int32((f.Page - 1) * f.Size)} //nolint:gosec // checked by the handler
	if f.List != "" {
		kind, id, ok := strings.Cut(f.List, ":")
		if !ok || listRef(kind, id) != nil {
			return PersonList{}, invalid(map[string]string{"list": "Choose a list from the menu."})
		}
		if isBatch(kind, id) {
			params.Batch = true
		} else {
			params.ListKind, params.ListID = &kind, &id
		}
	}
	switch f.Account {
	case "":
	case "yes", "no":
		a := f.Account
		params.Account = &a
	default:
		return PersonList{}, invalid(map[string]string{"account": "Choose Everyone, With an account or Notify me only."})
	}
	if f.From != "" || f.To != "" {
		bad := map[string]string{}
		from, to := f.From, f.To
		if from == "" {
			from = to
		}
		if to == "" {
			to = from
		}
		a, b := parseDay("from", from, bad), parseDay("to", to, bad)
		if len(bad) == 0 && b.Before(a) {
			bad["to"] = "The last day cannot be before the first day."
		}
		if len(bad) > 0 {
			return PersonList{}, invalid(bad)
		}
		b = b.AddDate(0, 0, 1)
		params.FromAt, params.ToAt = &a, &b
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		if len([]rune(q)) > 100 {
			return PersonList{}, invalid(map[string]string{"q": "Search with up to 100 characters."})
		}
		e := pattern(q)
		params.Q = &e
		if d := digitsRe.ReplaceAllString(q, ""); len(d) >= 3 {
			d = strings.TrimPrefix(d, "91")
			if len(d) >= 3 {
				params.Digits = &d
			}
		}
	}
	rows, err := s.q.PeopleList(ctx, params)
	if err != nil {
		return PersonList{}, fmt.Errorf("read the people: %w", err)
	}
	out := PersonList{People: make([]Person, 0, len(rows))}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		out.Total = int(r.TotalRows)
		ids = append(ids, r.ID)
		out.People = append(out.People, Person{ID: r.ID, Name: r.FullName, Account: briefOf(r.SignedUpAt, r.SignInBlockedAt, r.HasGoogle),
			Phone: MaskPhone(r.Phone), Email: MaskEmail(r.Email), ContactOK: r.ContactOk,
			JoinedAt: utcOf(r.CreatedAt), Source: campaignOr(r.Source, r.Campaign), City: r.City, SignupPage: r.SignupPage, Lists: []Join{}})
	}
	if len(rows) == 0 && f.Page > 1 {
		params.PageSize, params.PageOffset = 1, 0
		if first, err := s.q.PeopleList(ctx, params); err == nil && len(first) > 0 {
			out.Total = int(first[0].TotalRows)
		}
	}
	if len(ids) > 0 {
		joins, err := s.q.PeopleJoins(ctx, ids)
		if err != nil {
			return PersonList{}, fmt.Errorf("read the lists of the people: %w", err)
		}
		by := joinsOf(joins)
		for i := range out.People {
			if l := by[out.People[i].ID]; l != nil {
				out.People[i].Lists = l
			}
		}
	}
	return out, nil
}

// revealWindow is how long one audit row covers repeat openings of the same person by the same team member, so a
// screen that refreshes (focus, reload) does not bury real openings under copies.
const revealWindow = 10 * time.Minute

// recordReveal writes the opening of a person's full contact to the audit log, once per team member and person in
// revealWindow. Without a team member (the command line) it always writes.
func (s *Service) recordReveal(ctx context.Context, actor Actor, id string, hasPhone, hasEmail bool) error {
	if actor.ID != "" {
		seen, err := s.q.PeopleRevealedSince(ctx, dbq.PeopleRevealedSinceParams{PersonID: id, Since: s.now().Add(-revealWindow), ActorID: actor.ID})
		if err != nil {
			return fmt.Errorf("check earlier openings: %w", err)
		}
		if seen {
			return nil
		}
	}
	return audit.Record(ctx, s.q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: ActionRevealed, Entity: entityPeople,
		EntityID: id, After: map[string]any{"phone": hasPhone, "email": hasEmail}})
}

// Get is one person with their lists and their visits. Only someone who may manage people (full) sees the whole
// mobile number and email, and every such opening is written to the audit log; everyone else sees them partly
// hidden, as in the list. So paging through people one by one never hands out the whole list unrecorded.
func (s *Service) Get(ctx context.Context, actor Actor, sees Sees, id string) (PersonDetail, error) {
	full, money := sees.Contact, sees.Money
	missing := notFound("PERSON_NOT_FOUND", "That person is not here.")
	if !uuidRe.MatchString(id) {
		return PersonDetail{}, missing
	}
	r, err := s.q.PeopleGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return PersonDetail{}, missing
	}
	if err != nil {
		return PersonDetail{}, fmt.Errorf("read the person: %w", err)
	}
	joins, err := s.q.PeopleJoins(ctx, []string{id})
	if err != nil {
		return PersonDetail{}, fmt.Errorf("read the lists of the person: %w", err)
	}
	visits, err := s.q.PeopleVisits(ctx, id)
	if err != nil {
		return PersonDetail{}, fmt.Errorf("read the visits of the person: %w", err)
	}
	phone, email := MaskPhone(r.Phone), MaskEmail(r.Email)
	if full {
		phone, email = FormatPhone(r.Phone), r.Email
		if err := s.recordReveal(ctx, actor, id, r.Phone != "", r.Email != ""); err != nil {
			slog.ErrorContext(ctx, "Could not record opening a person's contact", "person", id, "err", err)
			return PersonDetail{}, fmt.Errorf("record the opening: %w", err)
		}
	}
	out := PersonDetail{
		Person: Person{ID: r.ID, Name: r.FullName, Account: briefOf(r.SignedUpAt, r.SignInBlockedAt, r.HasGoogle),
			Phone: phone, Email: email, ContactOK: r.ContactOk, JoinedAt: utcOf(r.CreatedAt),
			Source: campaignOr(r.Source, r.Campaign), City: r.City, SignupPage: r.SignupPage, Lists: []Join{}},
		Visits: make([]PersonVisit, 0, len(visits)),
	}
	if l := joinsOf(joins)[id]; l != nil {
		out.Person.Lists = l
	}
	if out.Account, err = s.accountOf(ctx, r); err != nil {
		return PersonDetail{}, err
	}
	if out.Activity, err = activityOf(ctx, s.q, id); err != nil {
		return PersonDetail{}, err
	}
	if out.Orders, err = s.ordersOf(ctx, id, money); err != nil {
		return PersonDetail{}, err
	}
	out.ContactOKAt = timeOrNil(r.ContactOkAt)
	if out.Choices, err = s.choicesOf(ctx, r); err != nil {
		return PersonDetail{}, err
	}
	if sees.Complaints {
		rows, err := s.q.PeopleTickets(ctx, id)
		if err != nil {
			return PersonDetail{}, fmt.Errorf("read the complaints of the person: %w", err)
		}
		list := make([]PersonTicket, 0, len(rows))
		for _, t := range rows {
			list = append(list, PersonTicket{ID: t.ID, Number: deref(t.Number), Topic: deref(t.Topic), State: deref(t.State),
				OpenedAt: utcOf(t.OpenedAt), OrderNumber: deref(t.OrderNumber)})
		}
		out.Complaints = &list
	}
	for _, v := range visits {
		out.Visits = append(out.Visits, PersonVisit{ID: v.ID, StartedAt: utcOf(v.StartedAt), LastAt: utcOf(v.LastAt),
			Source: campaignOr(v.Source, v.Campaign), City: v.City, Device: v.Device, LandingPath: v.LandingPath, Pages: int(v.Pages)})
	}
	return out, nil
}

// choicesOf reads what the person chose and their choice record.
func (s *Service) choicesOf(ctx context.Context, r dbq.PeopleGetRow) (Choices, error) {
	rows, err := s.q.PeopleChoices(ctx, r.ID)
	if err != nil {
		return Choices{}, fmt.Errorf("read the choices of the person: %w", err)
	}
	out := Choices{NewBatches: r.NewBatches, Offers: r.OffersOk, OffersAt: timeOrNil(r.OffersOkAt),
		Reviews: r.ReviewsOk, ReviewsAt: timeOrNil(r.ReviewsOkAt), History: make([]Choice, 0, len(rows))}
	if r.NewBatches {
		out.NewBatchesAt = timeOrNil(r.NewBatchesAt)
	}
	for _, k := range rows {
		out.History = append(out.History, Choice{ID: k.ID, Channel: k.Channel, Yes: k.Yes, Place: k.Place, Words: k.Words,
			ListName: k.ListName, At: utcOf(k.At)})
	}
	return out, nil
}

// ordersOf reads a person's orders; amounts only with money.
func (s *Service) ordersOf(ctx context.Context, id string, money bool) (PersonOrders, error) {
	tot, err := s.q.PeopleOrderTotals(ctx, id)
	if err != nil {
		return PersonOrders{}, fmt.Errorf("count the orders of the person: %w", err)
	}
	rows, err := s.q.PeopleOrders(ctx, id)
	if err != nil {
		return PersonOrders{}, fmt.Errorf("read the orders of the person: %w", err)
	}
	out := PersonOrders{Count: int(tot.Orders), Recent: make([]PersonOrder, 0, len(rows))}
	if money {
		out.SpentPaise = &tot.SpentPaise
	}
	for _, r := range rows {
		o := PersonOrder{ID: r.ID, Number: deref(r.Number), Status: deref(r.Status), Test: deref(r.IsTest), PaidAt: r.PaidAt.Time.UTC(),
			ReturnState: r.ReturnState, ReturnExchange: r.ReturnExchange}
		if money {
			t := deref(r.TotalPaise)
			o.TotalPaise = &t
		}
		out.Recent = append(out.Recent, o)
	}
	return out, nil
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
