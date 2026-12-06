// Package eway flags the consignments that need an e-way bill (Phase 13, step 13e) and keeps an order's e-way bill
// number. Rule 138 of the CGST rules: a consignment whose value (GST included, exempt supplies left out) is over the
// limit needs one before it moves; between states the limit is ₹50,000, within the home state it is the state's own
// notified limit (₹50,000 until the CA confirms another). NORAVÉ makes it, or Shiprocket or the courier on NORAVÉ's
// say-so. Plan: norave-workspace/08-strategy/tech/PHASE-13-MONEY-PLAN.md, 13e.
package eway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// DefaultPaise is the limit the law sets between states, and the safe default within the home state (it flags more,
// never fewer) until the state's notified limit is typed in.
const DefaultPaise = 5000000

// Settings are the two limits, in paise.
type Settings struct {
	BetweenPaise  int64     `json:"between_paise"`
	WithinPaise   int64     `json:"within_paise"`
	Version       int       `json:"version"`
	UpdatedByName string    `json:"updated_by_name"`
	UpdatedAt     time.Time `json:"updated_at"`
	// The law's default for each, for Restore default; CanChange is the owner (seller.manage).
	DefaultPaise int64 `json:"default_paise"`
	CanChange    bool  `json:"can_change"`
}

// Needed is whether a consignment worth totalPaise (GST included) needs an e-way bill: over the limit for its kind.
func Needed(totalPaise int64, interstate bool, s Settings) bool {
	limit := s.WithinPaise
	if interstate {
		limit = s.BetweenPaise
	}
	return limit > 0 && totalPaise > limit
}

// Service reads and saves the limits and orders' numbers.
type Service struct {
	db  auth.DB
	q   *dbq.Queries
	now func() time.Time
}

// NewService answers e-way bills from the database.
func NewService(d auth.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), now: now}
}

func problem(status int, code, msg string, fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: msg, Fields: fields}
}

// Load reads the limits for any part that flags invoices or orders (no right needed: the limits are not secret).
func (s *Service) Load(ctx context.Context) (Settings, error) { return Limits(ctx, s.q) }

// Limits reads the limits with any queries, for the parts that flag (invoices, orders, purchase orders).
func Limits(ctx context.Context, q *dbq.Queries) (Settings, error) {
	r, err := q.GetEwaySettings(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("read the e-way bill limits: %w", err)
	}
	return Settings{BetweenPaise: r.BetweenPaise, WithinPaise: r.WithinPaise, Version: int(r.Version), UpdatedByName: r.UpdatedByName,
		UpdatedAt: r.UpdatedAt, DefaultPaise: DefaultPaise}, nil
}

// Get is the limits for the settings screen: whoever reads Seller details.
func (s *Service) Get(ctx context.Context, p *auth.Principal) (Settings, error) {
	if p == nil || !p.May(auth.PermSellerView) {
		return Settings{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	out, err := s.Load(ctx)
	out.CanChange = p.May(auth.PermSellerManage)
	return out, err
}

// SaveInput is the two limits over the version the person saw.
type SaveInput struct {
	BetweenPaise int64 `json:"between_paise"`
	WithinPaise  int64 `json:"within_paise"`
	Version      int   `json:"version"`
}

// Save changes the limits (the owner, seller.manage), written to the audit log with what they were.
func (s *Service) Save(ctx context.Context, p *auth.Principal, in SaveInput) (Settings, error) {
	if p == nil || !p.May(auth.PermSellerManage) {
		return Settings{}, problem(http.StatusForbidden, "FORBIDDEN", "Only the owner changes the e-way bill limits.", nil)
	}
	bad := map[string]string{}
	for k, v := range map[string]int64{"between_paise": in.BetweenPaise, "within_paise": in.WithinPaise} {
		if v < 100 || v > 100000000000 {
			bad[k] = "Give the limit in rupees, ₹1 or more."
		}
	}
	if len(bad) > 0 {
		return Settings{}, problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the limits.", bad)
	}
	version := int32(min(max(in.Version, 0), 1<<30)) //nolint:gosec // bounded just here
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		before, err := q.GetEwaySettings(ctx)
		if err != nil {
			return fmt.Errorf("read the e-way bill limits: %w", err)
		}
		n, err := q.SaveEwaySettings(ctx, dbq.SaveEwaySettingsParams{BetweenPaise: in.BetweenPaise, WithinPaise: in.WithinPaise,
			UpdatedByName: p.FullName, Version: version})
		if err != nil {
			return fmt.Errorf("save the e-way bill limits: %w", err)
		}
		if n == 0 {
			return problem(http.StatusConflict, "STALE_VERSION", "Someone else changed the limits. Open them again to see the newest.", nil)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionEwayLimits, Entity: "eway_settings", EntityID: "1",
			Before: map[string]any{"between_paise": before.BetweenPaise, "within_paise": before.WithinPaise},
			After:  map[string]any{"between_paise": in.BetweenPaise, "within_paise": in.WithinPaise}})
	})
	if err != nil {
		return Settings{}, err
	}
	return s.Get(ctx, p)
}

// OrderBill is an order's e-way bill number, empty when none is typed yet.
type OrderBill struct {
	Number        string     `json:"number"`
	EnteredByName string     `json:"entered_by_name"`
	EnteredAt     *time.Time `json:"entered_at"`
}

// Bill reads an order's e-way bill number.
func (s *Service) Bill(ctx context.Context, orderID string) (OrderBill, error) {
	r, err := s.q.GetOrderEway(ctx, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return OrderBill{}, nil
	}
	if err != nil {
		return OrderBill{}, fmt.Errorf("read the order's e-way bill: %w", err)
	}
	at := r.EnteredAt
	return OrderBill{Number: r.Number, EnteredByName: r.EnteredByName, EnteredAt: &at}, nil
}

var billNumber = regexp.MustCompile(`^[0-9]{12}$`)

// SetBill keeps the e-way bill number typed on the packing screen (whoever packs orders, orders.fulfil), audited.
func (s *Service) SetBill(ctx context.Context, p *auth.Principal, orderID, number string) (OrderBill, error) {
	if p == nil || !p.May(auth.PermOrdersFulfil) {
		return OrderBill{}, problem(http.StatusForbidden, "FORBIDDEN", "Only the people who pack orders type the e-way bill number.", nil)
	}
	if !auth.IsUUID(orderID) {
		return OrderBill{}, problem(http.StatusNotFound, "NOT_FOUND", "That order is not here.", nil)
	}
	if !billNumber.MatchString(number) {
		return OrderBill{}, problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the number.",
			map[string]string{"number": "An e-way bill number is 12 digits."})
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		// Only an order whose issued invoice is over its limit takes a number.
		o, err := q.OrderGet(ctx, orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(http.StatusNotFound, "NOT_FOUND", "That order is not here.", nil)
		}
		if err != nil {
			return fmt.Errorf("read the order: %w", err)
		}
		if o.Number == nil {
			return problem(http.StatusConflict, "EWAY_NOT_NEEDED", "This order's invoice does not need an e-way bill.", nil)
		}
		inv, err := q.InvoiceForOrder(ctx, *o.Number)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read the order's invoice: %w", err)
		}
		limits, err := Limits(ctx, q)
		if err != nil {
			return err
		}
		if inv.Status != "issued" || !Needed(inv.TotalPaise, inv.Interstate, limits) {
			return problem(http.StatusConflict, "EWAY_NOT_NEEDED", "This order's invoice does not need an e-way bill.", nil)
		}
		var before map[string]any
		if was, err := q.GetOrderEway(ctx, orderID); err == nil {
			before = map[string]any{"number": was.Number}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read the order's e-way bill: %w", err)
		}
		if err := q.SetOrderEway(ctx, dbq.SetOrderEwayParams{OrderID: orderID, Number: number, EnteredByName: p.FullName}); err != nil {
			return fmt.Errorf("keep the e-way bill number: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionOrderEway, Entity: "order", EntityID: orderID,
			Before: before, After: map[string]any{"number": number}})
	})
	if err != nil {
		return OrderBill{}, err
	}
	return s.Bill(ctx, orderID)
}

// Routes registers the limits (read with Seller details, saved by the owner) and an order's e-way bill number.
func Routes(r chi.Router, s *Service) {
	reply := func(w http.ResponseWriter, r *http.Request, v any, err error) {
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, v)
	}
	r.With(auth.Require(auth.PermSellerView)).Get("/finance/eway", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.Get(ctx, p)
		reply(w, r, out, err)
	})
	r.With(auth.Require(auth.PermSellerManage)).Put("/finance/eway", func(w http.ResponseWriter, r *http.Request) {
		var in SaveInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.Save(ctx, p, in)
		reply(w, r, out, err)
	})
	r.With(auth.Require(auth.PermOrdersFulfil)).Put("/orders/{id}/eway", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Number string `json:"number" validate:"max=40"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.SetBill(ctx, p, chi.URLParam(r, "id"), in.Number)
		reply(w, r, out, err)
	})
}
