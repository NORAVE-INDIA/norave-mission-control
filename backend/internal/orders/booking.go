package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/shiprocket"
)

// Book with Shiprocket (Phase 5a2). On a packed order a person picks a courier from those that reach its pin code
// (Shiprocket's pick first) and books: Shiprocket's order is made, a tracking number taken (the wallet is charged), the
// order dispatched through Ship as by hand (courier "Shiprocket", the courier's price as the parcel charge, the
// shopper's On its way email), then the pickup asked for and the label made. Each step is saved as it works, so a
// booking stopped half way goes on from there and Shiprocket never gets the order twice.

// Booking is an order's Shiprocket booking, for its page.
type Booking struct {
	Courier     string     `json:"courier"` // the courier Shiprocket booked underneath, "" until a tracking number was taken
	Tracking    string     `json:"tracking"`
	RatePaise   *int64     `json:"rate_paise"`
	Days        *int32     `json:"days"`
	PickupOn    *time.Time `json:"pickup_on"`
	PickupError string     `json:"pickup_error"`
	LabelURL    string     `json:"label_url"` // only for people who see the address: the label carries it
	By          string     `json:"by"`
	At          time.Time  `json:"at"`
	Busy        bool       `json:"busy"` // someone is booking it now
	// Cancellable is a booking the order was not dispatched with (the dispatch was refused, or the order cancelled):
	// cancelling it in Shiprocket gives the wallet back.
	Cancellable bool `json:"cancellable"`
}

// CourierChoice is what the Book part shows: the couriers for the order's pin code, the wallet, and why booking is
// refused here when it is.
type CourierChoice struct {
	shiprocket.Couriers
	WalletPaise *int64 `json:"wallet_paise"`
	Refused     string `json:"refused,omitempty"`
}

// BookInput is the courier picked and the order's version as the person saw it.
type BookInput struct {
	CourierID int `json:"courier_id" validate:"min=0"` // 0 is Shiprocket's pick
	Version   int `json:"version" validate:"min=1"`
}

const notLive = "Booking with Shiprocket works only on the live Mission Control. Here, dispatch by hand below."

// shipErr turns what went wrong with Shiprocket into words for the person, logging what they need not see.
func shipErr(ctx context.Context, err error) error {
	var refused *shiprocket.Error
	var p *httpapi.Problem
	switch {
	case err == nil:
		return nil
	case errors.As(err, &p):
		return err
	case errors.Is(err, shiprocket.ErrNotSetUp):
		return problem(http.StatusConflict, "SHIPROCKET_NOT_SET_UP", "Shiprocket is not set up. Save its API user under Integrations, or dispatch by hand below.")
	case errors.Is(err, shiprocket.ErrNoPickup):
		return problem(http.StatusConflict, "NO_PICKUP", "Shiprocket has no pickup address. Add one in Shiprocket and mark it primary.")
	case errors.As(err, &refused):
		low := strings.ToLower(refused.Message)
		if strings.Contains(low, "balance") || strings.Contains(low, "wallet") || strings.Contains(low, "recharge") {
			return problem(http.StatusUnprocessableEntity, "WALLET_LOW", "The Shiprocket wallet is too low for this courier. Add money in Shiprocket, then book again.")
		}
		slog.WarnContext(ctx, "Shiprocket refused a booking step", "error", err)
		return problem(http.StatusUnprocessableEntity, "SHIPROCKET_REFUSED", "Shiprocket did not take it: "+strings.TrimSuffix(refused.Message, ".")+".")
	default:
		slog.ErrorContext(ctx, "Shiprocket could not be reached for a booking", "error", err)
		return problem(http.StatusServiceUnavailable, "SHIPROCKET_DOWN", "Shiprocket is not answering. Try again in a moment, or dispatch by hand below.")
	}
}

// shiprocketClient is the client, or the reason there is none.
func (s *Service) shiprocketClient(ctx context.Context) (*shiprocket.Client, error) {
	if s.ship == nil {
		return nil, shiprocket.ErrNotSetUp
	}
	return s.ship(ctx)
}

// bookable reads the order as Shiprocket needs it and refuses one it cannot take.
func (s *Service) bookable(ctx context.Context, id string) ([]dbq.ShiprocketLinesRow, error) {
	if !uuidRe.MatchString(id) {
		return nil, notFound()
	}
	rows, err := s.q.ShiprocketLines(ctx, []string{id})
	if err != nil {
		return nil, fmt.Errorf("read the order for Shiprocket: %w", err)
	}
	if len(rows) == 0 {
		return nil, notFound()
	}
	return rows, readyForShiprocket(rows[0], "")
}

// couriersFor asks Shiprocket which couriers take this parcel from the pickup address.
func couriersFor(ctx context.Context, c *shiprocket.Client, r dbq.ShiprocketLinesRow) (shiprocket.Couriers, error) {
	pick, err := c.Pickup(ctx)
	if err != nil {
		return shiprocket.Couriers{}, err
	}
	return c.Couriers(ctx, pick.Pincode, digits(r.ShipPincode), int(v(r.WeightG)))
}

// CourierChoice lists the couriers that reach a packed order's pin code for its box, Shiprocket's pick marked.
func (s *Service) CourierChoice(ctx context.Context, id string) (CourierChoice, error) {
	rows, err := s.bookable(ctx, id)
	if err != nil {
		return CourierChoice{}, err
	}
	c, err := s.shiprocketClient(ctx)
	if err != nil {
		return CourierChoice{}, shipErr(ctx, err)
	}
	list, err := couriersFor(ctx, c, rows[0])
	if err != nil {
		return CourierChoice{}, shipErr(ctx, err)
	}
	out := CourierChoice{Couriers: list}
	if c.Real() && !s.bookReal {
		out.Refused = notLive
	}
	if w, err := c.Wallet(ctx); err == nil {
		out.WalletPaise = &w
	} else {
		slog.WarnContext(ctx, "The Shiprocket wallet could not be read", "error", err)
	}
	return out, nil
}

// newOrder is the order as Shiprocket's create call takes it.
func newOrder(rows []dbq.ShiprocketLinesRow, pickup string) shiprocket.NewOrder {
	r := rows[0]
	first, last, _ := strings.Cut(strings.TrimSpace(r.ShipName), " ")
	o := shiprocket.NewOrder{Number: v(r.Number), Pickup: pickup, Date: time.Now().In(gst.IST),
		FirstName: cell(first), LastName: cell(last), Phone: mobile(r.ShipPhone),
		Line1: cell(r.ShipLine1), Line2: cell(strings.Join(nonEmptyStr(r.ShipLine2, r.ShipLandmark), ", ")),
		City: cell(r.ShipCity), State: gst.StateName(r.ShipStateCode), Pincode: digits(r.ShipPincode), DiscountPaise: v(r.DiscountPaise),
		WeightG: int(v(r.WeightG)), LengthCM: int(v(r.LengthCm)), WidthCM: int(v(r.WidthCm)), HeightCM: int(v(r.HeightCm))}
	if r.PaidAt.Valid {
		o.Date = r.PaidAt.Time.In(gst.IST)
	}
	for _, l := range rows {
		o.Items = append(o.Items, shiprocket.Item{Name: cell(strings.Join(nonEmptyStr(v(l.ProductName), v(l.Size), v(l.Colour)), ", ")),
			SKU: cell(v(l.Sku)), Units: int(v(l.Quantity)), PricePaise: v(l.UnitPricePaise), HSN: digits(l.Hsn)})
	}
	return o
}

// Book books a packed order with Shiprocket and dispatches it. A refusal after the tracking number was taken (the
// shopper asked to cancel in that moment) leaves the booking on the order, to be cancelled from its page.
func (s *Service) Book(ctx context.Context, a Actor, id string, in BookInput) (Moved, error) {
	rows, err := s.bookable(ctx, id)
	if err != nil {
		return Moved{}, err
	}
	o, err := s.read(ctx, id)
	if err != nil {
		return Moved{}, err
	}
	if err := onHold(o); err != nil {
		return Moved{}, err
	}
	c, err := s.shiprocketClient(ctx)
	if err != nil {
		return Moved{}, shipErr(ctx, err)
	}
	if c.Real() && !s.bookReal {
		return Moved{}, problem(http.StatusConflict, "NOT_LIVE", notLive)
	}
	b, err := s.q.ClaimBooking(ctx, dbq.ClaimBookingParams{OrderID: id, BookedBy: staffID(a), BookedByName: nameOf(a)})
	if errors.Is(err, pgx.ErrNoRows) {
		return Moved{}, problem(http.StatusConflict, "BEING_BOOKED", "Someone is booking this order now. Wait a moment and look again.")
	}
	if err != nil {
		return Moved{}, fmt.Errorf("claim the booking: %w", err)
	}
	// Released whatever happens, even when the person's request is gone, so the next try need not wait.
	defer func() {
		if err := s.q.ReleaseBooking(context.WithoutCancel(ctx), id); err != nil {
			slog.ErrorContext(ctx, "A booking could not be let go", "order", v(o.Number), "error", err)
		}
	}()
	number := v(o.Number)
	// The courier is checked again first, before Shiprocket gets the order: the list on the screen may be old, its
	// price is what is kept, and a parcel no courier takes never becomes a stray order in Shiprocket.
	var chosen *shiprocket.Courier
	if b.Awb == nil {
		list, err := couriersFor(ctx, c, rows[0])
		if err != nil {
			return Moved{}, shipErr(ctx, err)
		}
		chosen = courierOf(list, in.CourierID)
		if chosen == nil && in.CourierID == 0 {
			return Moved{}, problem(http.StatusUnprocessableEntity, "NO_COURIER", number+": no courier takes this parcel to its pin code. Put the address right or dispatch it by hand.")
		}
		if chosen == nil {
			return Moved{}, problem(http.StatusUnprocessableEntity, "COURIER_GONE", "That courier no longer takes this parcel. Choose again.")
		}
	}
	if b.SrShipmentID == nil {
		pick, err := c.Pickup(ctx)
		if err != nil {
			return Moved{}, shipErr(ctx, err)
		}
		made, err := c.CreateOrder(ctx, newOrder(rows, pick.Name))
		if err != nil {
			return Moved{}, shipErr(ctx, err)
		}
		if err := s.q.SaveBookingCreated(ctx, dbq.SaveBookingCreatedParams{OrderID: id, SrOrderID: &made.OrderID, SrShipmentID: &made.ShipmentID}); err != nil {
			slog.ErrorContext(ctx, "Shiprocket made the order but it could not be saved", "order", number, "shiprocket_order", made.OrderID, "error", err)
			return Moved{}, fmt.Errorf("save the Shiprocket order: %w", err)
		}
		b.SrOrderID, b.SrShipmentID = &made.OrderID, &made.ShipmentID
	}
	if b.Awb == nil {
		awb, err := c.AssignAWB(ctx, *b.SrShipmentID, chosen.ID)
		if err != nil {
			return Moved{}, shipErr(ctx, err)
		}
		name := orWord(awb.Courier, chosen.Name)
		rate, days := chosen.RatePaise, int32(min(max(chosen.Days, 0), 60))                                                           //nolint:gosec // clamped to 0..60
		if err := s.q.SaveBookingAwb(ctx, dbq.SaveBookingAwbParams{OrderID: id, CourierID: ptr(int32(chosen.ID)), CourierName: &name, //nolint:gosec // a courier id
			Awb: &awb.Code, RatePaise: &rate, Days: &days}); err != nil {
			// The wallet was charged: the number is in the log so the order can be dispatched by hand with it.
			slog.ErrorContext(ctx, "Shiprocket gave a tracking number but it could not be saved", "order", number, "tracking", awb.Code, "error", err)
			return Moved{}, fmt.Errorf("save the tracking number: %w", err)
		}
		b.Awb, b.CourierName, b.RatePaise = &awb.Code, &name, &rate
	}
	m, err := s.Ship(ctx, a, id, ShipInput{Courier: ShiprocketCourier, Tracking: *b.Awb, ChargePaise: b.RatePaise, Version: in.Version})
	if err != nil {
		return m, err
	}
	day := s.askPickup(ctx, c, id, number, *b.SrShipmentID)
	s.makeLabel(ctx, c, id, number, *b.SrShipmentID)
	slog.InfoContext(ctx, fmt.Sprintf("Order %s booked with Shiprocket by %s, %s", number, a.Name, v(b.CourierName)), "tracking", *b.Awb)
	return m, audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrderBooked, Entity: "order", EntityID: id,
		After: map[string]any{"number": number, "courier": v(b.CourierName), "tracking": *b.Awb, "charge_paise": v(b.RatePaise), "pickup_on": day}})
}

// courierOf finds the courier with this id in the list; id 0 is Shiprocket's pick, or the first courier when it
// named none (the same courier the order's page chooses first). nil when it is not there.
func courierOf(list shiprocket.Couriers, id int) *shiprocket.Courier {
	want := id
	if id == 0 {
		want = list.Recommended
	}
	for i := range list.List {
		if list.List[i].ID == want {
			return &list.List[i]
		}
	}
	if id == 0 && len(list.List) > 0 {
		return &list.List[0]
	}
	return nil
}

// askPickup asks for the pickup and keeps what happened; it answers the day, "" when none was given or it failed.
func (s *Service) askPickup(ctx context.Context, c *shiprocket.Client, id, number string, shipment int64) string {
	day, err := c.AskPickup(ctx, shipment)
	p := dbq.SaveBookingPickupParams{OrderID: id}
	if err != nil {
		p.PickupError = ptr(pickupWords(err))
		slog.WarnContext(ctx, "A pickup was not booked", "order", number, "error", err)
	} else if t, perr := time.Parse("2006-01-02", day); perr == nil {
		p.PickupOn = pgtype.Date{Time: t, Valid: true}
	}
	if serr := s.q.SaveBookingPickup(ctx, p); serr != nil {
		slog.ErrorContext(ctx, "The pickup could not be saved", "order", number, "error", serr)
	}
	return day
}

// pickupWords is why Shiprocket did not book a pickup, in Shiprocket's own words when it gave some.
func pickupWords(err error) string {
	words := "Shiprocket did not book the pickup."
	var refused *shiprocket.Error
	if errors.As(err, &refused) && refused.Message != "" {
		words = "Shiprocket did not book the pickup: " + strings.TrimSuffix(refused.Message, ".") + "."
	}
	return clipWords(words, 300)
}

// makeLabel makes the label when it can; a missing one is made again with Ask for the pickup again.
func (s *Service) makeLabel(ctx context.Context, c *shiprocket.Client, id, number string, shipment int64) {
	u, err := c.Label(ctx, shipment)
	if err == nil {
		err = s.q.SaveBookingLabel(ctx, dbq.SaveBookingLabelParams{OrderID: id, LabelUrl: &u})
	}
	if err != nil {
		slog.WarnContext(ctx, "The Shiprocket label was not made", "order", number, "error", err)
	}
}

// AskPickupAgain asks for the pickup of a booked, dispatched order again, and makes its label if it has none.
func (s *Service) AskPickupAgain(ctx context.Context, a Actor, id string) error {
	b, o, err := s.booking(ctx, id)
	if err != nil {
		return err
	}
	if b.Awb == nil || !strings.EqualFold(o.Awb, v(b.Awb)) || v(o.Status) != "shipped" {
		return problem(http.StatusConflict, "NOT_BOOKED", "This order was not dispatched with a Shiprocket booking, so there is no pickup to ask for.")
	}
	c, err := s.shiprocketClient(ctx)
	if err != nil {
		return shipErr(ctx, err)
	}
	number := v(o.Number)
	day := s.askPickup(ctx, c, id, number, v(b.SrShipmentID))
	if b.LabelUrl == nil {
		s.makeLabel(ctx, c, id, number, v(b.SrShipmentID))
	}
	after, err := s.q.OrderBooking(ctx, id)
	if err != nil {
		return fmt.Errorf("read the booking: %w", err)
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionPickupAsked, Entity: "order", EntityID: id,
		After: map[string]any{"number": number, "pickup_on": day, "failed": after.PickupError != nil}}); err != nil {
		return err
	}
	if after.PickupError != nil {
		return problem(http.StatusUnprocessableEntity, "PICKUP_FAILED", *after.PickupError)
	}
	return nil
}

// CancelBooking cancels in Shiprocket a booking the order was not dispatched with, giving the wallet back, so the
// order can be dispatched another way or booked again.
func (s *Service) CancelBooking(ctx context.Context, a Actor, id string) error {
	b, o, err := s.booking(ctx, id)
	if err != nil {
		return err
	}
	if b.Awb != nil && strings.EqualFold(o.Awb, v(b.Awb)) {
		return problem(http.StatusConflict, "DISPATCHED", "This order left with this booking. To stop the parcel, speak to Shiprocket.")
	}
	if _, err := s.q.ClaimBooking(ctx, dbq.ClaimBookingParams{OrderID: id, BookedBy: staffID(a), BookedByName: nameOf(a)}); errors.Is(err, pgx.ErrNoRows) {
		return problem(http.StatusConflict, "BEING_BOOKED", "Someone is booking this order now. Wait a moment and look again.")
	} else if err != nil {
		return fmt.Errorf("claim the booking: %w", err)
	}
	if b.SrOrderID != nil {
		c, err := s.shiprocketClient(ctx)
		if err == nil {
			err = c.Cancel(ctx, *b.SrOrderID)
		}
		if err != nil {
			_ = s.q.ReleaseBooking(context.WithoutCancel(ctx), id)
			return shipErr(ctx, err)
		}
	}
	if err := s.q.DeleteBooking(ctx, id); err != nil {
		return fmt.Errorf("drop the booking: %w", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Shiprocket booking of order %s cancelled by %s", v(o.Number), a.Name), "tracking", v(b.Awb))
	return audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionBookingCancelled, Entity: "order", EntityID: id,
		Before: map[string]any{"number": v(o.Number), "courier": v(b.CourierName), "tracking": v(b.Awb), "charge_paise": v(b.RatePaise)}})
}

// booking reads an order and its booking, or answers that it has none.
func (s *Service) booking(ctx context.Context, id string) (dbq.OrderBookingRow, dbq.OrderForFulfilRow, error) {
	o, err := s.read(ctx, id)
	if err != nil {
		return dbq.OrderBookingRow{}, o, err
	}
	b, err := s.q.OrderBooking(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, o, problem(http.StatusConflict, "NOT_BOOKED", "This order has no Shiprocket booking.")
	}
	if err != nil {
		return b, o, fmt.Errorf("read the booking: %w", err)
	}
	return b, o, nil
}

// bookingOf adds the booking to the order page. The label carries the address, so it goes only with the contact.
func (s *Service) bookingOf(ctx context.Context, d *Detail, withContact bool) error {
	b, err := s.q.OrderBooking(ctx, d.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the booking: %w", err)
	}
	busy := b.ClaimedAt != nil && time.Since(*b.ClaimedAt) < 2*time.Minute
	if b.SrOrderID == nil && !busy {
		return nil // refused before Shiprocket got anything: there is no booking to show
	}
	out := &Booking{Courier: v(b.CourierName), Tracking: v(b.Awb), RatePaise: b.RatePaise, Days: b.Days, PickupError: v(b.PickupError),
		By: b.BookedByName, At: b.CreatedAt, Busy: busy}
	if b.PickupOn.Valid {
		out.PickupOn = &b.PickupOn.Time
	}
	if withContact {
		out.LabelURL = v(b.LabelUrl)
	}
	out.Cancellable = b.SrOrderID != nil && (b.Awb == nil || !strings.EqualFold(d.Tracking, v(b.Awb)))
	d.Booking = out
	return nil
}

func ptr[T any](x T) *T { return &x }

func orWord(s, or string) string {
	if strings.TrimSpace(s) == "" {
		return or
	}
	return s
}

func clipWords(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
