package app_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// Tracking step T4: a parcel the courier delivered moves its order to delivered as Courier, through the same step a
// person presses (once, never twice), and the order page shows the scans, the courier's words and the shopper's
// tracking key. The order is made by the store's migrator as a shipped test order and kept, like every order.
func TestParcelsFromTheCourier(t *testing.T) {
	e := newEnv(t)
	storeEnv, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || storeEnv["MIGRATION_DATABASE_URL"] == "" {
		t.Skip("the store's .env is needed to make a shipped test order")
	}
	ctx := context.Background()
	store, err := pgx.Connect(ctx, storeEnv["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	var id string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode, courier, awb, shipped_at)
	  VALUES ($1, 'shipped', 149900, 149900, true, now() - interval '3 days', 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road',
	    'Test City', '07', '110001', 'Test courier', 'T4' || substr(md5(random()::text), 1, 10), now() - interval '10 minutes')
	  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid").Scan(&id); err != nil {
		t.Fatalf("make a shipped test order: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO commerce.parcels (order_id, awb, step) SELECT id, awb, 'delivered' FROM commerce.orders WHERE id = $1::uuid`,
		`INSERT INTO commerce.parcel_events (order_id, awb, at, step, city, activity, sr_status) SELECT $1::uuid, o.awb, t.at, t.step, t.city, t.act, t.sr
		   FROM commerce.orders o, (VALUES (now() - interval '30 hours', 'on_the_road', 'Delhi', 'Bag Received at Facility', 18),
		     (now() - interval '26 hours', 'delivered', 'Noida', 'Delivered to the shopper', 7)) AS t(at, step, city, act, sr) WHERE o.id = $1::uuid`,
		`INSERT INTO commerce.track_links (order_id, token) VALUES ($1::uuid, 'testkeytestkeytestkeytestkeytestkey1')`,
	} {
		if _, err := store.Exec(ctx, q, id); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, q := range []string{`DELETE FROM commerce.parcel_events WHERE order_id = $1::uuid`, `DELETE FROM commerce.parcels WHERE order_id = $1::uuid`,
			`DELETE FROM commerce.track_links WHERE order_id = $1::uuid`} {
			_, _ = store.Exec(context.Background(), q, id)
		}
	})

	svc := orders.NewService(e.pg)
	if _, err := svc.DeliverFromCourier(ctx); err != nil {
		t.Fatalf("deliver from the courier: %v", err)
	}
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	r := owner.b.get("/v1/orders/" + id)
	mustCode(t, "read order", r, 200, "")
	// The courier delivered a day before the team pressed Dispatch: the day follows the dispatch, never refused.
	if r.str("status") != "delivered" || r.str("track_key") != "testkeytestkeytestkeytestkeytestkey1" {
		t.Fatalf("delivered by the courier, with the tracking key: %s", r.body)
	}
	parcel, _ := r.json["parcel"].(map[string]any)
	events, _ := parcel["events"].([]any)
	if parcel["step"] != "delivered" || len(events) != 2 || events[0].(map[string]any)["activity"] != "Delivered to the shopper" {
		t.Errorf("the team sees every scan in the courier's words: %v", parcel)
	}
	var n int
	if err := store.QueryRow(ctx, `SELECT count(*) FROM commerce.order_events WHERE order_id = $1::uuid AND to_status = 'delivered' AND actor = $2`,
		id, "mc:"+orders.CourierActor.ID).Scan(&n); err != nil || n != 1 {
		t.Errorf("delivered once, by the courier: %d %v", n, err)
	}
	if n := e.queryInt(`SELECT count(*) FROM ops.outbox WHERE entity = 'order' AND entity_id = $1 AND event = 'order.delivered'`, id); n != 1 {
		t.Errorf("the Delivered email is queued once: %d", n)
	}
	if moved, err := svc.DeliverFromCourier(ctx); err != nil || moved != 0 {
		t.Errorf("a second run moves nothing: %d %v", moved, err)
	}
	vr := viewer.b.get("/v1/orders/" + id)
	vp, _ := vr.json["parcel"].(map[string]any)
	ve, _ := vp["events"].([]any)
	if vr.code != 200 || vp["step"] != "delivered" || len(ve) != 2 || ve[0].(map[string]any)["activity"] != "" || vr.str("tracking_url") != "" {
		t.Errorf("a viewer sees our steps and towns, never the courier's page or words: %s", vr.body)
	}
}
