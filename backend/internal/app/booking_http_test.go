package app_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/shiprocket"
)

// fakeShiprocket stands in for Shiprocket in every database test (5a2): two couriers for any pin code but one
// starting with 9 (none), a tracking
// number per shipment, and a first pickup ask that fails for a pin code ending in 7, like the local stand-in.
type fakeShiprocket struct {
	once sync.Once
	srv  *httptest.Server

	mu        sync.Mutex
	created   map[string]int // creates per order number
	asked     map[float64]int
	cancelled int
}

var srFake = &fakeShiprocket{}

// walletLowPin is a pin code the fake answers "Insufficient wallet balance" for, as Shiprocket does with an empty wallet.
const walletLowPin = "110099"

func (f *fakeShiprocket) client(context.Context) (*shiprocket.Client, error) {
	return shiprocket.For(f.url(), "api@example.invalid", "test"), nil
}

func (f *fakeShiprocket) creates(number string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.created[number]
}

func (f *fakeShiprocket) url() string {
	f.once.Do(func() {
		f.created, f.asked = map[string]int{}, map[float64]int{}
		pins := map[float64]string{}
		// Tracking numbers are unique across runs, as Shiprocket's are: the store refuses one already on an order.
		next := float64(time.Now().UnixMilli() % 1e10)
		f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var in map[string]any
			_ = json.NewDecoder(r.Body).Decode(&in)
			ship := func() float64 {
				ids, _ := in["shipment_id"].([]any)
				if len(ids) == 1 {
					n, _ := ids[0].(float64)
					return n
				}
				n, _ := in["shipment_id"].(float64)
				return n
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			var out map[string]any
			switch r.URL.Path {
			case "/auth/login":
				out = map[string]any{"token": "fake"}
			case "/settings/company/pickup":
				out = map[string]any{"data": map[string]any{"shipping_address": []any{map[string]any{"pickup_location": "Studio", "pin_code": "110001", "is_primary_location": 1}}}}
			case "/courier/serviceability/":
				if strings.HasPrefix(r.URL.Query().Get("delivery_postcode"), "9") {
					out = map[string]any{"status": 200, "data": map[string]any{"available_courier_companies": []any{}}}
					break
				}
				out = map[string]any{"status": 200, "data": map[string]any{"recommended_courier_company_id": 43, "available_courier_companies": []any{
					map[string]any{"courier_company_id": 43, "courier_name": "Delhivery Surface", "estimated_delivery_days": "4", "rating": 4.6, "rate": 72},
					map[string]any{"courier_company_id": 12, "courier_name": "Xpressbees Air", "estimated_delivery_days": "2", "rating": 4.2, "rate": 118.5},
				}}}
			case "/account/details/wallet-balance":
				out = map[string]any{"data": map[string]any{"balance_amount": "2500.00"}}
			case "/orders/create/adhoc":
				number, _ := in["order_id"].(string)
				f.created[number]++
				next++
				pins[next], _ = in["billing_pincode"].(string)
				out = map[string]any{"order_id": next, "shipment_id": next}
			case "/orders/create/return": // a return (5b3), collected from the shopper's pin code
				number, _ := in["order_id"].(string)
				f.created[number]++
				next++
				pins[next], _ = in["pickup_pincode"].(string)
				out = map[string]any{"order_id": next, "shipment_id": next}
			case "/courier/assign/awb":
				if pins[ship()] == walletLowPin {
					w.WriteHeader(http.StatusBadRequest)
					out = map[string]any{"message": "Insufficient wallet balance"}
					break
				}
				out = map[string]any{"awb_assign_status": 1, "response": map[string]any{"data": map[string]any{
					"awb_code": "SRT" + strconv.Itoa(int(ship())), "courier_name": "Delhivery Surface"}}}
			case "/courier/generate/pickup":
				s := ship()
				f.asked[s]++
				if f.asked[s] == 1 && strings.HasSuffix(pins[s], "7") {
					w.WriteHeader(http.StatusBadRequest)
					out = map[string]any{"message": "Pickup could not be scheduled, try again"}
				} else {
					out = map[string]any{"pickup_status": 1, "response": map[string]any{"pickup_scheduled_date": "2026-12-10 11:00:00"}}
				}
			case "/courier/generate/label":
				out = map[string]any{"label_created": 1, "label_url": "https://labels.example.invalid/l.pdf"}
			case "/orders/cancel":
				f.cancelled++
				out = map[string]any{"status_code": 200}
			default:
				w.WriteHeader(http.StatusNotFound)
				out = map[string]any{"message": "404 Not Found"}
			}
			_ = json.NewEncoder(w).Encode(out)
		}))
	})
	return f.srv.URL
}

func (f *fakeShiprocket) cancels() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cancelled
}

// Book with Shiprocket (5a2) through the real router and database, with the fake Shiprocket. Booking refuses test
// orders, so two real shaped packed orders are made here and turned into test orders at the end, so no total counts
// them (orders are never deleted).
func TestBookShiprocketHTTP(t *testing.T) {
	e := newEnv(t)
	storeEnv, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || storeEnv["MIGRATION_DATABASE_URL"] == "" {
		t.Skip("the store's .env is needed to make packed orders")
	}
	ctx := context.Background()
	store, err := pgx.Connect(ctx, storeEnv["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	owner, ops, viewer := e.join(auth.RoleOwner), e.join(auth.RoleOperations), e.join(auth.RoleViewer)
	packed := func(pincode string) (id, number string) {
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'packed', 149900, 149900, false, now(), 'simulator', 'test', 'Test Shopper', '+919812345670', 'House 14, Green Avenue', 'Delhi', '07', $2)
		  RETURNING id::text, number::text`, e.prefix+randHex(4)+"@example.invalid", pincode).Scan(&id, &number); err != nil {
			t.Fatalf("make a packed order: %v", err)
		}
		t.Cleanup(func() {
			_, _ = store.Exec(context.Background(), `UPDATE commerce.orders SET is_test = true WHERE id = $1::uuid`, id)
			_, _ = e.mig.Exec(context.Background(), `DELETE FROM ops.order_bookings WHERE order_id = $1::uuid`, id)
		})
		if _, err := store.Exec(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
		  VALUES ($1::uuid, uuidv7(), 'Test Belt', 'TEST-BELT', 'M', 149900, 1, 149900, current_date + 3)`, id); err != nil {
			t.Fatalf("make its line: %v", err)
		}
		e.exec(`INSERT INTO ops.order_parcels (order_id, weight_g, length_cm, width_cm, height_cm, created_by_name, box_by_name, box_at)
		  VALUES ($1::uuid, 600, 30, 20, 10, 'Test', 'Test', now())`, id)
		return id, number
	}
	id, number := packed("110017")
	path := "/v1/orders/" + id + "/shiprocket/"

	t.Run("people who do not dispatch neither see the couriers nor book", func(t *testing.T) {
		mustCode(t, "viewer couriers", viewer.b.get(path+"couriers"), 403, "")
		mustCode(t, "viewer book", viewer.b.post(path+"book", map[string]any{"courier_id": 43, "version": 1}), 403, "")
	})

	t.Run("the couriers for the pin code, Shiprocket's pick and the wallet", func(t *testing.T) {
		r := owner.b.get(path + "couriers")
		mustCode(t, "couriers", r, 200, "")
		if r.num("recommended") != 43 || r.num("wallet_paise") != 250000 || !strings.Contains(string(r.body), "Xpressbees Air") {
			t.Errorf("couriers = %s", r.body)
		}
	})

	t.Run("a courier no longer offered is refused before Shiprocket gets the order", func(t *testing.T) {
		v := int(owner.b.get("/v1/orders/" + id).num("version"))
		mustCode(t, "gone", owner.b.post(path+"book", map[string]any{"courier_id": 999, "version": v}), 422, "COURIER_GONE")
		r := ops.b.post(path+"book", map[string]any{"courier_id": 43, "version": v})
		mustCode(t, "book", r, 200, "")
		if n := srFake.creates(number); n != 1 {
			t.Errorf("Shiprocket got the order %d times, want 1", n)
		}
		o := owner.b.get("/v1/orders/" + id)
		if o.str("status") != "shipped" || o.str("courier") != "Shiprocket" || !strings.HasPrefix(o.str("tracking"), "SRT") || o.num("charge_paise") != 7200 {
			t.Errorf("not dispatched as booked: %s", o.body)
		}
		if o.str("booking", "courier") != "Delhivery Surface" || o.str("booking", "pickup_error") == "" || o.str("booking", "label_url") == "" {
			t.Errorf("booking on the order: %s", o.body)
		}
		if vo := viewer.b.get("/v1/orders/" + id); vo.str("booking", "label_url") != "" || !strings.Contains(string(vo.body), `"rate_paise":null`) {
			t.Errorf("a viewer gets the label (it carries the address) or the price: %s", vo.body)
		}
		if !strings.Contains(string(owner.b.get("/v1/news").body), "A pickup was not booked, "+number) {
			t.Error("no Blinking Dot for the failed pickup")
		}
	})

	t.Run("the tracking number finds its order, in the list and the search bar, even for a viewer", func(t *testing.T) {
		awb := owner.b.get("/v1/orders/" + id).str("tracking")
		inList := false
		for _, it := range viewer.b.get("/v1/orders?q=" + strings.ToLower(awb)).arr("items") {
			inList = inList || it.(map[string]any)["id"] == id
		}
		inSearch := false
		for _, g := range viewer.b.get("/v1/search?q=" + awb).json["groups"].([]any) {
			if m := g.(map[string]any); m["kind"] == "orders" {
				for _, h := range m["hits"].([]any) {
					inSearch = inSearch || h.(map[string]any)["id"] == id
				}
			}
		}
		if awb == "" || !inList || !inSearch {
			t.Errorf("tracking %q: in the list %v, in the search bar %v", awb, inList, inSearch)
		}
	})

	t.Run("ask for the pickup again; a dispatched booking is neither booked again nor cancelled", func(t *testing.T) {
		mustCode(t, "viewer asks", viewer.b.post(path+"pickup", map[string]any{}), 403, "")
		mustCode(t, "ask again", ops.b.post(path+"pickup", map[string]any{}), 200, "")
		o := owner.b.get("/v1/orders/" + id)
		if o.str("booking", "pickup_error") != "" || o.str("booking", "pickup_on") == "" {
			t.Errorf("pickup after asking again: %s", o.body)
		}
		mustCode(t, "book again", owner.b.post(path+"book", map[string]any{"courier_id": 43, "version": int(o.num("version"))}), 409, "NOT_PACKED")
		mustCode(t, "cancel", owner.b.post(path+"cancel", map[string]any{}), 409, "DISPATCHED")
		for action, want := range map[string]int{"order.booked": 1, "order.pickup_asked": 1} {
			if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = $1 AND entity_id = $2`, action, id); n != want {
				t.Errorf("%d %s audit rows, want %d", n, action, want)
			}
		}
	})

	t.Run("a booking in progress is not booked twice, and one left behind is cancelled", func(t *testing.T) {
		id2, _ := packed("110001")
		e.exec(`INSERT INTO ops.order_bookings (order_id, claimed_at, booked_by_name) VALUES ($1::uuid, now(), 'Someone')`, id2)
		v := int(owner.b.get("/v1/orders/" + id2).num("version"))
		mustCode(t, "busy", owner.b.post("/v1/orders/"+id2+"/shiprocket/book", map[string]any{"courier_id": 43, "version": v}), 409, "BEING_BOOKED")
		// As if the dispatch had been refused after the tracking number was taken.
		e.exec(`UPDATE ops.order_bookings SET claimed_at = NULL, sr_order_id = 991, sr_shipment_id = 991, courier_name = 'Delhivery Surface', awb = 'SRLEFT1' WHERE order_id = $1::uuid`, id2)
		if o := owner.b.get("/v1/orders/" + id2); !strings.Contains(string(o.body), `"cancellable":true`) {
			t.Fatalf("not offered to cancel: %s", o.body)
		}
		before := srFake.cancels()
		mustCode(t, "cancel", ops.b.post("/v1/orders/"+id2+"/shiprocket/cancel", map[string]any{}), 200, "")
		if srFake.cancels() != before+1 || e.queryInt(`SELECT count(*) FROM ops.order_bookings WHERE order_id = $1::uuid`, id2) != 0 {
			t.Error("the booking was not cancelled in Shiprocket and dropped")
		}
	})

	// Book together on batch day (5a3): Shiprocket's pick for each, one refused never stops the rest, and a wallet
	// too low ends the round with the rest left as they were.
	t.Run("book together", func(t *testing.T) {
		a, _ := packed("110001")
		b, _ := packed("110002")
		noBox, noBoxNumber := packed("110003")
		noCourier, noCourierNumber := packed("900001")
		e.exec(`DELETE FROM ops.order_parcels WHERE order_id = $1::uuid`, noBox)
		item := func(id string) map[string]any {
			return map[string]any{"id": id, "version": int(owner.b.get("/v1/orders/" + id).num("version"))}
		}
		type round struct {
			Orders []struct {
				ID, Code, Message string
				Booked            bool
			}
			Left    []string
			Stopped string
		}
		chosen := []any{item(a), item(noBox), item(noCourier), item(b), item(a)}
		mustCode(t, "viewer", viewer.b.post("/v1/orders/book-many", map[string]any{"orders": chosen}), 403, "")
		r := ops.b.post("/v1/orders/book-many", map[string]any{"orders": chosen})
		mustCode(t, "book together", r, 200, "")
		var got round
		if err := json.Unmarshal(r.body, &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Orders) != 4 || len(got.Left) != 0 || got.Stopped != "" {
			t.Fatalf("round = %s", r.body)
		}
		refusals := map[string][2]string{noBox: {"NO_BOX", noBoxNumber}, noCourier: {"NO_COURIER", noCourierNumber}}
		for _, o := range got.Orders {
			want, refused := refusals[o.ID]
			if o.Booked == refused || (refused && (o.Code != want[0] || !strings.Contains(o.Message, want[1]))) {
				t.Errorf("order %s: %+v", o.ID, o)
			}
		}
		// A parcel no courier takes never reaches Shiprocket, and its order shows no booking.
		if n := srFake.creates(noCourierNumber); n != 0 {
			t.Errorf("Shiprocket got %s %d times, want never", noCourierNumber, n)
		}
		if o := owner.b.get("/v1/orders/" + noCourier); !strings.Contains(string(o.body), `"booking":null`) {
			t.Errorf("an order refused before Shiprocket shows a booking: %s", o.body)
		}
		for _, id := range []string{a, b} {
			if o := owner.b.get("/v1/orders/" + id); o.str("status") != "shipped" || o.num("charge_paise") != 7200 || o.str("booking", "courier") != "Delhivery Surface" {
				t.Errorf("not booked with Shiprocket's pick: %s", o.body)
			}
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'orders.booked_together' AND after->'orders' ? $1`, a); n != 1 {
			t.Errorf("%d booked together audit rows, want 1", n)
		}

		low, _ := packed(walletLowPin)
		c, _ := packed("110004")
		r = owner.b.post("/v1/orders/book-many", map[string]any{"orders": []any{item(low), item(c)}})
		mustCode(t, "wallet low", r, 200, "")
		got = round{}
		if err := json.Unmarshal(r.body, &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Orders) != 1 || got.Orders[0].Code != "WALLET_LOW" || len(got.Left) != 1 || got.Left[0] != c || !strings.Contains(got.Stopped, "wallet is too low") {
			t.Errorf("round with a low wallet = %s", r.body)
		}
		if o := owner.b.get("/v1/orders/" + c); o.str("status") != "packed" {
			t.Errorf("the order after the stop was touched: %s", o.body)
		}
	})
}
