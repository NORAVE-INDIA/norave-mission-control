package vendors

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/expenses"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Service reads and changes vendors and their BIS licences (12d). It keeps no state.
type Service struct {
	db     auth.DB
	q      *dbq.Queries
	now    func() time.Time
	files  expenses.Files
	bucket string
}

// NewService builds the service.
func NewService(d auth.DB) *Service { return &Service{db: d, q: dbq.New(d), now: time.Now} }

// WithFiles keeps licence files in bucket (the private one bills live in).
func (s *Service) WithFiles(f expenses.Files, bucket string) *Service {
	s.files, s.bucket = f, bucket
	return s
}

// WithClock sets the clock licences are judged by (tests).
func (s *Service) WithClock(now func() time.Time) *Service {
	if now != nil {
		s.now = now
	}
	return s
}

func problem(status int, code, msg string, fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: msg, Fields: fields}
}

func fieldsProblem(bad map[string]string) error {
	return problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", bad)
}

var (
	errNotFound  = problem(http.StatusNotFound, "NOT_FOUND", "That vendor is not here.", nil)
	errForbidden = problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and finance add or change vendors.", nil)
	errStale     = problem(http.StatusConflict, "STALE_VERSION", "Someone changed this vendor since you opened it. Close it and open it again to see their changes.", nil)
)

const noID = "00000000-0000-0000-0000-000000000000"

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// clash is the field error for another vendor with the same name or GSTIN, read again after a unique index refused a
// save made at the same moment as another.
func clash(ctx context.Context, q *dbq.Queries, self string, in Input) error {
	other, err := q.VendorClash(ctx, dbq.VendorClashParams{Name: in.Name, Self: self, Gstin: in.GSTIN})
	if noRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if other.SameName {
		return fieldsProblem(map[string]string{"name": "There is already a vendor with this name.", "other_id": other.ID})
	}
	return fieldsProblem(map[string]string{"gstin": fmt.Sprintf("This GSTIN is already on %s.", other.Name), "other_id": other.ID})
}

func uniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// List answers a page of vendors, active first, by a search and active or not ("yes", "no" or all).
func (s *Service) List(ctx context.Context, a Actor, q, active string, page, size int) (List, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermVendorsView) {
		return List{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	switch size {
	case 10, 20, 50, 100:
	default:
		size = 20
	}
	page = max(1, min(page, 10_000))
	q = strings.TrimSpace(q)
	if len([]rune(q)) > 100 {
		q = string([]rune(q)[:100])
	}
	var only *bool
	switch active {
	case "yes", "no":
		v := active == "yes"
		only = &v
	}
	rows, err := s.q.ListVendors(ctx, dbq.ListVendorsParams{Today: dateOf(s.today()), Active: only, Q: q, Pattern: likeEscape.Replace(q),
		Lim: int32(size), Off: int32((page - 1) * size)}) //nolint:gosec // a page is small
	if err != nil {
		return List{}, fmt.Errorf("list vendors: %w", err)
	}
	out := List{Items: make([]Line, 0, len(rows))}
	for _, r := range rows {
		l := Line{ID: r.ID, Name: r.Name, GSTIN: r.Gstin, Makes: r.Makes, Phone: r.Phone, Active: r.Active}
		if mayReadLicences(a) {
			b := catalog.BISOf(r.BisUntil, r.BisEnded, s.now())
			l.BIS = &b
		}
		out.Items = append(out.Items, l)
		out.Total = int(r.Total)
	}
	return out, nil
}

// Get answers one vendor; what was spent with them only for someone who sees expenses.
func (s *Service) Get(ctx context.Context, a Actor, id string) (Vendor, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermVendorsView) {
		return Vendor{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	if !auth.IsUUID(id) {
		return Vendor{}, errNotFound
	}
	r, err := s.q.GetVendor(ctx, id)
	if noRows(err) {
		return Vendor{}, errNotFound
	}
	if err != nil {
		return Vendor{}, fmt.Errorf("read vendor: %w", err)
	}
	v := Vendor{ID: r.ID, Name: r.Name, GSTIN: r.Gstin, Makes: r.Makes, Phone: r.Phone, Email: r.Email, Notes: r.Notes, Active: r.Active,
		LeadID: r.LeadID, LeadName: r.LeadName, Version: int(r.Version), CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt,
		UpdatedByName: r.UpdatedByName, UpdatedAt: r.UpdatedAt, CanChange: auth.Allowed(a.Role, a.Partner, auth.PermVendorsManage)}
	if auth.Allowed(a.Role, a.Partner, auth.PermExpensesView) {
		sum, err := s.q.VendorSpend(ctx, id)
		if err != nil {
			return Vendor{}, fmt.Errorf("read vendor spend: %w", err)
		}
		recent, err := s.q.VendorRecentExpenses(ctx, id)
		if err != nil {
			return Vendor{}, fmt.Errorf("read vendor expenses: %w", err)
		}
		sp := Spend{TotalPaise: sum.TotalPaise, Expenses: int(sum.Expenses), Recent: make([]SpendLine, 0, len(recent))}
		for _, e := range recent {
			sp.Recent = append(sp.Recent, SpendLine{ID: e.ID, ExpenseDate: e.ExpenseDate.Time.Format(time.DateOnly), TotalPaise: e.TotalPaise,
				CategoryName: e.CategoryName, Description: e.Description})
		}
		v.Spend = &sp
	}
	if auth.Can(a.Role, auth.PermPurchasesView) {
		pos, err := s.q.PurchaseOrdersOfVendor(ctx, id)
		if err != nil {
			return Vendor{}, fmt.Errorf("read vendor purchase orders: %w", err)
		}
		v.PurchaseOrders = make([]VendorPO, 0, len(pos))
		for _, p := range pos {
			v.PurchaseOrders = append(v.PurchaseOrders, VendorPO{ID: p.ID, Number: fmt.Sprintf("PO-%04d", p.Number), State: p.State, ExpectedOn: p.ExpectedOn, Pieces: int(p.Pieces)})
		}
	}
	if mayReadLicences(a) {
		if v.Licences, err = s.licencesOf(ctx, id); err != nil {
			return Vendor{}, err
		}
		if v.BIS, err = s.VendorBIS(ctx, a, id); err != nil {
			return Vendor{}, err
		}
		v.CanChangeLicences = mayChangeLicences(a)
	}
	return v, nil
}

func auditOf(v Vendor) map[string]any {
	return map[string]any{"name": v.Name, "gstin": v.GSTIN, "makes": v.Makes, "phone": v.Phone, "email": v.Email, "notes": v.Notes,
		"active": v.Active, "lead": v.LeadName}
}

// Save adds a vendor (id empty) or saves over the version the editor read.
func (s *Service) Save(ctx context.Context, a Actor, id string, in Input) (Vendor, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermVendorsManage) {
		return Vendor{}, errForbidden
	}
	if id != "" && !auth.IsUUID(id) {
		return Vendor{}, errNotFound
	}
	in, bad := clean(in)
	if len(bad) > 0 {
		return Vendor{}, fieldsProblem(bad)
	}
	if id == "" {
		on := true // a new vendor starts active, whatever was sent
		in.Active = &on
	}
	saved, err := s.write(ctx, a, id, in, "")
	if err != nil {
		return Vendor{}, err
	}
	return s.Get(ctx, a, saved)
}

// write adds or saves a cleaned vendor with its audit row, in one transaction. leadID links a new one to its lead.
func (s *Service) write(ctx context.Context, a Actor, id string, in Input, leadID string) (string, error) {
	saved, self := id, id
	if self == "" {
		self = noID
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := clash(ctx, q, self, in); err != nil {
			return err
		}
		var before *Vendor
		if id != "" {
			r, err := q.GetVendor(ctx, id)
			if noRows(err) {
				return errNotFound
			}
			if err != nil {
				return err
			}
			before = &Vendor{Name: r.Name, GSTIN: r.Gstin, Makes: r.Makes, Phone: r.Phone, Email: r.Email, Notes: r.Notes, Active: r.Active,
				LeadName: r.LeadName}
			active := r.Active
			if in.Active != nil {
				active = *in.Active
			}
			if _, err := q.UpdateVendor(ctx, dbq.UpdateVendorParams{ID: id, Version: int32(in.Version), Name: in.Name, //nolint:gosec // a version is small
				Gstin: optional(in.GSTIN), Makes: in.Makes, Phone: in.Phone, Email: in.Email, Notes: in.Notes, Active: active,
				ByName: a.Name}); err != nil {
				if noRows(err) {
					return errStale
				}
				return err
			}
		} else {
			var createdBy *string
			if auth.IsUUID(a.ID) {
				createdBy = &a.ID
			}
			newID, err := q.InsertVendor(ctx, dbq.InsertVendorParams{Name: in.Name, Gstin: optional(in.GSTIN), Makes: in.Makes,
				Phone: in.Phone, Email: in.Email, Notes: in.Notes, Active: in.Active == nil || *in.Active, LeadID: optional(leadID), CreatedBy: createdBy,
				ByName: a.Name})
			if err != nil {
				return err
			}
			saved = newID
		}
		r, err := q.GetVendor(ctx, saved)
		if err != nil {
			return err
		}
		after := Vendor{Name: r.Name, GSTIN: r.Gstin, Makes: r.Makes, Phone: r.Phone, Email: r.Email, Notes: r.Notes, Active: r.Active, LeadName: r.LeadName}
		action := audit.ActionVendorAdded
		var prev any
		if before != nil {
			action, prev = audit.ActionVendorChanged, auditOf(*before)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: action, Entity: audit.EntityVendor, EntityID: saved,
			Before: prev, After: auditOf(after)})
	})
	if uniqueViolation(err) {
		// A second tap on Make a vendor made the same vendor a moment earlier: answer that one.
		if leadID != "" {
			if other, rErr := s.q.VendorByLead(ctx, leadID); rErr == nil {
				return other, nil
			}
		}
		// Someone saved the same name or GSTIN at the same moment: say which, as the check above would have.
		if cErr := clash(ctx, s.q, self, in); cErr != nil {
			return "", cErr
		}
	}
	if err != nil {
		var p *httpapi.Problem
		if errors.As(err, &p) {
			return "", err
		}
		return "", fmt.Errorf("save vendor: %w", err)
	}
	verb := "added"
	if id != "" {
		verb = "changed"
	}
	slog.InfoContext(ctx, fmt.Sprintf("Vendor %s by %s: %s", verb, a.Name, in.Name), "vendor", saved)
	return saved, nil
}

// FromLead makes a vendor from a lead: its name, phone and what it makes, linked back. A lead already made into a vendor
// answers that vendor (a second tap makes nothing new). It needs both vendor and lead rights.
func (s *Service) FromLead(ctx context.Context, a Actor, leadID string) (Vendor, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermVendorsManage) || !auth.Allowed(a.Role, a.Partner, auth.PermLeadsView) {
		return Vendor{}, problem(http.StatusForbidden, "FORBIDDEN", "Making a vendor from a lead needs both Vendors and Leads rights, so owners and admins do it.", nil)
	}
	if !auth.IsUUID(leadID) {
		return Vendor{}, problem(http.StatusNotFound, "NOT_FOUND", "That lead is not here.", nil)
	}
	if id, err := s.q.VendorByLead(ctx, leadID); err == nil {
		return s.Get(ctx, a, id)
	} else if !noRows(err) {
		return Vendor{}, fmt.Errorf("read vendor by lead: %w", err)
	}
	l, err := s.q.GetLead(ctx, leadID)
	if noRows(err) {
		return Vendor{}, problem(http.StatusNotFound, "NOT_FOUND", "That lead is not here.", nil)
	}
	if err != nil {
		return Vendor{}, fmt.Errorf("read lead: %w", err)
	}
	in, bad := clean(Input{Name: cut(l.Name, maxName), Makes: cut(deref(l.Category), maxMakes), Phone: cut(deref(l.Phone), maxPhone)})
	if len(bad) > 0 {
		return Vendor{}, fieldsProblem(bad)
	}
	id, err := s.write(ctx, a, "", in, leadID)
	if err != nil {
		return Vendor{}, err
	}
	return s.Get(ctx, a, id)
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// cut keeps the first n letters, so a long lead name still makes a vendor.
func cut(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n]))
	}
	return s
}
