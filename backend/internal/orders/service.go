// Package orders is Mission Control's side of the store's orders (S9a-3): the list, one order with its lines,
// payments, refunds and timeline, and a batch's orders. The store writes every order; this package only reads them.
// The delivery address copy, phone and GSTIN are returned only to people with orders.view_contact.
package orders

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/eway"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Statuses an order can be in; the filter accepts only these.
var Statuses = map[string]bool{
	"pending_payment": true, "paid": true, "packed": true, "shipped": true, "delivered": true,
	"cancelled": true, "returned": true, "refunded": true,
	"held": true, // On hold: paid or packed orders with a hold (13b-2a), a list of its own
	// The shopper asked to cancel (S10a1-2): a list of its own, left out of To pack until it is settled.
	"cancel_requested": true,
	// Refunded in the last 7 days, real orders only (D1): the list behind the dashboard's Refunds tile.
	"refunds": true,
	// A return or exchange in progress (5b2): a list of its own, those waiting for an answer first.
	"returns": true,
}

// Service reads the store's orders.
type Service struct {
	db   auth.DB
	q    *dbq.Queries
	post StorePost
	inv  *invoice.Service   // nil: Pack makes no invoice (tests of other steps)
	out  *outbox.Dispatcher // sends the store's notices right after the save; nil leaves them to the scheduled tick
	// files and bucket keep packing photos in the private bucket (13b-3b); nil leaves photos off.
	files  PhotoFiles
	bucket string
	// ship reads the Shiprocket API user (Phase 5a); nil leaves Shiprocket out.
	ship ShiprocketNow
	// bookReal lets bookings go to the real Shiprocket, which costs money: production only (5a2).
	bookReal bool
	// mediaBase is the public address of product photos, for the new order alert; empty leaves the photos out.
	mediaBase string
	// alertTests lets the team's alerts go out for an order whose shopper's address can never get email: only the
	// alert tests turn it on, so the database tests' orders never fill the team's inbox.
	alertTests bool
}

// NewService builds the service.
func NewService(d auth.DB) *Service { return &Service{db: d, q: dbq.New(d)} }

// Row is one order in a list.
type Row struct {
	ID string `json:"id"`
	// Version is the order's version, for a change made from the list (packing together, 13b-4); 0 in a batch's list.
	Version    int        `json:"version,omitempty"`
	Number     string     `json:"number"`
	Shopper    string     `json:"shopper"`
	Email      string     `json:"email"`
	Status     string     `json:"status"`
	TotalPaise int64      `json:"total_paise"`
	Pieces     int32      `json:"pieces"`
	PayMethod  string     `json:"pay_method"`
	PayStatus  string     `json:"pay_status"`
	PieceNos   []int32    `json:"piece_nos,omitempty"`
	IsTest     bool       `json:"is_test"`
	Gift       bool       `json:"gift"`
	CreatedAt  time.Time  `json:"created_at"`
	PaidAt     *time.Time `json:"paid_at"`
	// LeaveBy is the day the order should leave us (YYYY-MM-DD), empty when no line has one. Waiting says a
	// pre-order piece waits for its batch (WaitingBatch) to arrive.
	LeaveBy      string     `json:"leave_by"`
	Waiting      bool       `json:"waiting"`
	WaitingBatch int32      `json:"waiting_batch"`
	Courier      string     `json:"courier"`
	Tracking     string     `json:"tracking"`
	ShippedAt    *time.Time `json:"shipped_at"`
	DeliveredAt  *time.Time `json:"delivered_at"`
	HoldReason   string     `json:"hold_reason"`
	// CancelRequestedAt is when the shopper asked to cancel, while the request is open (S10a1-2).
	CancelRequestedAt *time.Time `json:"cancel_requested_at"`
	// RoadDays is the IST days an order on its way has been on the road; LongOnRoad says it passed the line set in
	// Sales, Delivery (13b-3a).
	RoadDays   int32 `json:"road_days"`
	LongOnRoad bool  `json:"long_on_road"`
	// CameBack says the parcel is back with us, waiting to be sent again or refunded (13b-3c).
	CameBack bool `json:"came_back"`
	// ReturnState is the step of the return or exchange in progress, empty when none (5b2); ReturnExchange says a
	// piece changes size.
	ReturnState    string `json:"return_state"`
	ReturnExchange bool   `json:"return_exchange"`
}

// Page is one page of orders and how many there are in all.
type Page struct {
	Items []Row `json:"items"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Size  int   `json:"size"`
}

// Filter narrows the list. Contact is true for people who may see the shopper's name and email (orders.view_contact).
type Filter struct {
	Status, Q  string
	Page, Size int
	Contact    bool
}

// Address is the copy of the delivery address taken at Pay.
type Address struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Line1    string `json:"line1"`
	Line2    string `json:"line2"`
	Landmark string `json:"landmark"`
	City     string `json:"city"`
	State    string `json:"state"`
	// StateCode fills the address form's state choice (13b-2b).
	StateCode string `json:"state_code"`
	Pincode   string `json:"pincode"`
	Note      string `json:"note"`
	GSTIN     string `json:"gstin"`
}

// Line is one thing bought.
type Line struct {
	ID             string `json:"id"`
	ProductName    string `json:"product_name"`
	SKU            string `json:"sku"`
	Size           string `json:"size"`
	Colour         string `json:"colour"`
	UnitPricePaise int64  `json:"unit_price_paise"`
	Quantity       int32  `json:"quantity"`
	LineTotalPaise int64  `json:"line_total_paise"`
	// DiscountPaise is a redeem code's saving on this line (Phase 7); the line cost its total less it.
	DiscountPaise int64   `json:"discount_paise"`
	BatchID       string  `json:"batch_id"`
	BatchNumber   int32   `json:"batch_number"`
	DispatchBy    string  `json:"dispatch_by"`
	PieceNos      []int32 `json:"piece_nos"`
	// Arrived is false while a pre-order piece's batch has not arrived, so the order cannot be packed yet.
	Arrived bool `json:"arrived"`
	// Barcode is the size's barcode now ("" when it has none), so each piece can be scanned into the box.
	Barcode string `json:"barcode"`
	// Barcodes is every code the size ever had, the replaced ones included, for scanning older labels.
	Barcodes []string `json:"barcodes"`
	// SentBack: on an exchange order (5b5), the shopper's own piece going back to them, not a new one.
	SentBack bool `json:"sent_back"`
}

// Payment is one attempt to pay.
type Payment struct {
	ID                string     `json:"id"`
	Engine            string     `json:"engine"`
	Mode              string     `json:"mode"`
	ProviderOrderID   string     `json:"provider_order_id"`
	ProviderPaymentID string     `json:"provider_payment_id"`
	AmountPaise       int64      `json:"amount_paise"`
	Status            string     `json:"status"`
	Method            string     `json:"method"`
	FailureReason     string     `json:"failure_reason"`
	CapturedAt        *time.Time `json:"captured_at"`
	CreatedAt         time.Time  `json:"created_at"`
}

// Refund is money sent back.
type Refund struct {
	ID               string    `json:"id"`
	AmountPaise      int64     `json:"amount_paise"`
	Reason           string    `json:"reason"`
	ProviderRefundID string    `json:"provider_refund_id"`
	Status           string    `json:"status"`
	By               string    `json:"by"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Event is one step on the timeline.
type Event struct {
	From string    `json:"from"`
	To   string    `json:"to"`
	By   string    `json:"by"`
	Note string    `json:"note"`
	At   time.Time `json:"at"`
}

// Email is one order email the store tried: kind is paid, unfilled or cancelled; status is sent, failed or
// not_set_up.
type Email struct {
	Kind   string    `json:"kind"`
	Status string    `json:"status"`
	At     time.Time `json:"at"`
}

// Detail is one order in full.
type Detail struct {
	ID            string `json:"id"`
	Number        string `json:"number"`
	Email         string `json:"email"`
	CustomerID    string `json:"customer_id"`
	Status        string `json:"status"`
	SubtotalPaise int64  `json:"subtotal_paise"`
	ShippingPaise int64  `json:"shipping_paise"`
	DiscountPaise int64  `json:"discount_paise"`
	TotalPaise    int64  `json:"total_paise"`
	// Code is the redeem code the order was made with, as typed into the store ("" for none).
	Code         string     `json:"code"`
	Shopper      string     `json:"shopper"`
	Address      *Address   `json:"address"`
	PayEngine    string     `json:"pay_engine"`
	PayMode      string     `json:"pay_mode"`
	IsTest       bool       `json:"is_test"`
	CreatedAt    time.Time  `json:"created_at"`
	PaidAt       *time.Time `json:"paid_at"`
	CancelledAt  *time.Time `json:"cancelled_at"`
	CancelReason string     `json:"cancel_reason"`
	Version      int32      `json:"version"`
	Courier      string     `json:"courier"`
	Tracking     string     `json:"tracking"`
	TrackURL     string     `json:"tracking_url"`
	ShippedAt    *time.Time `json:"shipped_at"`
	DeliveredAt  *time.Time `json:"delivered_at"`
	// ChargePaise is what the courier charged for the parcel, typed at dispatch; nil when not typed or not shown.
	ChargePaise *int64 `json:"charge_paise"`
	// ExchangeOf is the order whose return this exchange order settles (5b5), by id and number; "" otherwise.
	ExchangeOfID string `json:"exchange_of_id"`
	ExchangeOf   string `json:"exchange_of"`
	// Gift (U7): the shopper sent it as a gift, so no prices go in the box. GiftNote is the card's words, only for people
	// who see contact details; GiftHasNote says a note is there for everyone else, and GiftPrintable that the card's
	// typeface holds every sign of it (an emoji it does not).
	Gift          bool      `json:"gift"`
	GiftNote      string    `json:"gift_note"`
	GiftHasNote   bool      `json:"gift_has_note"`
	GiftPrintable bool      `json:"gift_printable"`
	Lines         []Line    `json:"lines"`
	Payments      []Payment `json:"payments"`
	Refunds       []Refund  `json:"refunds"`
	Timeline      []Event   `json:"timeline"`
	Emails        []Email   `json:"emails"`
	// Hold is set while the order is held (13b-2a). Notes are the team's own, only for people who see contact details.
	Hold *Hold `json:"hold"`
	// CameBack is set while the parcel is back with us (13b-3c), waiting to be sent again or refunded.
	CameBack *CameBack `json:"came_back"`
	// Box is the box it went out in (13b-3b), once packed.
	Box *BoxInfo `json:"box"`
	// AddressCheck is what the address check before dispatch found on the current address (5a1); nil when nothing.
	AddressCheck *AddressCheck `json:"address_check"`
	// Booking is the Shiprocket booking (5a2), nil when none was made.
	Booking *Booking `json:"booking"`
	Notes   []Note   `json:"notes"`
	// States is the state list for the address form, only while the address can still be changed (13b-2b).
	States []gst.State `json:"states,omitempty"`
	// Invoice is the order's invoice, issued at packing (13c-1); only for people who pack or keep the invoices.
	Invoice *invoice.OrderInvoice `json:"invoice"`
	// Eway is the e-way bill number typed for an invoice over its limit (13e); nil when none is needed.
	Eway *eway.OrderBill `json:"eway"`
	// Vouchers are the receipt for the money and the refund voucher when it went back (13c-4), numbered by the store.
	Vouchers []Voucher `json:"vouchers"`
	// Parcel is where the parcel is from the courier's scans (tracking step T4); nil before the first scan.
	Parcel *Parcel `json:"parcel"`
	// TrackKey opens the shopper's own tracking page, once the On its way email was written.
	TrackKey string `json:"track_key"`
	// CancelRequests are the shopper's requests to cancel, the newest first (S10a1-2).
	CancelRequests []CancelRequest `json:"cancel_requests"`
	// Tickets are Help with this order on it, the newest first (S10a1-3).
	Tickets []OrderTicket `json:"tickets"`
	// Returns are the shopper's return and exchange requests, the newest first (5b2).
	Returns []ReturnRequest `json:"returns"`
}

// Parcel is the parcel's progress for the team: our step, the expected day, when the store last heard, and every
// scan with the courier's own words.
type Parcel struct {
	Step          string        `json:"step"`
	ExpectedBy    *time.Time    `json:"expected_by"`
	LastTrackedAt *time.Time    `json:"last_tracked_at"`
	Events        []ParcelEvent `json:"events"`
}

// ParcelEvent is one scan.
type ParcelEvent struct {
	At       time.Time `json:"at"`
	Step     string    `json:"step"`
	City     string    `json:"city"`
	Activity string    `json:"activity"`
}

// Voucher is a GST receipt or refund voucher of the order.
type Voucher struct {
	Kind        string    `json:"kind"`
	Number      string    `json:"number"`
	AmountPaise int64     `json:"amount_paise"`
	IssuedOn    time.Time `json:"issued_on"`
}

func notFound() error {
	return &httpapi.Problem{Status: http.StatusNotFound, Code: "ORDER_NOT_FOUND", Message: "That order is not here."}
}

func invalid(field, msg string) error {
	return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: map[string]string{field: msg}}
}

// v reads a column the contract snapshot marks as nullable; the store's own constraints keep them filled.
func v[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func at(t pgtype.Timestamptz) time.Time { return t.Time.UTC() }

func atOrNil(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	u := t.Time.UTC()
	return &u
}

// likeEscape makes % and _ in a search plain letters, so "NRV_12" never matches "NRVA12".
var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// hide leaves out a shopper's detail for people without orders.view_contact.
func hide(s string, show bool) string {
	if !show {
		return ""
	}
	return s
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// List returns one page of orders.
func (s *Service) List(ctx context.Context, f Filter) (Page, error) {
	if f.Status != "" && !Statuses[f.Status] {
		return Page{}, invalid("status", "Choose a status from the list.")
	}
	q := strings.TrimSpace(f.Q)
	if len(q) > 100 {
		return Page{}, invalid("q", "Search with up to 100 letters.")
	}
	rows, err := s.q.OrdersList(ctx, dbq.OrdersListParams{
		Status: orNil(f.Status), Q: orNil(likeEscape.Replace(q)), Contact: f.Contact,
		PageSize: int32(f.Size), PageOffset: int32((f.Page - 1) * f.Size), //nolint:gosec // checked by the handler
	})
	if err != nil {
		return Page{}, fmt.Errorf("list orders: %w", err)
	}
	out := Page{Items: make([]Row, 0, len(rows)), Page: f.Page, Size: f.Size}
	for _, r := range rows {
		out.Total = r.TotalRows
		out.Items = append(out.Items, Row{
			ID: r.ID, Number: v(r.Number), Shopper: hide(r.ShipName, f.Contact), Email: hide(r.Email, f.Contact), Status: v(r.Status),
			TotalPaise: v(r.TotalPaise), Pieces: r.Pieces, PayMethod: r.PayMethod, PayStatus: r.PayStatus,
			IsTest: v(r.IsTest), Gift: r.Gift, CreatedAt: at(r.CreatedAt), PaidAt: atOrNil(r.PaidAt), Version: int(v(r.Version)),
			LeaveBy: dayOf(r.LeaveBy), Waiting: r.Waiting, WaitingBatch: r.WaitingBatch, Courier: r.Courier, Tracking: r.Awb,
			ShippedAt: atOrNil(r.ShippedAt), DeliveredAt: atOrNil(r.DeliveredAt), HoldReason: r.HoldReason,
			CancelRequestedAt: atOrNil(r.CancelRequestedAt), RoadDays: r.RoadDays, LongOnRoad: r.LongOnRoad, CameBack: r.CameBack,
			ReturnState: r.ReturnState, ReturnExchange: r.ReturnExchange,
		})
	}
	return out, nil
}

// Counts is how many orders are in each state, for the tabs.
func (s *Service) Counts(ctx context.Context) (map[string]int32, error) {
	rows, err := s.q.OrderStatusCounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("count orders: %w", err)
	}
	out := map[string]int32{}
	for _, r := range rows {
		out[r.Status] = r.N
	}
	return out, nil
}

// dayOf is a database day as YYYY-MM-DD, empty when not set.
func dayOf(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(time.DateOnly)
}

// ByBatch returns one page of the paid and later orders holding pieces of a batch. contact adds the shopper's name and email.
func (s *Service) ByBatch(ctx context.Context, batchID string, page, size int, contact bool) (Page, error) {
	if !uuidRe.MatchString(batchID) {
		return Page{}, &httpapi.Problem{Status: http.StatusNotFound, Code: "BATCH_NOT_FOUND", Message: "That batch is not here."}
	}
	rows, err := s.q.OrdersByBatch(ctx, dbq.OrdersByBatchParams{BatchID: batchID, PageSize: int32(size), PageOffset: int32((page - 1) * size)}) //nolint:gosec // checked by the handler
	if err != nil {
		return Page{}, fmt.Errorf("list batch orders: %w", err)
	}
	out := Page{Items: make([]Row, 0, len(rows)), Page: page, Size: size}
	for _, r := range rows {
		out.Total = r.TotalRows
		out.Items = append(out.Items, Row{
			ID: r.ID, Number: v(r.Number), Shopper: hide(r.ShipName, contact), Email: hide(r.Email, contact), Status: v(r.Status),
			TotalPaise: v(r.TotalPaise), Pieces: r.Pieces, PieceNos: r.PieceNos, IsTest: v(r.IsTest), Gift: r.Gift,
			CreatedAt: at(r.CreatedAt), PaidAt: atOrNil(r.PaidAt),
		})
	}
	return out, nil
}

// byName shows who did it: a team member by name, the store or the shopper in words.
func byName(actor, name string) string {
	switch {
	case name != "":
		return name
	case actor == "store":
		return "Store"
	case actor == "shopper":
		return "Shopper"
	case actor == "mc:"+CourierActor.ID:
		return CourierActor.Name
	case strings.HasPrefix(actor, "mc:"):
		return "A former team member"
	}
	return actor
}

// Get returns one order. withContact adds the shopper's name and email, the address copy, phone and GSTIN.
func (s *Service) Get(ctx context.Context, id string, withContact bool) (Detail, error) {
	if !uuidRe.MatchString(id) {
		return Detail{}, notFound()
	}
	o, err := s.q.OrderGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, notFound()
	}
	if err != nil {
		return Detail{}, fmt.Errorf("get order: %w", err)
	}
	d := Detail{
		ID: o.ID, Number: v(o.Number), Email: hide(o.Email, withContact), CustomerID: hide(o.CustomerID, withContact), Status: v(o.Status),
		SubtotalPaise: v(o.SubtotalPaise), ShippingPaise: v(o.ShippingPaise), DiscountPaise: v(o.DiscountPaise), Code: o.Code,
		TotalPaise: v(o.TotalPaise), Shopper: hide(o.ShipName, withContact), PayEngine: o.PayEngine, PayMode: o.PayMode,
		IsTest: v(o.IsTest), CreatedAt: at(o.CreatedAt), PaidAt: atOrNil(o.PaidAt), CancelledAt: atOrNil(o.CancelledAt),
		CancelReason: o.CancelReason, Version: v(o.Version), Courier: o.Courier, Tracking: o.Awb, TrackURL: o.TrackUrl,
		ShippedAt: atOrNil(o.ShippedAt), DeliveredAt: atOrNil(o.DeliveredAt), ChargePaise: o.ChargePaise,
		ExchangeOfID: o.ExchangeOfID, ExchangeOf: o.ExchangeOf,
		Gift: o.Gift, GiftNote: hide(o.GiftNote, withContact), GiftHasNote: o.GiftNote != "", GiftPrintable: o.Gift && notePrintable(o.GiftNote),
	}
	if withContact && o.ShipLine1 != "" {
		d.Address = &Address{
			Name: o.ShipName, Phone: o.ShipPhone, Line1: o.ShipLine1, Line2: o.ShipLine2, Landmark: o.ShipLandmark,
			City: o.ShipCity, State: gst.StateName(o.ShipStateCode), StateCode: o.ShipStateCode, Pincode: o.ShipPincode, Note: o.ShipNote, GSTIN: o.Gstin,
		}
		if d.Status == "paid" {
			d.States = addressStates()
		}
	}
	lines, err := s.q.OrderLines(ctx, id)
	if err != nil {
		return Detail{}, fmt.Errorf("order lines: %w", err)
	}
	d.Lines = make([]Line, 0, len(lines))
	for _, l := range lines {
		day := ""
		if l.DispatchBy.Valid {
			day = l.DispatchBy.Time.Format(time.DateOnly)
		}
		d.Lines = append(d.Lines, Line{
			ID: l.ID, ProductName: v(l.ProductName), SKU: v(l.Sku), Size: v(l.Size), Colour: v(l.Colour),
			UnitPricePaise: v(l.UnitPricePaise), Quantity: v(l.Quantity), LineTotalPaise: v(l.LineTotalPaise), DiscountPaise: v(l.DiscountPaise),
			BatchID: l.BatchID, BatchNumber: l.BatchNumber, DispatchBy: day, PieceNos: l.PieceNos, Arrived: l.Arrived, Barcode: l.Barcode, Barcodes: l.Barcodes,
			SentBack: l.SentBack,
		})
	}
	pays, err := s.q.OrderPayments(ctx, id)
	if err != nil {
		return Detail{}, fmt.Errorf("order payments: %w", err)
	}
	d.Payments = make([]Payment, 0, len(pays))
	for _, p := range pays {
		d.Payments = append(d.Payments, Payment{
			ID: p.ID, Engine: v(p.Engine), Mode: v(p.Mode), ProviderOrderID: v(p.ProviderOrderID),
			ProviderPaymentID: p.ProviderPaymentID, AmountPaise: v(p.AmountPaise), Status: v(p.Status), Method: p.Method,
			FailureReason: p.FailureReason, CapturedAt: atOrNil(p.CapturedAt), CreatedAt: at(p.CreatedAt),
		})
	}
	refunds, err := s.q.OrderRefunds(ctx, id)
	if err != nil {
		return Detail{}, fmt.Errorf("order refunds: %w", err)
	}
	d.Refunds = make([]Refund, 0, len(refunds))
	for _, r := range refunds {
		d.Refunds = append(d.Refunds, Refund{
			ID: r.ID, AmountPaise: v(r.AmountPaise), Reason: v(r.Reason), ProviderRefundID: r.ProviderRefundID,
			Status: v(r.Status), By: byName(v(r.Actor), r.ActorName), CreatedAt: at(r.CreatedAt), UpdatedAt: at(r.UpdatedAt),
		})
	}
	events, err := s.q.OrderEvents(ctx, id)
	if err != nil {
		return Detail{}, fmt.Errorf("order timeline: %w", err)
	}
	d.Timeline = make([]Event, 0, len(events))
	for _, e := range events {
		d.Timeline = append(d.Timeline, Event{From: e.FromStatus, To: v(e.ToStatus), By: byName(v(e.Actor), e.ActorName), Note: e.Note, At: at(e.CreatedAt)})
	}
	mails, err := s.q.OrderEmails(ctx, id)
	if err != nil {
		return Detail{}, fmt.Errorf("order emails: %w", err)
	}
	d.Emails = make([]Email, 0, len(mails))
	for _, m := range mails {
		d.Emails = append(d.Emails, Email{Kind: v(m.Kind), Status: v(m.Status), At: at(m.At)})
	}
	if err := s.requests(ctx, &d); err != nil {
		return Detail{}, err
	}
	if err := s.orderTickets(ctx, &d); err != nil {
		return Detail{}, err
	}
	if err := s.returns(ctx, &d); err != nil {
		return Detail{}, err
	}
	if err := s.boxOf(ctx, &d); err != nil {
		return Detail{}, err
	}
	if err := s.bookingOf(ctx, &d, withContact); err != nil {
		return d, err
	}
	if err := s.addressCheckOf(ctx, &d); err != nil {
		return Detail{}, err
	}
	if err := s.cameBackOf(ctx, &d); err != nil {
		return Detail{}, err
	}
	if err := s.holdAndNotes(ctx, &d, withContact); err != nil {
		return Detail{}, err
	}
	if s.inv != nil && !d.IsTest {
		if d.Invoice, err = s.inv.OfOrder(ctx, d.Number); err != nil {
			return Detail{}, err
		}
		if d.Invoice != nil && d.Invoice.EwayNeeded {
			bill, err := eway.NewService(s.db, nil).Bill(ctx, id)
			if err != nil {
				return Detail{}, err
			}
			d.Eway = &bill
		}
	}
	vouchers, err := s.q.OrderVouchers(ctx, id)
	if err != nil {
		return Detail{}, fmt.Errorf("order vouchers: %w", err)
	}
	d.Vouchers = make([]Voucher, 0, len(vouchers))
	for _, r := range vouchers {
		d.Vouchers = append(d.Vouchers, Voucher{Kind: v(r.Kind), Number: v(r.Number), AmountPaise: v(r.AmountPaise), IssuedOn: r.IssuedOn.Time})
	}
	if err := s.parcel(ctx, &d, id); err != nil {
		return Detail{}, err
	}
	return d, nil
}

// parcel adds where the parcel is and the shopper's tracking key, when there are any.
func (s *Service) parcel(ctx context.Context, d *Detail, id string) error {
	if key, err := s.q.OrderTrackKey(ctx, id); err == nil {
		d.TrackKey = v(key)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("order tracking key: %w", err)
	}
	p, err := s.q.OrderParcel(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("order parcel: %w", err)
	}
	events, err := s.q.OrderParcelEvents(ctx, id)
	if err != nil {
		return fmt.Errorf("order parcel scans: %w", err)
	}
	d.Parcel = &Parcel{Step: v(p.Step), ExpectedBy: atOrNil(p.ExpectedBy), LastTrackedAt: atOrNil(p.LastTrackedAt), Events: make([]ParcelEvent, 0, len(events))}
	for _, e := range events {
		d.Parcel.Events = append(d.Parcel.Events, ParcelEvent{At: at(e.At), Step: v(e.Step), City: v(e.City), Activity: v(e.Activity)})
	}
	return nil
}
