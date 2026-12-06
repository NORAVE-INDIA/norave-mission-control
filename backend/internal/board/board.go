// Package board is the team board (Phase 12, step 12e): cards for who is doing what, in To do, Doing and Done. Every
// role reads it; every role but viewer adds cards and changes, moves and removes their own (made by or for them);
// owners and admins change any. Every action is a service method with its permission and audit inside, so the MCP
// server (Phase 18) can call it as the screen does. Plan: PHASE-12-SOURCING-PLAN.md, "12e in detail".
package board

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Lanes, in board order.
const (
	LaneTodo  = "todo"
	LaneDoing = "doing"
	LaneDone  = "done"
)

const (
	maxTitle = 140
	maxNote  = 1000
	maxLink  = 300
)

// Actor is who is asking.
type Actor struct {
	ID   string
	Name string
	Role string
}

// Input is a card as typed. Version is the one read (0 for a new card). ForID is the team member it is for, or empty
// for anyone; DueOn an IST day or empty; Link a Mission Control page (a path inside it).
type Input struct {
	Version int    `json:"version" validate:"min=0,max=1000000"`
	Title   string `json:"title" validate:"max=500"`
	Note    string `json:"note" validate:"max=4000"`
	Lane    string `json:"lane" validate:"max=10"`
	ForID   string `json:"for_id" validate:"max=40"`
	DueOn   string `json:"due_on" validate:"max=20"`
	Link    string `json:"link" validate:"max=1000"`
}

// Card is one card as the board shows it. CanChange says the person asking may change, move and remove it.
type Card struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Note          string    `json:"note"`
	Lane          string    `json:"lane"`
	ForID         string    `json:"for_id"`
	ForName       string    `json:"for_name"`
	DueOn         string    `json:"due_on"`
	Late          bool      `json:"late"`
	Link          string    `json:"link"`
	Version       int       `json:"version"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedByName string    `json:"updated_by_name"`
	UpdatedAt     time.Time `json:"updated_at"`
	MovedAt       time.Time `json:"moved_at"`
	CanChange     bool      `json:"can_change"`
}

// Person is someone a card can be for, with their role so two people of one name can be told apart.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// Board is every card and who cards can be for. CanAdd says the person asking may add cards.
type Board struct {
	Cards  []Card   `json:"cards"`
	People []Person `json:"people"`
	CanAdd bool     `json:"can_add"`
	Me     string   `json:"me"`
}

// Service reads and changes the board. It keeps no state.
type Service struct {
	db  auth.DB
	q   *dbq.Queries
	now func() time.Time
}

// NewService builds the service.
func NewService(d auth.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), now: now}
}

func problem(status int, code, msg string, fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: msg, Fields: fields}
}

func fieldsProblem(bad map[string]string) error {
	return problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", bad)
}

var (
	errView     = problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	errUse      = problem(http.StatusForbidden, "FORBIDDEN", "Viewers read the board; everyone else adds and moves cards.", nil)
	errNotMine  = problem(http.StatusForbidden, "NOT_YOURS", "Only the person who made the card, the person it is for, owners and admins change it.", nil)
	errNotFound = problem(http.StatusNotFound, "NOT_FOUND", "That card is not on the board any more.", nil)
	errStale    = problem(http.StatusConflict, "STALE_VERSION", "Someone changed this card since you opened it. The board now shows it as it is.", nil)
)

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func mayUse(a Actor) bool { return auth.Can(a.Role, auth.PermBoardUse) }

// mayChange is the maker, the person it is for, owners and admins (who may also use the board).
func mayChange(a Actor, createdBy, forID string) bool {
	if !mayUse(a) {
		return false
	}
	if a.Role == auth.RoleOwner || a.Role == auth.RoleAdmin {
		return true
	}
	return a.ID != "" && (a.ID == createdBy || a.ID == forID)
}

func (s *Service) today() string { return s.now().In(gst.IST).Format(time.DateOnly) }

func dayText(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(time.DateOnly)
}

// cleanLink keeps a Mission Control page as a path inside it. The screen turns an address of this Mission Control into
// its path before sending; any full address (another site, or a scheme) is refused, as is the API itself.
func cleanLink(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil {
		return "", false
	}
	p := u.String()
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.Contains(raw, "\\") || len(p) > maxLink || strings.HasPrefix(p, "/v1/") {
		return "", false
	}
	return p, true
}

// clean checks a typed card and returns it tidied, with the problem per field.
func clean(in Input) (Input, pgtype.Date, map[string]string) {
	bad := map[string]string{}
	out := in
	out.Title = strings.Join(strings.Fields(in.Title), " ")
	out.Note = strings.TrimSpace(in.Note)
	switch {
	case out.Title == "":
		bad["title"] = "Say in a few words what needs doing."
	case len([]rune(out.Title)) > maxTitle:
		bad["title"] = fmt.Sprintf("Keep it to %d letters; the rest can go in the note.", maxTitle)
	}
	if len([]rune(out.Note)) > maxNote {
		bad["note"] = fmt.Sprintf("Keep it to %d letters.", maxNote)
	}
	if out.Lane == "" {
		out.Lane = LaneTodo
	}
	if out.Lane != LaneTodo && out.Lane != LaneDoing && out.Lane != LaneDone {
		bad["lane"] = "Choose To do, Doing or Done."
	}
	out.ForID = strings.ToLower(strings.TrimSpace(in.ForID))
	if out.ForID != "" && !auth.IsUUID(out.ForID) {
		bad["for_id"] = "Choose someone from the list, or anyone."
	}
	var due pgtype.Date
	out.DueOn = strings.TrimSpace(in.DueOn)
	if out.DueOn != "" {
		t, err := time.ParseInLocation(time.DateOnly, out.DueOn, gst.IST)
		if err != nil {
			bad["due_on"] = "Choose a day, or leave it empty."
		} else {
			due = pgtype.Date{Time: t, Valid: true}
		}
	}
	link, ok := cleanLink(in.Link)
	if !ok {
		bad["link"] = "Paste the address of a Mission Control page, or leave it empty."
	}
	out.Link = link
	return out, due, bad
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Get answers the whole board for anyone who may read it.
func (s *Service) Get(ctx context.Context, a Actor) (Board, error) {
	if !auth.Can(a.Role, auth.PermBoardView) {
		return Board{}, errView
	}
	rows, err := s.q.BoardCards(ctx)
	if err != nil {
		return Board{}, fmt.Errorf("read the board: %w", err)
	}
	today := s.today()
	out := Board{Cards: make([]Card, 0, len(rows)), CanAdd: mayUse(a), Me: a.ID}
	for _, r := range rows {
		due := dayText(r.DueOn)
		out.Cards = append(out.Cards, Card{ID: r.ID, Title: r.Title, Note: r.Note, Lane: r.Lane, ForID: r.ForID, ForName: r.ForName, DueOn: due,
			Late: due != "" && due < today && r.Lane != LaneDone, Link: r.Link, Version: int(r.Version), CreatedByName: r.CreatedByName,
			CreatedAt: r.CreatedAt, UpdatedByName: r.UpdatedByName, UpdatedAt: r.UpdatedAt, MovedAt: r.MovedAt,
			CanChange: mayChange(a, r.CreatedBy, r.ForID)})
	}
	people, err := s.q.BoardPeople(ctx)
	if err != nil {
		return Board{}, fmt.Errorf("read the team: %w", err)
	}
	out.People = make([]Person, 0, len(people))
	for _, p := range people {
		out.People = append(out.People, Person{ID: p.ID, Name: p.FullName, Role: p.Role})
	}
	return out, nil
}

func cardAudit(in Input, forName string) map[string]any {
	return map[string]any{"title": in.Title, "note": in.Note, "lane": in.Lane, "for": forName, "due_on": in.DueOn, "link": in.Link}
}

// Save adds a card (id empty) or saves over the version read, then answers the board as it is now.
func (s *Service) Save(ctx context.Context, a Actor, id string, in Input) (Board, error) {
	if !mayUse(a) {
		return Board{}, errUse
	}
	if id != "" && !auth.IsUUID(id) {
		return Board{}, errNotFound
	}
	in, due, bad := clean(in)
	if len(bad) > 0 {
		return Board{}, fieldsProblem(bad)
	}
	var by *string
	if auth.IsUUID(a.ID) {
		by = &a.ID
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		// Only a newly chosen person must still be on the team; a card kept for someone since switched off still saves.
		active := func() (string, error) {
			if in.ForID == "" {
				return "", nil
			}
			name, err := q.BoardPersonActive(ctx, in.ForID)
			if noRows(err) {
				return "", fieldsProblem(map[string]string{"for_id": "That person is no longer on the team. Choose someone else, or anyone."})
			}
			return name, err
		}
		if id == "" {
			forName, err := active()
			if err != nil {
				return err
			}
			newID, err := q.InsertBoardCard(ctx, dbq.InsertBoardCardParams{Title: in.Title, Note: in.Note, Lane: in.Lane, ForStaffID: optional(in.ForID),
				ByID: by, DueOn: due, Link: in.Link, ByName: a.Name})
			if err != nil {
				return err
			}
			return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionCardAdded, Entity: audit.EntityBoardCard,
				EntityID: newID, After: cardAudit(in, forName)})
		}
		old, err := q.LockBoardCard(ctx, id)
		if noRows(err) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if !mayChange(a, old.CreatedBy, old.ForID) {
			return errNotMine
		}
		if int(old.Version) != in.Version {
			return errStale
		}
		forName := old.ForName
		if in.ForID != old.ForID {
			if forName, err = active(); err != nil {
				return err
			}
		}
		in.Lane = old.Lane                                                                                                             // a save never moves it; Move does
		n, err := q.UpdateBoardCard(ctx, dbq.UpdateBoardCardParams{ID: id, Version: int32(in.Version), Title: in.Title, Note: in.Note, //nolint:gosec // a version is small
			DueOn: due, Link: in.Link, ForStaffID: optional(in.ForID), ByID: by, ByName: a.Name})
		if err != nil {
			return err
		}
		if n == 0 {
			return errStale
		}
		before := cardAudit(Input{Title: old.Title, Note: old.Note, Lane: old.Lane, DueOn: dayText(old.DueOn), Link: old.Link}, old.ForName)
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionCardChanged, Entity: audit.EntityBoardCard,
			EntityID: id, Before: before, After: cardAudit(in, forName)})
	})
	if err != nil {
		return Board{}, wrap(err, "save card")
	}
	slog.InfoContext(ctx, fmt.Sprintf("Board card saved by %s: %s", a.Name, in.Title))
	return s.Get(ctx, a)
}

// Move puts a card in another lane at the version read.
func (s *Service) Move(ctx context.Context, a Actor, id string, version int, lane string) (Board, error) {
	if !mayUse(a) {
		return Board{}, errUse
	}
	if !auth.IsUUID(id) {
		return Board{}, errNotFound
	}
	if lane != LaneTodo && lane != LaneDoing && lane != LaneDone {
		return Board{}, fieldsProblem(map[string]string{"lane": "Choose To do, Doing or Done."})
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		old, err := q.LockBoardCard(ctx, id)
		if noRows(err) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if !mayChange(a, old.CreatedBy, old.ForID) {
			return errNotMine
		}
		if int(old.Version) != version {
			return errStale
		}
		if old.Lane == lane {
			return nil
		}
		n, err := q.MoveBoardCard(ctx, dbq.MoveBoardCardParams{ID: id, Version: int32(version), Lane: lane, ByName: a.Name}) //nolint:gosec // a version is small
		if err != nil {
			return err
		}
		if n == 0 {
			return errStale
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionCardMoved, Entity: audit.EntityBoardCard,
			EntityID: id, Before: map[string]any{"title": old.Title, "lane": old.Lane}, After: map[string]any{"title": old.Title, "lane": lane}})
	})
	if err != nil {
		return Board{}, wrap(err, "move card")
	}
	return s.Get(ctx, a)
}

// Remove takes a card off the board at the version read; the audit row keeps what it was.
func (s *Service) Remove(ctx context.Context, a Actor, id string, version int) (Board, error) {
	if !mayUse(a) {
		return Board{}, errUse
	}
	if !auth.IsUUID(id) {
		return Board{}, errNotFound
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		old, err := q.LockBoardCard(ctx, id)
		if noRows(err) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if !mayChange(a, old.CreatedBy, old.ForID) {
			return errNotMine
		}
		n, err := q.DeleteBoardCard(ctx, dbq.DeleteBoardCardParams{ID: id, Version: int32(version)}) //nolint:gosec // a version is small
		if err != nil {
			return err
		}
		if n == 0 {
			return errStale
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionCardRemoved, Entity: audit.EntityBoardCard,
			EntityID: id, Before: cardAudit(Input{Title: old.Title, Note: old.Note, Lane: old.Lane, DueOn: dayText(old.DueOn), Link: old.Link}, old.ForName),
			After: map[string]any{"title": old.Title, "removed": true}})
	})
	if err != nil {
		return Board{}, wrap(err, "remove card")
	}
	return s.Get(ctx, a)
}

// wrap passes a problem through as it is and words anything else for the log.
func wrap(err error, what string) error {
	var p *httpapi.Problem
	if errors.As(err, &p) {
		return err
	}
	return fmt.Errorf("%s: %w", what, err)
}
