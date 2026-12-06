package costs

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
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Service reads and sets purchase costs. It keeps no state.
type Service struct {
	db  auth.DB
	q   *dbq.Queries
	now func() time.Time
}

// NewService builds the service. A nil clock is time.Now.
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
	errNotFound   = problem(http.StatusNotFound, "NOT_FOUND", "That product or size is not here.", nil)
	errNoView     = problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and finance see purchase costs.", nil)
	errNoManage   = problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and finance set purchase costs.", nil)
	errSameMoment = problem(http.StatusConflict, "STALE_VERSION", "Someone set a cost for these sizes at the same moment. Close this and open it again to see theirs.", nil)
)

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func day(s string) pgtype.Date {
	t, _ := time.ParseInLocation(time.DateOnly, s, gst.IST)
	return pgtype.Date{Time: t, Valid: true}
}

// Product answers every purchase cost of a product's sizes, archived sizes included, with the active vendors to pick.
func (s *Service) Product(ctx context.Context, a Actor, productID string) (Costs, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermCostsView) {
		return Costs{}, errNoView
	}
	if !auth.IsUUID(productID) {
		return Costs{}, errNotFound
	}
	rows, err := s.q.ProductCosts(ctx, productID)
	if err != nil {
		return Costs{}, fmt.Errorf("read purchase costs: %w", err)
	}
	picks, err := s.q.VendorPicks(ctx, nil)
	if err != nil {
		return Costs{}, fmt.Errorf("read vendors: %w", err)
	}
	out := Costs{Items: make([]Row, 0, len(rows)), Vendors: make([]Pick, 0, len(picks)), CanManage: auth.Allowed(a.Role, a.Partner, auth.PermCostsManage)}
	for _, r := range rows {
		out.Items = append(out.Items, Row{ID: r.ID, VariantID: r.VariantID, CostPaise: r.CostPaise, VendorID: r.VendorID, VendorName: r.VendorName,
			StartsOn: r.StartsOn, EndsOn: r.EndsOn, Note: r.Note, CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt.UTC(), ReplacedAt: r.ReplacedAt})
	}
	for _, p := range picks {
		out.Vendors = append(out.Vendors, Pick{ID: p.ID, Name: p.Name})
	}
	return out, nil
}

// Set gives one or more sizes of a product a new purchase cost from a day. The cost in force ends on that day; one that
// starts the same day is replaced (kept, marked). A day before the cost in force starts is refused, so the history never
// overlaps. Archived sizes keep their costs and take no new ones.
func (s *Service) Set(ctx context.Context, a Actor, productID string, raw Input) (Costs, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermCostsManage) {
		return Costs{}, errNoManage
	}
	if !auth.IsUUID(productID) {
		return Costs{}, errNotFound
	}
	in, bad := clean(raw, s.now())
	if len(bad) > 0 {
		return Costs{}, fieldsProblem(bad)
	}
	var vendorName string
	var sizes []string
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		vs, err := q.CostVariants(ctx, dbq.CostVariantsParams{ProductID: productID, Ids: in.VariantIDs})
		if err != nil {
			return err
		}
		if len(vs) != len(in.VariantIDs) {
			return errNotFound
		}
		label := map[string]string{}
		for _, v := range vs {
			if v.Status != "active" {
				return fieldsProblem(map[string]string{"variant_ids": fmt.Sprintf("%s is archived. It keeps its costs and takes no new ones.", v.Sku)})
			}
			label[v.ID] = v.Sku
			sizes = append(sizes, v.Sku)
		}
		if in.VendorID != "" {
			v, err := q.ExpenseVendor(ctx, in.VendorID)
			if noRows(err) || (err == nil && !v.Active) {
				return fieldsProblem(map[string]string{"vendor_id": "Pick an active vendor, or none."})
			}
			if err != nil {
				return err
			}
			vendorName = v.Name
		}
		var createdBy *string
		if auth.IsUUID(a.ID) {
			createdBy = &a.ID
		}
		var vendor *string
		if in.VendorID != "" {
			vendor = &in.VendorID
		}
		before := []map[string]any{}
		wrote := 0
		for _, id := range in.VariantIDs {
			cur, err := q.LockCurrentCost(ctx, id)
			switch {
			case noRows(err):
			case err != nil:
				return err
			case cur.CostPaise == in.CostPaise && cur.VendorID == in.VendorID && cur.StartsOn == in.StartsOn && cur.Note == in.Note:
				continue // the same save again (a second tap or a retry): nothing changes
			case in.StartsOn < cur.StartsOn:
				return fieldsProblem(map[string]string{"starts_on": fmt.Sprintf("%s already has a cost from %s. Pick that day or a later one.", label[id], dayLabel(cur.StartsOn))})
			case in.StartsOn == cur.StartsOn:
				if err := q.ReplaceCost(ctx, cur.ID); err != nil {
					return err
				}
			default:
				if err := q.EndCost(ctx, dbq.EndCostParams{ID: cur.ID, EndsOn: day(in.StartsOn)}); err != nil {
					return err
				}
			}
			if err == nil {
				before = append(before, map[string]any{"sku": label[id], "cost_paise": cur.CostPaise, "starts_on": cur.StartsOn})
			}
			if err := q.InsertCost(ctx, dbq.InsertCostParams{VariantID: id, CostPaise: in.CostPaise, VendorID: vendor, StartsOn: day(in.StartsOn),
				Note: in.Note, CreatedBy: createdBy, ByName: a.Name}); err != nil {
				return err
			}
			wrote++
		}
		if wrote == 0 {
			return nil
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionCostSet, Entity: audit.EntityProduct, EntityID: productID,
			Before: before, After: map[string]any{"sizes": sizes, "cost_paise": in.CostPaise, "vendor": vendorName, "starts_on": in.StartsOn, "note": in.Note}})
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return Costs{}, errSameMoment
	}
	if err != nil {
		var p *httpapi.Problem
		if errors.As(err, &p) {
			return Costs{}, err
		}
		return Costs{}, fmt.Errorf("set purchase cost: %w", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Purchase cost set by %s for %s", a.Name, strings.Join(sizes, ", ")), "product", productID, "from", in.StartsOn)
	return s.Product(ctx, a, productID)
}

// dayLabel writes 2026-12-06 as 6 Dec 2026.
func dayLabel(s string) string {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return s
	}
	return t.Format("2 Jan 2006")
}
