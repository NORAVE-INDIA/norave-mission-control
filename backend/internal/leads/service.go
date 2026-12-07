package leads

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/csvsafe"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// Service finds, saves and follows up leads.
type Service struct {
	db  auth.DB
	q   *dbq.Queries
	now func() time.Time
	// Key reads the saved Google Places API key; "" means not connected.
	Key func(ctx context.Context) (string, error)
	// NewSearcher makes the Google client for a key. Tests point it at a fake.
	NewSearcher func(key string) Searcher
	// Scraper runs the Google Maps scraper on this computer; nil or not installed hides it.
	Scraper *Scraper
}

// StartScrape runs the Google Maps scraper in the background and marks places already saved when it ends.
func (s *Service) StartScrape(actor Actor, queries []string, depth int) (ScrapeJob, error) {
	if s.Scraper == nil {
		s.Scraper = &Scraper{}
	}
	job, err := s.Scraper.Start(queries, depth, actor.Name, func(ctx context.Context, places []Place) []Place {
		if err := s.markSaved(ctx, places); err != nil {
			slog.Warn("could not mark saved places after a Google Maps search", "error", err)
		}
		return places
	})
	if err == nil {
		slog.Info(fmt.Sprintf("Google Maps search started by %s: %d searches", actor.Name, len(job.Queries)))
	}
	return job, err
}

// NewService builds the service. A nil now uses time.Now.
func NewService(d auth.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), now: now, NewSearcher: func(k string) Searcher { return NewClient(k) }}
}

func problem(status int, code, msg string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: msg}
}

func notFound() *httpapi.Problem {
	return problem(http.StatusNotFound, "LEAD_NOT_FOUND", "That lead is not in the list.")
}

// key returns the saved API key, or "" when none is saved.
func (s *Service) key(ctx context.Context) string {
	if s.Key == nil {
		return ""
	}
	k, err := s.Key(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Google Places key could not be read from the Vault", "error", err)
		return ""
	}
	return strings.TrimSpace(k)
}

// Connected reports whether a Google Places key is saved.
func (s *Service) Connected(ctx context.Context) bool { return s.key(ctx) != "" }

// Search asks Google for places and marks the ones already saved.
func (s *Service) Search(ctx context.Context, query, pageToken string) (SearchResult, error) {
	query = strings.TrimSpace(query)
	if len(query) < 3 || len(query) > 200 {
		return SearchResult{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the search.",
			Fields: map[string]string{"query": "Type what to look for and where, for example leather belt makers in a city."}}
	}
	k := s.key(ctx)
	if k == "" {
		return SearchResult{}, problem(http.StatusConflict, "NOT_CONNECTED", "Save the Google Places API key in Integrations first.")
	}
	res, err := s.NewSearcher(k).Search(ctx, query, pageToken)
	switch {
	case errors.Is(err, ErrNotAuthorized):
		return SearchResult{}, problem(http.StatusBadGateway, "PLACES_REFUSED", ErrNotAuthorized.Error())
	case errors.Is(err, ErrQuota):
		return SearchResult{}, &httpapi.Problem{Status: http.StatusTooManyRequests, Code: "PLACES_LIMIT", Message: ErrQuota.Error(), RetryAfter: time.Minute}
	case err != nil:
		slog.WarnContext(ctx, "Google Places search failed", "error", err)
		return SearchResult{}, problem(http.StatusBadGateway, "PLACES_UNREACHABLE", ErrUnreachable.Error())
	}
	if err := s.markSaved(ctx, res.Places); err != nil {
		return SearchResult{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Google Places searched: %d places for %q", len(res.Places), query))
	return res, nil
}

// markSaved fills SavedID on places that are already in the list.
func (s *Service) markSaved(ctx context.Context, places []Place) error {
	ids := make([]string, 0, len(places))
	for _, p := range places {
		if p.PlaceID != "" {
			ids = append(ids, p.PlaceID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.q.LeadIDsByPlaceIDs(ctx, ids)
	if err != nil {
		return fmt.Errorf("read saved places: %w", err)
	}
	saved := map[string]string{}
	for _, r := range rows {
		if r.PlaceID != nil {
			saved[*r.PlaceID] = r.ID
		}
	}
	for i := range places {
		places[i].SavedID = saved[places[i].PlaceID]
	}
	return nil
}

var digitsOnly = regexp.MustCompile(`[^0-9]`)

// Save adds places to the list under one kind. A place already saved (same Google id or the same phone
// number) is skipped, so the same search run twice never doubles the list.
func (s *Service) Save(ctx context.Context, actor Actor, kind, source string, places []Place) (SaveResult, error) {
	if !contains(Kinds, kind) {
		return SaveResult{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the kind.",
			Fields: map[string]string{"kind": "Choose supplier, shop or other."}}
	}
	if len(places) == 0 || len(places) > MaxCSVRows {
		return SaveResult{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the places.",
			Fields: map[string]string{"places": fmt.Sprintf("Send 1 to %d places.", MaxCSVRows)}}
	}
	out := SaveResult{IDs: []string{}}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		for _, p := range places {
			name := strings.TrimSpace(p.Name)
			if name == "" {
				out.Skipped++
				continue
			}
			if d := digitsOnly.ReplaceAllString(p.Phone, ""); d != "" {
				if _, err := q.LeadByPhoneDigits(ctx, d); err == nil {
					out.Skipped++
					continue
				} else if !errors.Is(err, pgx.ErrNoRows) {
					return fmt.Errorf("check phone: %w", err)
				}
			}
			id, err := q.InsertLead(ctx, dbq.InsertLeadParams{
				Kind: kind, Name: cut(name, 200), Category: nilIfEmpty(cut(p.Category, 120)), Phone: nilIfEmpty(cut(p.Phone, 40)),
				Website: nilIfEmpty(cut(p.Website, 500)), Address: nilIfEmpty(cut(p.Address, 500)), City: nilIfEmpty(cut(p.City, 120)),
				MapsUrl: nilIfEmpty(cut(p.MapsURL, 500)), PlaceID: nilIfEmpty(cut(p.PlaceID, 300)), Rating: numericOf(p.Rating),
				Reviews: int32Of(p.Reviews), Source: source, CreatedBy: nilIfEmpty(actor.ID), CreatedByName: actor.Name,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				out.Skipped++
				continue
			}
			if err != nil {
				return fmt.Errorf("save lead: %w", err)
			}
			out.Saved++
			out.IDs = append(out.IDs, id)
		}
		if out.Saved == 0 {
			return nil
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionLeadsSaved,
			Entity: audit.EntityLead, EntityID: out.IDs[0], After: map[string]any{"source": source, "kind": kind, "saved": out.Saved, "skipped": out.Skipped}})
	})
	if err != nil {
		return SaveResult{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Leads saved by %s: %d new, %d already there", actor.Name, out.Saved, out.Skipped))
	return out, nil
}

// Import reads a CSV and saves its rows.
func (s *Service) Import(ctx context.Context, actor Actor, kind string, r io.Reader) (SaveResult, error) {
	places, err := ParseCSV(r)
	var bad ErrCSV
	if errors.As(err, &bad) {
		return SaveResult{}, &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "CSV_INVALID", Message: bad.Msg, Fields: map[string]string{"file": bad.Msg}}
	}
	if err != nil {
		return SaveResult{}, err
	}
	return s.Save(ctx, actor, kind, "csv", places)
}

// List is one page of leads, newest first, with the total.
func (s *Service) List(ctx context.Context, q, status, kind string, page, size int) ([]Lead, int, error) {
	if status != "" && !contains(Statuses, status) {
		return nil, 0, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: map[string]string{"status": "Unknown status."}}
	}
	if kind != "" && !contains(Kinds, kind) {
		return nil, 0, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: map[string]string{"kind": "Unknown kind."}}
	}
	rows, err := s.q.ListLeads(ctx, dbq.ListLeadsParams{Status: status, Kind: kind, Q: cut(strings.TrimSpace(q), 100),
		PageSize: int32(size), PageOffset: int32((page - 1) * size)}) //nolint:gosec // checked by the handler
	if err != nil {
		return nil, 0, fmt.Errorf("list leads: %w", err)
	}
	out := make([]Lead, 0, len(rows))
	total := 0
	for _, r := range rows {
		total = int(r.Total)
		out = append(out, Lead{ID: r.ID, Kind: r.Kind, Name: r.Name, Category: deref(r.Category), Phone: deref(r.Phone), Website: deref(r.Website),
			Address: deref(r.Address), City: deref(r.City), MapsURL: deref(r.MapsUrl), PlaceID: deref(r.PlaceID), Rating: floatOf(r.Rating),
			Reviews: intOf(r.Reviews), Source: r.Source, Status: r.Status, Notes: r.Notes, NextFollowUp: dateOf(r.NextFollowUp),
			CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()})
	}
	return out, total, nil
}

// Get is one lead.
func (s *Service) Get(ctx context.Context, id string) (Lead, error) {
	if !auth.IsUUID(id) {
		return Lead{}, notFound()
	}
	r, err := s.q.GetLead(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Lead{}, notFound()
	}
	if err != nil {
		return Lead{}, fmt.Errorf("read lead: %w", err)
	}
	return Lead{ID: r.ID, Kind: r.Kind, Name: r.Name, Category: deref(r.Category), Phone: deref(r.Phone), Website: deref(r.Website),
		Address: deref(r.Address), City: deref(r.City), MapsURL: deref(r.MapsUrl), PlaceID: deref(r.PlaceID), Rating: floatOf(r.Rating),
		Reviews: intOf(r.Reviews), Source: r.Source, Status: r.Status, Notes: r.Notes, NextFollowUp: dateOf(r.NextFollowUp),
		CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}, nil
}

// Update changes the kind, status, notes and follow up date of a lead.
func (s *Service) Update(ctx context.Context, actor Actor, id string, p Patch) (Lead, error) {
	before, err := s.Get(ctx, id)
	if err != nil {
		return Lead{}, err
	}
	var follow pgtype.Date
	if p.NextFollowUp != "" {
		t, err := time.Parse("2006-01-02", p.NextFollowUp)
		if err != nil {
			return Lead{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the date.", Fields: map[string]string{"next_follow_up": "Use a date like 2026-11-20."}}
		}
		follow = pgtype.Date{Time: t, Valid: true}
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		n, err := q.UpdateLead(ctx, dbq.UpdateLeadParams{ID: id, Kind: p.Kind, Status: p.Status, Notes: strings.TrimSpace(p.Notes),
			AddNote: strings.TrimSpace(p.AddNote), NextFollowUp: follow})
		if err != nil {
			return fmt.Errorf("update lead: %w", err)
		}
		if n == 0 {
			// Deleted since it was read, or the added note would pass the limit: say which.
			if _, err := q.GetLead(ctx, id); errors.Is(err, pgx.ErrNoRows) {
				return notFound()
			}
			return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "Please check the notes.",
				Fields: map[string]string{"notes": "With this note the notes would pass 2,000 letters. Shorten them first."}}
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionLeadUpdated, Entity: audit.EntityLead, EntityID: id,
			Before: map[string]any{"name": before.Name, "status": before.Status, "kind": before.Kind},
			After:  map[string]any{"name": before.Name, "status": p.Status, "kind": p.Kind}})
	})
	if err != nil {
		return Lead{}, err
	}
	return s.Get(ctx, id)
}

// Delete removes a lead for good.
func (s *Service) Delete(ctx context.Context, actor Actor, id string) error {
	before, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := q.DeleteLead(ctx, id); err != nil {
			return fmt.Errorf("delete lead: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionLeadDeleted, Entity: audit.EntityLead, EntityID: id,
			Before: map[string]any{"name": before.Name, "status": before.Status}})
	})
}

// Summary counts the leads by state.
func (s *Service) Summary(ctx context.Context) (Summary, error) {
	rows, err := s.q.CountLeadsByStatus(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("count leads: %w", err)
	}
	out := Summary{Connected: s.Connected(ctx), Scraper: s.Scraper.Available(), ByStatus: map[string]int{}}
	for _, st := range Statuses {
		out.ByStatus[st] = 0
	}
	for _, r := range rows {
		out.ByStatus[r.Status] = int(r.N)
		out.Total += int(r.N)
	}
	return out, nil
}

// File is a download: its name, type and bytes.
type File struct {
	Name, Type string
	Bytes      []byte
}

var leadHead = []string{"Kind", "Name", "Category", "Phone", "Website", "Address", "City", "Google Maps", "Rating", "Reviews", "Source", "Status", "Notes", "Next follow up", "Added"}

// leadPrinted are the columns of leadHead that fit a page (the PDF and Markdown); the spreadsheet has them all.
var leadPrinted = []struct {
	at  int
	col invoicepdf.TableCol
}{{1, invoicepdf.TableCol{Head: "Name", Share: 1.8}}, {0, invoicepdf.TableCol{Head: "Kind", Share: 0.9}}, {2, invoicepdf.TableCol{Head: "Category", Share: 1.2}},
	{3, invoicepdf.TableCol{Head: "Phone", Share: 1.1}}, {6, invoicepdf.TableCol{Head: "City", Share: 0.9}}, {11, invoicepdf.TableCol{Head: "Status", Share: 0.9}},
	{13, invoicepdf.TableCol{Head: "Next follow up", Share: 1.1}}}

// Export is every lead as a spreadsheet, a PDF or Markdown (format csv, pdf, md). Names, addresses and websites come
// from outside (Google Places, the scraper, an imported file), so every spreadsheet cell is made safe and every
// Markdown cell kept inside its table. The file is built first and the download written to the audit log next, so
// nothing is sent unless both worked.
func (s *Service) Export(ctx context.Context, actor Actor, format string) (File, error) {
	format, ok := invoicepdf.Format(format)
	if !ok {
		return File{}, problem(invoicepdf.FormatStatus, "BAD_FORMAT", invoicepdf.BadFormat)
	}
	rows, err := s.q.ExportLeads(ctx)
	if err != nil {
		return File{}, fmt.Errorf("export leads: %w", err)
	}
	cells := make([][]string, 0, len(rows))
	for _, r := range rows {
		rating, reviews := "", ""
		if f := floatOf(r.Rating); f != nil {
			rating = strconv.FormatFloat(*f, 'f', 1, 64)
		}
		if n := intOf(r.Reviews); n != nil {
			reviews = strconv.Itoa(*n)
		}
		cells = append(cells, []string{r.Kind, r.Name, deref(r.Category), deref(r.Phone), deref(r.Website), deref(r.Address), deref(r.City), deref(r.MapsUrl),
			rating, reviews, r.Source, r.Status, r.Notes, dateOf(r.NextFollowUp), r.CreatedAt.In(ist).Format("2 Jan 2006")})
	}
	var body []byte
	if format == "csv" {
		var buf bytes.Buffer
		cw := csv.NewWriter(&buf)
		_ = cw.Write(leadHead)
		for _, c := range cells {
			_ = cw.Write(csvsafe.Row(c...))
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			return File{}, fmt.Errorf("write leads: %w", err)
		}
		body = buf.Bytes()
	} else {
		brand, err := site.PublishedBrand(ctx, s.q)
		if err != nil {
			return File{}, err
		}
		t := invoicepdf.Table{Brand: brand, Kicker: "Leads", Title: "Every lead", MadeAt: time.Now(), MadeBy: actor.Name,
			Empty: "No lead yet.", Note: "The spreadsheet also has each lead's website, address, map link, rating, source and notes."}
		for _, c := range leadPrinted {
			t.Cols = append(t.Cols, c.col)
		}
		for _, row := range cells {
			out := make([]string, len(leadPrinted))
			for i, c := range leadPrinted {
				out[i] = row[c.at]
			}
			t.Rows = append(t.Rows, out)
		}
		if format == "md" {
			body = invoicepdf.TableMarkdown(t)
		} else if body, err = invoicepdf.RenderTable(t); err != nil {
			return File{}, fmt.Errorf("print leads: %w", err)
		}
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionLeadsExport,
		Entity: audit.EntityLead, After: map[string]any{"leads": len(rows), "format": format}}); err != nil {
		return File{}, fmt.Errorf("record the download: %w", err)
	}
	return File{Name: "norave-leads." + format, Type: invoicepdf.Formats[format], Bytes: body}, nil
}

var ist = time.FixedZone("IST", 5*3600+1800)

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func int32Of(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(min(*p, 1<<30)) //nolint:gosec // capped
	return &v
}

func intOf(p *int32) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}

func numericOf(p *float64) pgtype.Numeric {
	var n pgtype.Numeric
	if p == nil {
		return n
	}
	_ = n.Scan(strconv.FormatFloat(*p, 'f', 1, 64))
	return n
}

func floatOf(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	return &f.Float64
}

func dateOf(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format("2006-01-02")
}
