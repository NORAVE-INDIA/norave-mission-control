package orders

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// TestPickupView (5b3): the order page shows the store's pickup once it has one, a Shiprocket booking the store has
// not heard of yet, and nothing before; a failed ask shows only while the pickup is waiting.
func TestPickupView(t *testing.T) {
	const req = "0193c2a4-1111-7000-8000-000000000001"
	str := func(s string) *string { return &s }
	day := pgtype.Date{Time: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), Valid: true}
	var shipment int64 = 5001
	booked := dbq.OrderReturnBookingsRow{RequestID: req, SrShipmentID: &shipment, CourierName: str("Delhivery Surface"), Awb: str("SRT5001"),
		PickupError: str("Shiprocket did not book the pickup."), BookedByName: "Akash"}
	approved := dbq.OrderReturnRequestsRow{RequestID: req, State: str("approved")}
	waiting := dbq.OrderReturnRequestsRow{RequestID: req, State: str("pickup_booked"), PickupCourier: str("Delhivery Surface"), PickupAwb: str("srt5001"), PickupOn: day}

	if got := pickupView(approved, nil); got != nil {
		t.Errorf("nothing booked: %+v", got)
	}
	if got := pickupView(approved, []dbq.OrderReturnBookingsRow{{RequestID: req, BookedByName: "Akash"}}); got != nil {
		t.Errorf("refused before Shiprocket got anything: %+v", got)
	}
	if got := pickupView(approved, []dbq.OrderReturnBookingsRow{booked}); got == nil || !got.Shiprocket || got.Tracking != "SRT5001" || got.By != "Akash" {
		t.Errorf("a booking the store has not heard of: %+v", got)
	}
	got := pickupView(waiting, []dbq.OrderReturnBookingsRow{booked})
	if got == nil || !got.Shiprocket || got.Tracking != "srt5001" || got.PickupOn != "2026-12-11" || got.PickupError == "" {
		t.Errorf("booked with Shiprocket, pickup not booked: %+v", got)
	}
	moved := waiting
	moved.State = str("on_its_way")
	if got := pickupView(moved, []dbq.OrderReturnBookingsRow{booked}); got == nil || got.PickupError != "" {
		t.Errorf("collected, the failed ask no longer shows: %+v", got)
	}
	byHand := waiting
	byHand.PickupAwb, byHand.PickupCourier = str("1490811234567"), str("Blue Dart")
	if got := pickupView(byHand, nil); got == nil || got.Shiprocket || got.Courier != "Blue Dart" || got.PickupError != "" {
		t.Errorf("booked by hand: %+v", got)
	}
}
