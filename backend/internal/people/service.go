// Package people is Mission Control's side of the Notify me lists (S7e): the people who joined a list, the lists
// themselves, marking a list as told, the download of a list and removing a person on request. The store writes
// commerce.customers and commerce.list_joins; this package reads them and only ever updates told_at or deletes a
// person. Nothing here puts a number or email in the audit log or the logs.
package people

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Audit actions of this package.
const (
	ActionRemoved      = "people.removed"
	ActionListExported = "people.list_exported"
	ActionListTold     = "people.list_told"
	ActionRevealed     = "people.revealed"
	ActionMerged       = "people.merged"
)

// EntityPeople is the audit entity of a person or a list.
const entityPeople = "people"

// maxDays is the longest range of joins per day.
const maxDays = 90

// ist is the store's day: every range is whole days in this zone.
var ist = time.FixedZone("IST", 5*3600+30*60)

var (
	dayRe  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// Actor is the person doing it, for the audit log.
type Actor struct {
	ID   string
	Name string
}

// Service reads and changes the people of the lists.
type Service struct {
	db  auth.DB
	q   *dbq.Queries
	now func() time.Time
}

// NewService builds the service. A nil now uses time.Now.
func NewService(d auth.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), now: now}
}

func invalid(fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: fields}
}

func notFound(code, msg string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusNotFound, Code: code, Message: msg}
}

// The Every new batch list: everyone who said yes to every new batch (a signup section or their account). It has no
// product behind it, so it is named by this fixed kind and id.
const (
	kindBatch = "batch"
	idBatch   = "every"
	nameBatch = "Every new batch"
)

func isBatch(kind, id string) bool { return kind == kindBatch && id == idBatch }

// listRef checks the kind and id of a list from the address.
func listRef(kind, id string) error {
	if isBatch(kind, id) {
		return nil
	}
	if (kind != "product" && kind != "collection" && kind != "variant") || !uuidRe.MatchString(id) {
		return notFound("LIST_NOT_FOUND", "That list is not here.")
	}
	return nil
}

// parseDay reads a YYYY-MM-DD day in IST.
func parseDay(field, v string, bad map[string]string) time.Time {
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

// dayRange turns two IST days into the moments the range starts and ends (the end is the start of the day after).
// An empty day means today. At most 90 days.
func (s *Service) dayRange(from, to string) (time.Time, time.Time, error) {
	today := s.now().In(ist).Format("2006-01-02")
	if from == "" {
		from = today
	}
	if to == "" {
		to = today
	}
	bad := map[string]string{}
	f, t := parseDay("from", from, bad), parseDay("to", to, bad)
	if len(bad) == 0 && t.Before(f) {
		bad["to"] = "The last day cannot be before the first day."
	}
	if len(bad) == 0 && t.Sub(f) >= maxDays*24*time.Hour {
		bad["to"] = fmt.Sprintf("Choose %d days or fewer.", maxDays)
	}
	if len(bad) > 0 {
		return time.Time{}, time.Time{}, invalid(bad)
	}
	return f, t.AddDate(0, 0, 1), nil
}

// defaultFrom is the first day of a 30 day range that ends on to, or on today when to is empty or not a day.
func defaultFrom(now time.Time, to string) string {
	end := now
	if dayRe.MatchString(to) {
		if d, err := time.ParseInLocation("2006-01-02", to, ist); err == nil {
			end = d
		}
	}
	return startOfDay(end, 29).Format("2006-01-02")
}

// startOfDay is the start of the IST day that holds t, back days earlier.
func startOfDay(t time.Time, back int) time.Time {
	y, m, d := t.In(ist).Date()
	return time.Date(y, m, d-back, 0, 0, 0, 0, ist)
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Lists is every product or collection with people on it.
func (s *Service) Lists(ctx context.Context) ([]ListRow, error) {
	now := s.now()
	rows, err := s.q.PeopleLists(ctx, dbq.PeopleListsParams{TodayFrom: startOfDay(now, 0), WeekFrom: startOfDay(now, 6)})
	if err != nil {
		return nil, fmt.Errorf("read the lists: %w", err)
	}
	batch, err := s.q.PeopleBatchCounts(ctx, dbq.PeopleBatchCountsParams{TodayFrom: startOfDay(now, 0), WeekFrom: startOfDay(now, 6)})
	if err != nil {
		return nil, fmt.Errorf("read the every new batch list: %w", err)
	}
	waiting, err := s.q.ListsByPhone(ctx)
	if err != nil {
		return nil, fmt.Errorf("read who waits by phone: %w", err)
	}
	byPhone := map[string]int{}
	for _, w := range waiting {
		byPhone[w.Kind+w.ID] = int(w.People)
	}
	out := make([]ListRow, 0, len(rows)+1)
	// First, while anyone is on it: everyone on it agreed, and it has no told date (the store keeps none for it).
	if batch.People > 0 {
		out = append(out, ListRow{Kind: kindBatch, ID: idBatch, Name: nameBatch, People: int(batch.People), Agreed: int(batch.People), Today: int(batch.Today), Week: int(batch.Week)})
	}
	for _, r := range rows {
		item := ListRow{
			Kind: r.Kind, ID: r.ID, Name: nameOrFallback(r.Name, r.Kind), Slug: r.Slug,
			People: int(r.People), Agreed: int(r.Agreed), Today: int(r.Today), Week: int(r.Week), Untold: int(r.Untold),
			ByPhone: byPhone[r.Kind+r.ID],
		}
		if t, ok := r.LastToldAt.(time.Time); ok {
			u := t.UTC()
			item.LastToldAt = &u
		}
		out = append(out, item)
	}
	return out, nil
}

// nameOrFallback names a list whose product or collection was removed from the catalogue.
func nameOrFallback(name, kind string) string {
	if name != "" {
		return name
	}
	switch kind {
	case "collection":
		return "A removed collection"
	case "variant":
		return "A removed size"
	}
	return "A removed product"
}

// listName is the name of a list, or 404 when the product, collection or size does not exist.
func (s *Service) listName(ctx context.Context, q *dbq.Queries, kind, id string) (string, error) {
	if isBatch(kind, id) {
		return nameBatch, nil
	}
	name, err := q.PeopleListName(ctx, dbq.PeopleListNameParams{Kind: kind, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", notFound("LIST_NOT_FOUND", "That list is not here.")
	}
	if err != nil {
		return "", fmt.Errorf("read the list name: %w", err)
	}
	return name, nil
}

// Days is the joins per IST day of one list, every day of the range present, at most 90 days.
func (s *Service) Days(ctx context.Context, kind, id, from, to string) (DaysView, error) {
	if err := listRef(kind, id); err != nil {
		return DaysView{}, err
	}
	if from == "" {
		from = defaultFrom(s.now(), to)
	}
	f, t, err := s.dayRange(from, to)
	if err != nil {
		return DaysView{}, err
	}
	name, err := s.listName(ctx, s.q, kind, id)
	if err != nil {
		return DaysView{}, err
	}
	by := map[string]int{}
	if isBatch(kind, id) {
		rows, err := s.q.PeopleBatchDays(ctx, dbq.PeopleBatchDaysParams{FromAt: f, ToAt: t})
		if err != nil {
			return DaysView{}, fmt.Errorf("read the every new batch joins per day: %w", err)
		}
		for _, r := range rows {
			by[r.Day.Time.Format("2006-01-02")] = int(r.Joins)
		}
	} else {
		rows, err := s.q.PeopleListDays(ctx, dbq.PeopleListDaysParams{Kind: kind, ID: id, FromAt: f, ToAt: t})
		if err != nil {
			return DaysView{}, fmt.Errorf("read the joins per day: %w", err)
		}
		for _, r := range rows {
			by[r.Day.Time.Format("2006-01-02")] = int(r.Joins)
		}
	}
	out := DaysView{Name: name, Days: []DayCount{}}
	for d := f; d.Before(t); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		out.Days = append(out.Days, DayCount{Day: key, Joins: by[key]})
		out.Total += by[key]
	}
	return out, nil
}

// MarkTold sets the told date of everyone on the list who is still untold, and writes the audit row.
func (s *Service) MarkTold(ctx context.Context, actor Actor, kind, id string) (int, error) {
	if err := listRef(kind, id); err != nil {
		return 0, err
	}
	if isBatch(kind, id) {
		return 0, invalid(map[string]string{"list": "Every new batch has no told date. Download it each time a batch opens."})
	}
	var marked int64
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		name, err := s.listName(ctx, q, kind, id)
		if err != nil {
			return err
		}
		if marked, err = q.PeopleMarkTold(ctx, dbq.PeopleMarkToldParams{At: s.now(), Kind: kind, ID: id}); err != nil {
			return fmt.Errorf("mark the list as told: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: ActionListTold, Entity: entityPeople,
			EntityID: kind + ":" + id, After: map[string]any{"list": name, "people": marked}})
	})
	return int(marked), err
}

// Remove deletes a person and, through the foreign keys, their lists, one tap tokens and device links. Their visits
// stay without a name. A person with orders cannot be removed: 409 HAS_ORDERS.
func (s *Service) Remove(ctx context.Context, actor Actor, id string) error {
	if !uuidRe.MatchString(id) {
		return notFound("PERSON_NOT_FOUND", "That person is not here.")
	}
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if _, err := q.PeopleGet(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			return notFound("PERSON_NOT_FOUND", "That person is not here.")
		} else if err != nil {
			return fmt.Errorf("read the person: %w", err)
		}
		joins, err := q.PeopleJoins(ctx, []string{id})
		if err != nil {
			return fmt.Errorf("read the lists of the person: %w", err)
		}
		names := make([]string, 0, len(joins))
		for _, j := range joins {
			names = append(names, nameOrFallback(j.Name, j.ListKind))
		}
		// Off every campaign too (15c); undone with the rest if the person has orders.
		if err := q.RemoveCustomerFromCampaigns(ctx, &id); err != nil {
			return fmt.Errorf("remove the person from campaigns: %w", err)
		}
		removed, err := q.PeopleRemove(ctx, id)
		if err != nil {
			if blockedByOrders(err) {
				return &httpapi.Problem{Status: http.StatusConflict, Code: "HAS_ORDERS",
					Message: "This person has orders, so their details have to stay for now."}
			}
			return fmt.Errorf("remove the person: %w", err)
		}
		if removed == 0 { // someone else removed them a moment ago: no second audit row
			return notFound("PERSON_NOT_FOUND", "That person is not here.")
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: ActionRemoved, Entity: entityPeople,
			EntityID: id, After: map[string]any{"lists": len(joins), "list_names": names}})
	})
}

// PersonOfVisit is the person a visit belongs to, or "" when it belongs to nobody.
func (s *Service) PersonOfVisit(ctx context.Context, visitID string) (string, error) {
	if !uuidRe.MatchString(visitID) {
		return "", nil
	}
	rows, err := s.q.PeopleByVisits(ctx, []string{visitID})
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return rows[0].PersonID, nil
}

// pattern makes text safe inside a LIKE pattern.
func pattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// blockedByOrders says whether the database refused a removal because an order still points at the person
// (a foreign key error).
func blockedByOrders(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23503"
}
