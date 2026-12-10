package orders

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/shiprocket"
)

// The return pickup (Phase 5b3, PHASE-5B-RETURNS-PLAN.md). On an approved request the people who pack and send book
// the pickup with Shiprocket (a return order from the shopper's address to ours, Shiprocket's pick of courier, the
// box the order went out in), or type a pickup booked by hand. The store then keeps the pickup, emails the shopper the
// courier, day and tracking number, and follows it with Shiprocket's tracking. Each Shiprocket step is saved as it
// works (ops.return_bookings), so a booking stopped half way goes on from there and Shiprocket never gets it twice.

// ReturnPickup is what a return's pickup came to: the courier, its tracking number, the day it comes ("2026-12-10",
// "" when not known) and, when Shiprocket did not book the pickup itself, why.
type ReturnPickup struct {
	Courier     string `json:"courier"`
	Tracking    string `json:"tracking"`
	PickupOn    string `json:"pickup_on"`
	PickupError string `json:"pickup_error"`
}

// ReturnPickupInput is a pickup booked by hand: the courier, its tracking number and, when known, the day it comes.
type ReturnPickupInput struct {
	Courier  string `json:"courier" validate:"max=200"`
	Tracking string `json:"tracking" validate:"max=80"`
	PickupOn string `json:"pickup_on" validate:"max=10"`
}

const returnNotLive = "Booking with Shiprocket works only on the live Mission Control. Here, type a pickup booked by hand."

// returnReasons is why a piece comes back, as Shiprocket's return reason reads it.
var returnReasons = map[string]string{"damaged": "Damaged piece", "wrong": "Wrong piece sent", "size": "Exchange for another size"}

// returnForPickup reads a request on an order for its pickup, or answers that it is not there.
func (s *Service) returnForPickup(ctx context.Context, id, number string) (dbq.ReturnForPickupRow, string, error) {
	number = strings.ToUpper(strings.TrimSpace(number))
	if !uuidRe.MatchString(id) || !returnNumberRe.MatchString(number) {
		return dbq.ReturnForPickupRow{}, number, notFound()
	}
	r, err := s.q.ReturnForPickup(ctx, dbq.ReturnForPickupParams{OrderID: id, Number: number})
	if errors.Is(err, pgx.ErrNoRows) {
		return r, number, notFound()
	}
	if err != nil {
		return r, number, fmt.Errorf("read the return for its pickup: %w", err)
	}
	return r, number, nil
}

// BookReturnPickup books an approved request's pickup with Shiprocket and tells the store, which emails the shopper.
// Who may: orders.fulfil (owners, admins and operations).
func (s *Service) BookReturnPickup(ctx context.Context, a Actor, id, number string) (ReturnPickup, error) {
	r, number, err := s.returnForPickup(ctx, id, number)
	if err != nil {
		return ReturnPickup{}, err
	}
	order := v(r.OrderNumber)
	switch {
	case v(r.State) != "approved":
		return ReturnPickup{}, problem(http.StatusConflict, "NOT_APPROVED", number+" is not approved and waiting for its pickup.")
	case v(r.IsTest):
		return ReturnPickup{}, problem(http.StatusConflict, "TEST_ORDER", order+" is a test order and never goes to Shiprocket. Type a pickup booked by hand instead.")
	case mobile(r.ShipPhone) == "" || strings.TrimSpace(r.ShipName) == "" || strings.TrimSpace(r.ShipLine1) == "" || strings.TrimSpace(r.ShipCity) == "" ||
		gst.StateName(r.ShipStateCode) == "" || len(digits(r.ShipPincode)) != 6:
		return ReturnPickup{}, problem(http.StatusConflict, "ADDRESS_INCOMPLETE", order+"'s address or phone is incomplete, so Shiprocket cannot collect from it. Type a pickup booked by hand instead.")
	case r.WeightG == nil || r.LengthCm == nil || r.WidthCm == nil || r.HeightCm == nil || v(r.WeightG) <= 0:
		return ReturnPickup{}, problem(http.StatusConflict, "NO_BOX", order+" went out without its box recorded, so Shiprocket cannot weigh the return. Type a pickup booked by hand instead.")
	case s.post == nil:
		return ReturnPickup{}, problem(http.StatusServiceUnavailable, "STORE_NOT_SET_UP", "Mission Control cannot reach the store yet, so the pickup cannot be booked here.")
	}
	c, err := s.shiprocketClient(ctx)
	if err != nil {
		return ReturnPickup{}, shipErr(ctx, err)
	}
	if c.Real() && !s.bookReal {
		return ReturnPickup{}, problem(http.StatusConflict, "NOT_LIVE", returnNotLive)
	}
	b, err := s.q.ClaimReturnBooking(ctx, dbq.ClaimReturnBookingParams{RequestID: r.RequestID, OrderID: id, BookedBy: staffID(a), BookedByName: nameOf(a)})
	if errors.Is(err, pgx.ErrNoRows) {
		return ReturnPickup{}, problem(http.StatusConflict, "BEING_BOOKED", "Someone is booking this pickup now. Wait a moment and look again.")
	}
	if err != nil {
		return ReturnPickup{}, fmt.Errorf("claim the return booking: %w", err)
	}
	// Released whatever happens, even when the person's request is gone, so the next try need not wait.
	defer func() {
		if err := s.q.ReleaseReturnBooking(context.WithoutCancel(ctx), r.RequestID); err != nil {
			slog.ErrorContext(ctx, "A return booking could not be let go", "return", number, "error", err)
		}
	}()
	if b.SrShipmentID == nil {
		made, err := s.createReturn(ctx, c, r, number)
		if err != nil {
			return ReturnPickup{}, err
		}
		b.SrOrderID, b.SrShipmentID = &made.OrderID, &made.ShipmentID
	}
	if b.Awb == nil {
		awb, err := c.AssignReturnAWB(ctx, *b.SrShipmentID)
		if err != nil {
			return ReturnPickup{}, shipErr(ctx, err)
		}
		name := orWord(awb.Courier, "Shiprocket")
		if err := s.q.SaveReturnBookingAwb(ctx, dbq.SaveReturnBookingAwbParams{RequestID: r.RequestID, CourierName: &name, Awb: &awb.Code}); err != nil {
			// The wallet was charged: the number is in the log so the pickup can be typed by hand with it.
			slog.ErrorContext(ctx, "Shiprocket gave a return tracking number but it could not be saved", "return", number, "tracking", awb.Code, "error", err)
			return ReturnPickup{}, fmt.Errorf("save the return tracking number: %w", err)
		}
		b.Awb, b.CourierName = &awb.Code, &name
	}
	out := ReturnPickup{Courier: v(b.CourierName), Tracking: *b.Awb}
	if b.PickupOn.Valid { // asked before, on a booking that stopped before the store heard of it
		out.PickupOn = b.PickupOn.Time.Format(time.DateOnly)
	} else {
		out.PickupOn, out.PickupError = s.askReturnPickup(ctx, c, r.RequestID, number, *b.SrShipmentID)
	}
	if err := s.tellStorePickup(ctx, a, id, number, order, out); err != nil {
		return out, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Return %s on %s booked with Shiprocket by %s, %s", number, order, a.Name, out.Courier), "tracking", out.Tracking)
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionReturnPickupBooked, Entity: "order", EntityID: id,
		After: map[string]any{"number": order, "return": number, "courier": out.Courier, "tracking": out.Tracking, "pickup_on": out.PickupOn,
			"pickup_failed": out.PickupError != ""}}); err != nil {
		slog.ErrorContext(ctx, "Return pickup booked but its audit row was not written", "return", number, "error", err)
	}
	return out, nil
}

// createReturn makes the return order in Shiprocket, from the shopper's address to the pickup address, and saves it.
func (s *Service) createReturn(ctx context.Context, c *shiprocket.Client, r dbq.ReturnForPickupRow, number string) (shiprocket.Created, error) {
	pieces, err := s.q.ReturnPickupPieces(ctx, r.RequestID)
	if err != nil {
		return shiprocket.Created{}, fmt.Errorf("read the pieces coming back: %w", err)
	}
	if len(pieces) == 0 {
		return shiprocket.Created{}, problem(http.StatusConflict, "NO_PIECES", number+" has no pieces to collect.")
	}
	home, err := c.Pickup(ctx)
	if err != nil {
		return shiprocket.Created{}, shipErr(ctx, err)
	}
	first, last, _ := strings.Cut(strings.TrimSpace(r.ShipName), " ")
	o := shiprocket.ReturnOrder{Number: number, Date: time.Now().In(gst.IST), FirstName: cell(first), LastName: cell(last), Phone: mobile(r.ShipPhone),
		Line1: cell(r.ShipLine1), Line2: cell(strings.Join(nonEmptyStr(r.ShipLine2, r.ShipLandmark), ", ")), City: cell(r.ShipCity),
		State: gst.StateName(r.ShipStateCode), Pincode: digits(r.ShipPincode), To: home, Reason: returnReasons[v(pieces[0].Reason)],
		WeightG: int(v(r.WeightG)), LengthCM: int(v(r.LengthCm)), WidthCM: int(v(r.WidthCm)), HeightCM: int(v(r.HeightCm))}
	for _, p := range pieces {
		o.Items = append(o.Items, shiprocket.Item{Name: cell(strings.Join(nonEmptyStr(v(p.ProductName), v(p.Size), p.Colour), ", ")),
			SKU: cell(v(p.Sku)), Units: int(v(p.Quantity)), PricePaise: v(p.UnitPricePaise), HSN: digits(p.Hsn)})
	}
	made, err := c.CreateReturnOrder(ctx, o)
	if err != nil {
		return made, shipErr(ctx, err)
	}
	if err := s.q.SaveReturnBookingCreated(ctx, dbq.SaveReturnBookingCreatedParams{RequestID: r.RequestID, SrOrderID: &made.OrderID, SrShipmentID: &made.ShipmentID}); err != nil {
		slog.ErrorContext(ctx, "Shiprocket made the return but it could not be saved", "return", number, "shiprocket_order", made.OrderID, "error", err)
		return made, fmt.Errorf("save the Shiprocket return: %w", err)
	}
	return made, nil
}

// askReturnPickup asks for the return's pickup and keeps what happened: the day ("" when none was given) or why not.
func (s *Service) askReturnPickup(ctx context.Context, c *shiprocket.Client, requestID, number string, shipment int64) (day, failed string) {
	day, err := c.AskPickup(ctx, shipment)
	p := dbq.SaveReturnBookingPickupParams{RequestID: requestID}
	if err != nil {
		day, failed = "", pickupWords(err)
		p.PickupError = &failed
		slog.WarnContext(ctx, "A return pickup was not booked", "return", number, "error", err)
	} else if t, perr := time.Parse(time.DateOnly, day); perr == nil {
		p.PickupOn = pgtype.Date{Time: t, Valid: true}
	} else {
		day = ""
	}
	if serr := s.q.SaveReturnBookingPickup(ctx, p); serr != nil {
		slog.ErrorContext(ctx, "The return pickup could not be saved", "return", number, "error", serr)
	}
	return day, failed
}

// AskReturnPickupAgain asks Shiprocket again for a booked return's pickup; the store hears the day it gives.
// shortcut: no claim, so two taps at once ask Shiprocket twice (the second hears "already" and is harmless); add a
// claim like BookReturnPickup's if asking twice ever costs or confuses.
func (s *Service) AskReturnPickupAgain(ctx context.Context, a Actor, id, number string) (ReturnPickup, error) {
	r, number, err := s.returnForPickup(ctx, id, number)
	if err != nil {
		return ReturnPickup{}, err
	}
	b, err := s.q.ReturnBooking(ctx, r.RequestID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (b.Awb == nil || b.SrShipmentID == nil)) {
		return ReturnPickup{}, problem(http.StatusConflict, "NOT_BOOKED", number+" was not booked with Shiprocket, so there is no pickup to ask for.")
	}
	if err != nil {
		return ReturnPickup{}, fmt.Errorf("read the return booking: %w", err)
	}
	if st := v(r.State); st != "approved" && st != "pickup_booked" {
		return ReturnPickup{}, problem(http.StatusConflict, "PICKUP_MOVED", number+" is no longer waiting for its pickup.")
	}
	c, err := s.shiprocketClient(ctx)
	if err != nil {
		return ReturnPickup{}, shipErr(ctx, err)
	}
	out := ReturnPickup{Courier: v(b.CourierName), Tracking: *b.Awb}
	out.PickupOn, out.PickupError = s.askReturnPickup(ctx, c, r.RequestID, number, *b.SrShipmentID)
	order := v(r.OrderNumber)
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionReturnPickupAsked, Entity: "order", EntityID: id,
		After: map[string]any{"number": order, "return": number, "pickup_on": out.PickupOn, "failed": out.PickupError != ""}}); err != nil {
		slog.ErrorContext(ctx, "Return pickup asked again but its audit row was not written", "return", number, "error", err)
	}
	if out.PickupError != "" {
		return out, problem(http.StatusUnprocessableEntity, "PICKUP_FAILED", out.PickupError)
	}
	return out, s.tellStorePickup(ctx, a, id, number, order, out)
}

// Clean checks a pickup typed by hand as the route does, so a connected app's preview refuses what the route would:
// the courier (up to 80 letters), a tracking number of 6 to 30 letters and numbers, and a real day or none.
func (in ReturnPickupInput) Clean() (ReturnPickup, error) {
	out := ReturnPickup{Courier: strings.TrimSpace(in.Courier), Tracking: cleanTracking(in.Tracking), PickupOn: strings.TrimSpace(in.PickupOn)}
	bad := map[string]string{}
	if out.Courier == "" || utf8.RuneCountInString(out.Courier) > 80 {
		bad["courier"] = "Choose the courier who collects it."
	}
	if !trackingRe.MatchString(out.Tracking) {
		bad["tracking"] = "Type the tracking number: 6 to 30 letters and numbers."
	}
	if _, err := time.Parse(time.DateOnly, out.PickupOn); out.PickupOn != "" && err != nil {
		bad["pickup_on"] = "Choose the day the courier comes, or leave it empty."
	}
	if len(bad) > 0 {
		return ReturnPickup{}, fieldProblem(bad)
	}
	return out, nil
}

// ReturnPickupByHand tells the store of a pickup booked outside Mission Control, as typed. Who may: orders.fulfil.
func (s *Service) ReturnPickupByHand(ctx context.Context, a Actor, id, number string, in ReturnPickupInput) (ReturnPickup, error) {
	out, err := in.Clean()
	if err != nil {
		return ReturnPickup{}, err
	}
	r, number, err := s.returnForPickup(ctx, id, number)
	if err != nil {
		return ReturnPickup{}, err
	}
	if s.post == nil {
		return ReturnPickup{}, problem(http.StatusServiceUnavailable, "STORE_NOT_SET_UP", "Mission Control cannot reach the store yet, so the pickup cannot be saved here.")
	}
	// Shiprocket already gave this return a tracking number (paid for): finish that booking instead of a second pickup.
	if b, err := s.q.ReturnBooking(ctx, r.RequestID); err == nil && b.Awb != nil {
		return ReturnPickup{}, problem(http.StatusConflict, "BOOKED_WITH_SHIPROCKET", number+" already has a Shiprocket pickup, tracking number "+*b.Awb+". Book the return pickup again to finish it.")
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return ReturnPickup{}, fmt.Errorf("read the return booking: %w", err)
	}
	order := v(r.OrderNumber)
	if err := s.tellStorePickup(ctx, a, id, number, order, out); err != nil {
		return ReturnPickup{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Return %s on %s: pickup booked by hand, typed by %s, %s", number, order, a.Name, out.Courier), "tracking", out.Tracking)
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionReturnPickupBooked, Entity: "order", EntityID: id,
		After: map[string]any{"number": order, "return": number, "courier": out.Courier, "tracking": out.Tracking, "pickup_on": out.PickupOn, "by_hand": true}}); err != nil {
		slog.ErrorContext(ctx, "Return pickup saved but its audit row was not written", "return", number, "error", err)
	}
	return out, nil
}

// tellStorePickup hands the pickup to the store, which keeps it and, the first time, emails the shopper.
func (s *Service) tellStorePickup(ctx context.Context, a Actor, id, number, order string, p ReturnPickup) error {
	body, err := json.Marshal(struct {
		Actor    string `json:"actor"`
		Courier  string `json:"courier"`
		Tracking string `json:"tracking"`
		PickupOn string `json:"pickup_on,omitempty"`
	}{"mc:" + strings.ToLower(a.ID), p.Courier, p.Tracking, p.PickupOn})
	if err != nil {
		return err
	}
	code, _, err := s.post(ctx, "/internal/v1/orders/"+id+"/returns/"+number+"/pickup", body)
	if err != nil && code == 0 {
		slog.WarnContext(ctx, "The store did not answer a return pickup", "order", order, "return", number, "error", err)
		return problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store did not answer. Try again: nothing is booked twice.")
	}
	switch code {
	case http.StatusOK:
		return nil
	case http.StatusConflict:
		return problem(http.StatusConflict, "PICKUP_MOVED", "This request is not waiting for a pickup. It may have been called off, or booked with another tracking number.")
	case http.StatusUnauthorized, http.StatusBadRequest:
		slog.ErrorContext(ctx, "The store refused a return pickup", "order", order, "return", number, "status", code)
		return problem(http.StatusBadGateway, "STORE_REFUSED", "The store refused this. Check the store connection in Integrations, then try again.")
	default:
		slog.WarnContext(ctx, "The store could not take a return pickup", "order", order, "return", number, "status", code)
		return problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store could not take the pickup just now. Try again: nothing is booked twice.")
	}
}
