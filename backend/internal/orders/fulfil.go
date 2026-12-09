package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/delivery"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Pack, dispatch and delivered (S10a1-1, step 13b-1). Mission Control moves the order itself through the store's
// order functions, which check the move, the order's version and who may make it. The audit row and, for dispatch
// and delivery, a signed notice asking the store to email the shopper are written in the same transaction, so a
// dispatch never waits on the store; the email follows when the store answers the retried notice.

// MaxCharge is the most a courier may have charged for one parcel, ₹1,00,000.
const MaxCharge = 10000000

var trackingRe = regexp.MustCompile(`^[A-Za-z0-9-]{6,30}$`)

// Moved is what a pack, dispatch or delivery answers: the order's state and version now.
type Moved struct {
	Status        string `json:"status"`
	Version       int    `json:"version"`
	InvoiceNumber string `json:"invoice_number,omitempty"` // Pack: the invoice issued with it
}

// ShipInput is the dispatch form.
type ShipInput struct {
	Courier     string `json:"courier" validate:"max=80"`
	Tracking    string `json:"tracking" validate:"max=80"`
	ChargePaise *int64 `json:"charge_paise"`
	Version     int    `json:"version" validate:"min=1"`
}

// TrackingInput corrects the tracking while the parcel is on its way.
type TrackingInput struct {
	Courier  string `json:"courier" validate:"max=80"`
	Tracking string `json:"tracking" validate:"max=80"`
	Reason   string `json:"reason" validate:"max=1200"`
	Version  int    `json:"version" validate:"min=1"`
}

func fieldProblem(fields map[string]string) error {
	return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "Please check the highlighted fields.", Fields: fields}
}

func dateOf(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

// cleanTracking trims a typed tracking number and drops the spaces people paste from a courier's page.
func cleanTracking(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), " ", "") }

// pickCourier finds the courier by name in Sales, Delivery and checks the tracking number. The tracking link is
// built from it and kept on the order, so renaming a courier later never breaks it.
func pickCourier(couriers []delivery.Courier, name, tracking string) (delivery.Courier, map[string]string) {
	bad := map[string]string{}
	var picked delivery.Courier
	for _, c := range couriers {
		if c.Name == strings.TrimSpace(name) {
			picked = c
		}
	}
	if picked.Name == "" {
		bad["courier"] = "Choose a courier from the list."
	}
	if !trackingRe.MatchString(tracking) {
		bad["tracking"] = "Type the tracking number: 6 to 30 letters and numbers."
	}
	return picked, bad
}

// CourierProblem is the dispatch form's courier and tracking check, for a preview made elsewhere (the chat tools).
func CourierProblem(couriers []delivery.Courier, name, tracking string) error {
	if _, bad := pickCourier(couriers, name, cleanTracking(tracking)); len(bad) > 0 {
		return fieldProblem(bad)
	}
	return nil
}

// moveErr turns the store's order function errors into plain answers.
func moveErr(err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return err
	}
	switch pg.Code {
	case "NR006":
		return problem(http.StatusConflict, "STALE_VERSION", "This order changed while you had it open. It is shown again as it is now.")
	case "NR005":
		return problem(http.StatusConflict, "CANNOT_MOVE", "This order cannot take that step from where it is now.")
	case "NR007":
		return notFound()
	case "NR060":
		return fieldProblem(map[string]string{"tracking": "Another order already has this tracking number."})
	case "NR062":
		return fieldProblem(map[string]string{"state_code": "This order has a GSTIN for another state, so the state stays the same."})
	case "NR061":
		return fieldProblem(map[string]string{"delivered_on": "Choose today or an earlier day, not before it left us."})
	case "22023":
		return fieldProblem(map[string]string{"tracking": "Type the tracking number: 6 to 30 letters and numbers."})
	}
	return err
}

// statusWords is each order state as a person reads it in a sentence.
var statusWords = map[string]string{
	"pending_payment": "waiting for payment", "paid": "to pack", "packed": "packed", "shipped": "on its way",
	"delivered": "delivered", "cancelled": "cancelled", "returned": "returned", "refunded": "refunded",
}

func actorOf(a Actor) string { return "mc:" + strings.ToLower(a.ID) }

func staffID(a Actor) *string {
	if auth.IsUUID(a.ID) {
		return &a.ID
	}
	return nil
}

// read finds the order a step works on.
func (s *Service) read(ctx context.Context, id string) (dbq.OrderForFulfilRow, error) {
	if !uuidRe.MatchString(id) {
		return dbq.OrderForFulfilRow{}, notFound()
	}
	o, err := s.q.OrderForFulfil(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, notFound()
	}
	if err != nil {
		return o, fmt.Errorf("read order: %w", err)
	}
	return o, nil
}

// move runs one step. Already at the step is answered as done (a double tap, or a second person a moment later), a
// state the step cannot start from is refused plainly, and check adds the step's own rule. A version that changed in
// between (STALE_VERSION) is read again and answered as done when the order reached the same step meanwhile. same,
// when set, refuses "done" for an order that reached the step with other details (another tracking number).
func (s *Service) move(ctx context.Context, id, from, to string, check, same func(o dbq.OrderForFulfilRow) error,
	run func(q *dbq.Queries, o dbq.OrderForFulfilRow) (int32, error)) (Moved, error) {
	o, err := s.read(ctx, id)
	if err != nil {
		return Moved{}, err
	}
	done := func(o dbq.OrderForFulfilRow) (Moved, error) {
		if same != nil {
			if err := same(o); err != nil {
				return Moved{}, err
			}
		}
		return Moved{Status: to, Version: int(v(o.Version))}, nil
	}
	if v(o.Status) == to {
		return done(o)
	}
	if v(o.Status) != from {
		return Moved{}, problem(http.StatusConflict, "CANNOT_MOVE", "This order is "+statusWords[v(o.Status)]+", so it cannot take that step.")
	}
	if check != nil {
		if err := check(o); err != nil {
			return Moved{}, err
		}
	}
	var version int32
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		var err error
		version, err = run(dbq.New(tx), o)
		return err
	})
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "NR006" {
			if again, rerr := s.q.OrderForFulfil(ctx, id); rerr == nil && v(again.Status) == to {
				return done(again)
			}
		}
		return Moved{}, moveErr(err)
	}
	return Moved{Status: to, Version: int(version)}, nil
}

// Pack marks a paid order packed once every piece is there: a pre-order piece waits until its batch has arrived. A
// real order's invoice is issued in the same save; when it cannot be made (a product without its HSN code, no seller
// details yet) Pack is refused with the reason and nothing changes.
func (s *Service) Pack(ctx context.Context, a Actor, id string, version int, box Box) (Moved, error) {
	var in *invoice.Input
	var invID, invNumber string
	m, err := s.move(ctx, id, "paid", "packed", func(o dbq.OrderForFulfilRow) error {
		if err := onHold(o); err != nil {
			return err
		}
		if o.Waiting {
			return problem(http.StatusConflict, "BATCH_NOT_ARRIVED", "A piece in this order waits for its batch to arrive, so it cannot be packed yet.")
		}
		// The box is asked after the order's own reasons, so a held or waiting order says why first.
		if err := box.Check(); err != nil {
			return err
		}
		if s.inv == nil || v(o.IsTest) {
			return nil
		}
		built, err := s.invoiceInput(ctx, id)
		if errors.Is(err, errNothingToInvoice) {
			return nil
		}
		if err != nil {
			return err
		}
		in = &built
		return nil
	}, s.sameBox(ctx, id, box), func(q *dbq.Queries, o dbq.OrderForFulfilRow) (int32, error) {
		if err := askedToCancel(ctx, q, id, "packing"); err != nil {
			return 0, err
		}
		n, err := q.PackOrder(ctx, dbq.PackOrderParams{OrderID: id, Actor: actorOf(a), ExpectedVersion: int32(version)}) //nolint:gosec // a small version number
		if err != nil {
			return 0, err
		}
		if err := saveBox(ctx, q, a, id, box); err != nil {
			return 0, err
		}
		after := map[string]any{"number": v(o.Number), "status": "packed", "parcel": box.audit()}
		if in != nil {
			if invID, invNumber, err = s.inv.IssueForOrder(ctx, q, invoiceActor(a), *in); err != nil {
				return 0, err
			}
			after["invoice"] = invNumber
		}
		slog.InfoContext(ctx, fmt.Sprintf("Order %s packed by %s", v(o.Number), a.Name), "invoice", invNumber)
		return n, audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrderPacked, Entity: "order", EntityID: id,
			Before: map[string]any{"number": v(o.Number), "status": "paid"}, After: after})
	})
	if err != nil {
		return m, err
	}
	if invID != "" {
		s.inv.AfterIssue(ctx, invID)
		m.InvoiceNumber = invNumber
	}
	return m, nil
}

// Ship dispatches a packed order with its courier and tracking number, and asks the store to email the shopper.
func (s *Service) Ship(ctx context.Context, a Actor, id string, in ShipInput) (Moved, error) {
	tracking := cleanTracking(in.Tracking)
	couriers, err := delivery.Couriers(ctx, s.q)
	if err != nil {
		return Moved{}, err
	}
	c, bad := pickCourier(couriers, in.Courier, tracking)
	if in.ChargePaise != nil && (*in.ChargePaise < 0 || *in.ChargePaise > MaxCharge) {
		bad["charge_paise"] = "Type what the courier charged, up to ₹1,00,000."
	}
	if len(bad) > 0 {
		return Moved{}, fieldProblem(bad)
	}
	link := delivery.TrackLink(c, tracking)
	sameParcel := func(o dbq.OrderForFulfilRow) error {
		if o.Courier == c.Name && strings.EqualFold(o.Awb, tracking) {
			return nil
		}
		return problem(http.StatusConflict, "ALREADY_SHIPPED", "This order was already dispatched with "+o.Courier+", tracking number "+o.Awb+
			". To change it, use Correct the tracking.")
	}
	ready := func(o dbq.OrderForFulfilRow) error {
		if err := onHold(o); err != nil {
			return err
		}
		// The On its way email carries the invoice, so its shopper's copy is made now if packing could not (13c-3).
		if s.inv != nil && !v(o.IsTest) {
			s.inv.ShopperCopy(ctx, v(o.Number))
		}
		return nil
	}
	var notice string
	m, err := s.move(ctx, id, "packed", "shipped", ready, sameParcel, func(q *dbq.Queries, o dbq.OrderForFulfilRow) (int32, error) {
		if err := askedToCancel(ctx, q, id, "dispatching"); err != nil {
			return 0, err
		}
		var url *string
		if link != "" {
			url = &link
		}
		n, err := q.ShipOrder(ctx, dbq.ShipOrderParams{OrderID: id, Actor: actorOf(a), Courier: c.Name, Awb: tracking, TrackUrl: url,
			ExpectedVersion: int32(in.Version)}) //nolint:gosec // a small version number
		if err != nil {
			return 0, err
		}
		if in.ChargePaise != nil {
			if err := q.SaveOrderParcel(ctx, dbq.SaveOrderParcelParams{OrderID: id, ChargePaise: in.ChargePaise, CreatedBy: staffID(a), CreatedByName: a.Name}); err != nil {
				return 0, err
			}
		}
		if notice, err = outbox.Enqueue(ctx, q, outbox.Event{Name: outbox.OrderShipped, Entity: outbox.EntityOrder, EntityID: id,
			Tags: []string{"orders"}, DedupeKey: outbox.OrderShipped + ":" + id, ActorID: a.ID}); err != nil {
			return 0, err
		}
		slog.InfoContext(ctx, fmt.Sprintf("Order %s dispatched by %s with %s", v(o.Number), a.Name, c.Name), "tracking", tracking)
		after := map[string]any{"number": v(o.Number), "status": "shipped", "courier": c.Name, "tracking": tracking}
		if in.ChargePaise != nil {
			after["charge_paise"] = *in.ChargePaise
		}
		return n, audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrderShipped, Entity: "order", EntityID: id,
			Before: map[string]any{"number": v(o.Number), "status": "packed"}, After: after})
	})
	if err == nil {
		s.sendNow(ctx, notice)
	}
	return m, err
}

// Deliver marks an order delivered on a day (today or earlier) and asks the store to email the shopper.
func (s *Service) Deliver(ctx context.Context, a Actor, id, on string, version int) (Moved, error) {
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(on))
	if err != nil {
		return Moved{}, fieldProblem(map[string]string{"delivered_on": "Choose the day it arrived."})
	}
	var notice string
	m, err := s.move(ctx, id, "shipped", "delivered", nil, nil, func(q *dbq.Queries, o dbq.OrderForFulfilRow) (int32, error) {
		// Came back to us (13b-3c): a person cannot mark it delivered while it is back with us; the courier's own
		// delivered scan says it reached the shopper after all, and settles the mark.
		if _, err := q.OpenParcelReturn(ctx, id); err == nil {
			if a != CourierActor {
				return 0, problem(http.StatusConflict, "BACK_WITH_US", "This parcel came back to us. Send it again, or take back the mark if it was a mistake.")
			}
			if _, err := q.SettleParcelReturn(ctx, dbq.SettleParcelReturnParams{OrderID: id, How: "delivered", ByName: a.Name}); err != nil {
				return 0, err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return 0, err
		}
		n, err := q.DeliverOrder(ctx, dbq.DeliverOrderParams{OrderID: id, Actor: actorOf(a), DeliveredOn: dateOf(day), ExpectedVersion: int32(version)}) //nolint:gosec // a small version number
		if err != nil {
			return 0, err
		}
		if notice, err = outbox.Enqueue(ctx, q, outbox.Event{Name: outbox.OrderDelivered, Entity: outbox.EntityOrder, EntityID: id,
			Tags: []string{"orders"}, DedupeKey: outbox.OrderDelivered + ":" + id, ActorID: a.ID}); err != nil {
			return 0, err
		}
		slog.InfoContext(ctx, fmt.Sprintf("Order %s marked delivered by %s", v(o.Number), a.Name), "on", day.Format(time.DateOnly))
		return n, audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrderDelivered, Entity: "order", EntityID: id,
			Before: map[string]any{"number": v(o.Number), "status": "shipped"}, After: map[string]any{"number": v(o.Number), "status": "delivered", "on": day.Format(time.DateOnly)}})
	})
	if err == nil {
		s.sendNow(ctx, notice)
	}
	return m, err
}

// CourierActor marks an order delivered when the courier's own scan says so (tracking step T4). Its id is no team
// member's, and the order's timeline calls it Courier.
var CourierActor = Actor{ID: "00000000-0000-4000-8000-000000000c41", Name: "Courier"}

// ist is India's time, in which a delivery day is counted.
var ist = time.FixedZone("IST", 5*60*60+30*60)

// DeliverFromCourier moves every order whose parcel the courier has delivered to delivered, on the day of that scan,
// through the same step a person presses (the rules, the audit row and the Delivered email). An order a person
// moved in the meantime is skipped. It answers how many it moved; one that fails never stops the others.
func (s *Service) DeliverFromCourier(ctx context.Context) (int, error) {
	rows, err := s.q.OrdersDeliveredByCourier(ctx)
	if err != nil {
		return 0, fmt.Errorf("read parcels the courier delivered: %w", err)
	}
	moved := 0
	var errs []error
	for _, r := range rows {
		day := r.DeliveredAt.In(ist).Format(time.DateOnly)
		if today := time.Now().In(ist).Format(time.DateOnly); day > today {
			day = today
		}
		if _, err := s.Deliver(ctx, CourierActor, v(r.ID), day, int(v(r.Version))); err != nil {
			errs = append(errs, fmt.Errorf("order %s: %w", v(r.ID), err))
			continue
		}
		moved++
	}
	return moved, errors.Join(errs...)
}

// CorrectTracking changes a wrong courier or tracking number while the parcel is on its way, with a reason, and
// asks the store to email the shopper the new one.
func (s *Service) CorrectTracking(ctx context.Context, a Actor, id string, in TrackingInput) (Moved, error) {
	return s.correctTracking(ctx, a, id, in, audit.ActionTrackingCorrected, nil)
}

// correctTracking is Correct the tracking with its audit action, and also, inside the same save, whatever then must
// change with it (Send again settles the order's came back mark).
func (s *Service) correctTracking(ctx context.Context, a Actor, id string, in TrackingInput, action string, also func(q *dbq.Queries) error) (Moved, error) {
	tracking := cleanTracking(in.Tracking)
	couriers, err := delivery.Couriers(ctx, s.q)
	if err != nil {
		return Moved{}, err
	}
	c, bad := pickCourier(couriers, in.Courier, tracking)
	reason := strings.TrimSpace(in.Reason)
	if n := utf8.RuneCountInString(reason); n < 3 || n > 300 {
		bad["reason"] = "Say why, in a few words."
	}
	if len(bad) > 0 {
		return Moved{}, fieldProblem(bad)
	}
	o, err := s.read(ctx, id)
	if err != nil {
		return Moved{}, err
	}
	if v(o.Status) != "shipped" {
		return Moved{}, problem(http.StatusConflict, "CANNOT_MOVE", "Tracking is corrected only while the parcel is on its way.")
	}
	if o.Courier == c.Name && strings.EqualFold(o.Awb, tracking) {
		return Moved{}, fieldProblem(map[string]string{"tracking": "This is the tracking number it already has. Type the new one."})
	}
	var url *string
	if link := delivery.TrackLink(c, tracking); link != "" {
		url = &link
	}
	var version int32
	var notice string
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		var err error
		version, err = q.CorrectTracking(ctx, dbq.CorrectTrackingParams{OrderID: id, Actor: actorOf(a), Courier: c.Name, Awb: tracking, TrackUrl: url,
			Note: reason, ExpectedVersion: int32(in.Version)}) //nolint:gosec // a small version number
		if err != nil {
			return err
		}
		if notice, err = outbox.Enqueue(ctx, q, outbox.Event{Name: outbox.OrderTracking, Entity: outbox.EntityOrder, EntityID: id, Tags: []string{"orders"},
			DedupeKey: fmt.Sprintf("%s:%s:%d", outbox.OrderTracking, id, version), ActorID: a.ID}); err != nil {
			return err
		}
		if also != nil {
			if err := also(q); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: action, Entity: "order", EntityID: id,
			Before: map[string]any{"number": v(o.Number)}, After: map[string]any{"number": v(o.Number), "courier": c.Name, "tracking": tracking, "reason": reason}})
	})
	if err != nil {
		return Moved{}, moveErr(err)
	}
	s.sendNow(ctx, notice)
	slog.InfoContext(ctx, fmt.Sprintf("Tracking of order %s corrected by %s", v(o.Number), a.Name), "courier", c.Name, "tracking", tracking)
	return Moved{Status: "shipped", Version: int(version)}, nil
}
