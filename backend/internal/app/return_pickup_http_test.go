package app_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// The return pickup (5b3) through the real database, the fake Shiprocket and a stand-in store: only an approved
// request of a real order is booked, Shiprocket gets the return once however often it is booked, a pickup that was
// not booked is asked again, a pickup booked by hand goes to the store as typed, and only the people who pack and
// send may do any of it. The order is real shaped while booked and turned into a test order at the end (orders are
// never deleted), its request closed and its booking removed.
func TestReturnPickupHTTP(t *testing.T) {
	e := newEnv(t)
	storeEnv, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || storeEnv["MIGRATION_DATABASE_URL"] == "" {
		t.Skip("the store's .env is needed to make a delivered order")
	}
	ctx := context.Background()
	store, err := pgx.Connect(ctx, storeEnv["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })

	// delivered makes a delivered order on this pin code with one piece in a request in the given step.
	delivered := func(t *testing.T, pincode, state string, test bool) (order, request, number string) {
		t.Helper()
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, delivered_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'delivered', 149900, 149900, $3, now() - interval '5 days', now() - interval '1 day', 'simulator', 'test', 'Test Shopper',
		    '+919812345670', 'House 14, Green Avenue', 'Delhi', '07', $2) RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid", pincode, test).Scan(&order); err != nil {
			t.Fatalf("make a delivered order: %v", err)
		}
		var line string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
		  VALUES ($1::uuid, uuidv7(), 'Test Belt', 'TEST-BELT', 'M', 149900, 1, 149900, current_date) RETURNING id::text`, order).Scan(&line); err != nil {
			t.Fatalf("its line: %v", err)
		}
		if err := store.QueryRow(ctx, `INSERT INTO commerce.return_requests (order_id, state, decided_by, decided_at)
		  VALUES ($1::uuid, $2, CASE WHEN $2 = 'asked' THEN '' ELSE 'mc:00000000-0000-4000-8000-000000000000' END, CASE WHEN $2 = 'asked' THEN NULL ELSE now() END)
		  RETURNING id::text, number`, order, state).Scan(&request, &number); err != nil {
			t.Fatalf("the request: %v", err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.return_lines (request_id, order_line_id, quantity, reason) VALUES ($1::uuid, $2::uuid, 1, 'damaged')`, request, line); err != nil {
			t.Fatalf("its piece: %v", err)
		}
		e.exec(`INSERT INTO ops.order_parcels (order_id, weight_g, length_cm, width_cm, height_cm, created_by_name, box_by_name, box_at)
		  VALUES ($1::uuid, 600, 30, 20, 10, 'Test', 'Test', now())`, order)
		t.Cleanup(func() {
			bg := context.Background()
			_, _ = store.Exec(bg, `UPDATE commerce.orders SET is_test = true WHERE id = $1::uuid`, order)
			_, _ = store.Exec(bg, `UPDATE commerce.return_requests SET state = 'called_off', closed_at = now() WHERE id = $1::uuid AND closed_at IS NULL`, request)
			_, _ = e.mig.Exec(bg, `DELETE FROM ops.return_bookings WHERE request_id = $1::uuid`, request)
			_, _ = e.mig.Exec(bg, `DELETE FROM ops.order_parcels WHERE order_id = $1::uuid`, order)
		})
		return order, request, number
	}
	codeOf := func(err error) string {
		var p *httpapi.Problem
		if errors.As(err, &p) {
			return p.Code
		}
		return ""
	}

	var asked []string
	storeCode := http.StatusOK
	fake := func(_ context.Context, path string, body []byte) (int, []byte, error) {
		asked = append(asked, path+" "+string(body))
		return storeCode, []byte(`{"done":true}`), nil
	}
	s := orders.NewService(e.pg).WithStore(fake).WithShiprocket(srFake.client, false)
	ops := e.join(auth.RoleOperations)
	a := orders.Actor{ID: ops.id, Name: "Test Operations"}

	t.Run("only an approved request of a real order is booked", func(t *testing.T) {
		order, _, number := delivered(t, "110017", "asked", false)
		if _, err := s.BookReturnPickup(ctx, a, order, number); codeOf(err) != "NOT_APPROVED" {
			t.Errorf("a waiting request: %v", err)
		}
		order, _, number = delivered(t, "110017", "approved", true)
		if _, err := s.BookReturnPickup(ctx, a, order, number); codeOf(err) != "TEST_ORDER" {
			t.Errorf("a test order: %v", err)
		}
		if _, err := s.BookReturnPickup(ctx, a, order, "R-999999999"); codeOf(err) != "ORDER_NOT_FOUND" {
			t.Errorf("a request that is not there: %v", err)
		}
	})

	t.Run("booked once with Shiprocket, told to the store with its day, and audited", func(t *testing.T) {
		order, request, number := delivered(t, "110016", "approved", false)
		asked = nil
		got, err := s.BookReturnPickup(ctx, a, order, strings.ToLower(number))
		if err != nil || got.Courier != "Delhivery Surface" || !strings.HasPrefix(got.Tracking, "SRT") || got.PickupOn != "2026-12-10" || got.PickupError != "" {
			t.Fatalf("booked: %+v %v", got, err)
		}
		if len(asked) != 1 || !strings.HasPrefix(asked[0], "/internal/v1/orders/"+order+"/returns/"+number+"/pickup ") ||
			!strings.Contains(asked[0], `"tracking":"`+got.Tracking+`"`) || !strings.Contains(asked[0], `"pickup_on":"2026-12-10"`) ||
			!strings.Contains(asked[0], `"actor":"mc:`+ops.id) {
			t.Errorf("the store was told: %v", asked)
		}
		if _, err := s.BookReturnPickup(ctx, a, order, number); err != nil || srFake.creates(number) != 1 {
			t.Errorf("booked again: %v, Shiprocket got the return %d times", err, srFake.creates(number))
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND action = 'order.return_pickup_booked' AND actor_id = $2::uuid`, order, ops.id); n < 1 {
			t.Errorf("audit rows = %d", n)
		}
		if n := e.queryInt(`SELECT count(*) FROM ops.return_bookings WHERE request_id = $1::uuid AND awb = $2 AND claimed_at IS NULL`, request, got.Tracking); n != 1 {
			t.Errorf("the booking is kept and let go: %d", n)
		}
		// Shiprocket's number is paid for: a second pickup typed by hand is refused, and the store hears nothing.
		asked = nil
		if _, err := s.ReturnPickupByHand(ctx, a, order, number, orders.ReturnPickupInput{Courier: "Delhivery", Tracking: "1490811234567"}); codeOf(err) != "BOOKED_WITH_SHIPROCKET" || len(asked) != 0 {
			t.Errorf("by hand after Shiprocket: %v, store told %v", err, asked)
		}
	})

	t.Run("a pickup that was not booked is asked again", func(t *testing.T) {
		order, request, number := delivered(t, "110017", "approved", false)
		asked = nil
		got, err := s.BookReturnPickup(ctx, a, order, number)
		if err != nil || got.PickupError == "" || got.PickupOn != "" || len(asked) != 1 || strings.Contains(asked[0], "pickup_on") {
			t.Fatalf("booked without a pickup: %+v %v %v", got, err, asked)
		}
		// The store has the pickup booked now: the request waits for it, so the failure is news on its return.
		if _, err := store.Exec(ctx, `UPDATE commerce.return_requests SET state = 'pickup_booked', pickup_courier = 'Delhivery Surface',
		    pickup_awb = $2, pickup_booked_at = now() WHERE id = $1::uuid`, request, got.Tracking); err != nil {
			t.Fatal(err)
		}
		var dot map[string]any
		for _, it := range ops.b.get("/v1/news").arr("items") {
			if m, _ := it.(map[string]any); m["kind"] == "pickup_failed" && m["row"] == order {
				dot = m
			}
		}
		if line, _ := dot["line"].(string); dot["part"] != "return-request" || !strings.HasPrefix(line, "A pickup was not booked, ") ||
			!strings.HasSuffix(line, ", return "+number) {
			t.Errorf("the failed pickup's dot: %v", dot)
		}
		again, err := s.AskReturnPickupAgain(ctx, a, order, number)
		if err != nil || again.PickupOn != "2026-12-10" || again.PickupError != "" {
			t.Fatalf("asked again: %+v %v", again, err)
		}
		if len(asked) != 2 || !strings.Contains(asked[1], `"pickup_on":"2026-12-10"`) {
			t.Errorf("the store hears the day: %v", asked)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND action = 'order.return_pickup_asked'`, order); n != 1 {
			t.Errorf("audit rows = %d", n)
		}
	})

	t.Run("a pickup booked by hand goes to the store as typed", func(t *testing.T) {
		order, _, number := delivered(t, "110017", "approved", true)
		if _, err := s.ReturnPickupByHand(ctx, a, order, number, orders.ReturnPickupInput{Courier: "Delhivery", Tracking: "12 34"}); codeOf(err) != "VALIDATION" {
			t.Errorf("a tracking number with a space: %v", err)
		}
		if _, err := s.ReturnPickupByHand(ctx, a, order, number, orders.ReturnPickupInput{Courier: " ", Tracking: "1490811234567"}); codeOf(err) != "VALIDATION" {
			t.Errorf("no courier: %v", err)
		}
		asked = nil
		got, err := s.ReturnPickupByHand(ctx, a, order, number, orders.ReturnPickupInput{Courier: " Delhivery ", Tracking: " 1490811234567 ", PickupOn: "2026-12-11"})
		if err != nil || got.Courier != "Delhivery" || got.Tracking != "1490811234567" {
			t.Fatalf("by hand: %+v %v", got, err)
		}
		if len(asked) != 1 || !strings.Contains(asked[0], `"courier":"Delhivery","tracking":"1490811234567","pickup_on":"2026-12-11"`) {
			t.Errorf("the store was told: %v", asked)
		}
		storeCode = http.StatusConflict
		defer func() { storeCode = http.StatusOK }()
		if _, err := s.ReturnPickupByHand(ctx, a, order, number, orders.ReturnPickupInput{Courier: "Delhivery", Tracking: "OTHER12345"}); codeOf(err) != "PICKUP_MOVED" {
			t.Errorf("a request that moved: %v", err)
		}
	})

	t.Run("only the people who pack and send book a return pickup", func(t *testing.T) {
		order, _, number := delivered(t, "110017", "approved", true)
		base := "/v1/orders/" + order + "/returns/" + number + "/pickup"
		for role, p := range map[string]*person{"finance": e.join(auth.RoleFinance), "editor": e.join(auth.RoleEditor), "viewer": e.join(auth.RoleViewer)} {
			for _, path := range []string{base, base + "/by-hand", base + "/again"} {
				if r := p.b.post(path, map[string]any{"courier": "Delhivery", "tracking": "1490811234567"}); r.code != 403 {
					t.Errorf("%s %s: %d, want 403", role, path, r.code)
				}
			}
		}
		mustCode(t, "operations books a test order", ops.b.post(base, map[string]any{}), 409, "TEST_ORDER")
	})
}
