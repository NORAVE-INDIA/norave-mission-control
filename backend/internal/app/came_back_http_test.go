package app_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// Came back to us (13b-3c) through the real router: the people who pack mark a parcel on its way as back with us,
// once; it is not "long on the road" while back; partners get a dot; Send again gives it a new tracking number,
// settles the mark and starts its time on the road again.
func TestCameBackHTTP(t *testing.T) {
	e := newEnv(t)
	storeEnv, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || storeEnv["MIGRATION_DATABASE_URL"] == "" {
		t.Skip("the store's .env is needed to make test orders")
	}
	ctx := context.Background()
	store, err := pgx.Connect(ctx, storeEnv["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	owner, ops, viewer := e.join(auth.RoleOwner), e.join(auth.RoleOperations), e.join(auth.RoleViewer)
	// News starts the day a person joined: the owner "joined" a month ago, so the mark is news to them.
	e.exec(`UPDATE admin.staff_users SET created_at = now() - interval '30 days' WHERE id = $1::uuid`, owner.id)

	var id string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode, shipped_at, courier, awb)
	  VALUES ($1, 'shipped', 149900, 149900, true, now() - interval '12 days', 'simulator', 'test', 'Test Shopper', '+919876543210',
	    '1 Test Road', 'Test City', '07', '110001', now() - interval '10 days', 'DTDC', $2)
	  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid", "TEST"+strings.ToUpper(randHex(5))).Scan(&id); err != nil {
		t.Fatalf("make a shipped test order: %v", err)
	}
	t.Cleanup(func() {
		_, _ = store.Exec(context.Background(), `UPDATE commerce.orders SET status = 'delivered', delivered_at = now() WHERE id = $1::uuid`, id)
	})
	read := func() *resp {
		r := ops.b.get("/v1/orders/" + id)
		mustCode(t, "read order", r, 200, "")
		return r
	}
	listed := func() map[string]any {
		r := ops.b.get("/v1/orders?status=shipped&size=100")
		mustCode(t, "on its way", r, 200, "")
		for _, it := range r.arr("items") {
			if m := it.(map[string]any); m["id"] == id {
				return m
			}
		}
		t.Fatalf("the order is not on On its way")
		return nil
	}
	hasNews := func(p *person) bool {
		r := p.b.get("/v1/news")
		mustCode(t, "news", r, 200, "")
		for _, it := range r.arr("items") {
			if m := it.(map[string]any); m["kind"] == "parcel_back" && m["row"] == id {
				return true
			}
		}
		return false
	}
	post := func(p *person, step string, body map[string]any) *resp {
		return p.b.post("/v1/orders/"+id+"/"+step, body)
	}

	t.Run("marked once by the people who pack, with its reason", func(t *testing.T) {
		if listed()["long_on_road"] != true {
			t.Fatalf("10 days on the road should be long on the road before it comes back")
		}
		if r := post(viewer, "came-back", map[string]any{"reason": "refused"}); r.code != 403 {
			t.Errorf("viewer: %d, want 403", r.code)
		}
		r := post(ops, "came-back", map[string]any{"reason": "other"})
		mustCode(t, "other without a note", r, 422, "VALIDATION")
		if r.field("note") == "" {
			t.Errorf("fields: %s", r.body)
		}
		mustCode(t, "came back", post(ops, "came-back", map[string]any{"reason": "refused", "note": "Shopper said no at the door"}), 200, "")
		mustCode(t, "twice", post(ops, "came-back", map[string]any{"reason": "refused"}), 409, "ALREADY_BACK")
		got := read()
		if got.str("came_back", "words") != "Refused by the shopper" || got.str("came_back", "by") != ops.name {
			t.Errorf("came back on the order: %s", got.body)
		}
		if m := listed(); m["came_back"] != true || m["long_on_road"] != false {
			t.Errorf("list while back with us: came_back %v, long_on_road %v", m["came_back"], m["long_on_road"])
		}
		if !hasNews(owner) || hasNews(ops) {
			t.Errorf("the dot should be for the partner, not the person who marked it")
		}
		// A person cannot mark it delivered while it is back with us.
		mustCode(t, "deliver while back", post(ops, "deliver", map[string]any{"delivered_on": e.queryStr(`SELECT (now() AT TIME ZONE 'Asia/Kolkata')::date::text`), "version": int(got.num("version"))}), 409, "BACK_WITH_US")
	})

	t.Run("a mark made by mistake is taken back, and the parcel is on its way as before", func(t *testing.T) {
		mustCode(t, "take back", post(ops, "came-back/undo", nil), 200, "")
		if got := read(); got.json["came_back"] != nil {
			t.Errorf("mark still shown: %s", got.body)
		}
		if listed()["long_on_road"] != true {
			t.Errorf("taken back, it is long on the road again")
		}
		mustCode(t, "take back again", post(ops, "came-back/undo", nil), 409, "NOT_BACK")
		mustCode(t, "came back again", post(ops, "came-back", map[string]any{"reason": "not_at_home"}), 200, "")
	})

	t.Run("send again gives a new tracking number, settles the mark and starts its time on the road again", func(t *testing.T) {
		// The courier tries again with the same number: only the mark is settled.
		old := read().str("tracking")
		mustCode(t, "same number", post(ops, "send-again", map[string]any{"courier": "DTDC", "tracking": old, "version": int(read().num("version"))}), 200, "")
		if got := read(); got.json["came_back"] != nil || !strings.EqualFold(got.str("tracking"), old) {
			t.Errorf("after send again with the same number: %s", got.body)
		}
		mustCode(t, "came back a third time", post(ops, "came-back", map[string]any{"reason": "wrong_address"}), 200, "")
		v := int(read().num("version"))
		again := "TEST" + strings.ToUpper(randHex(5))
		mustCode(t, "send again", post(ops, "send-again", map[string]any{"courier": "DTDC", "tracking": again, "version": v}), 200, "")
		got := read()
		if got.json["came_back"] != nil || !strings.EqualFold(got.str("tracking"), again) {
			t.Errorf("after send again: %s", got.body)
		}
		if m := listed(); m["came_back"] != false || m["long_on_road"] != false || m["road_days"] != 0.0 {
			t.Errorf("list after send again: %v", m)
		}
		mustCode(t, "send again without a mark", post(ops, "send-again", map[string]any{"courier": "DTDC", "tracking": "TEST" + strings.ToUpper(randHex(5)), "version": int(got.num("version"))}), 409, "NOT_BACK")
	})

	t.Run("the courier's own delivered scan settles a mark: it reached the shopper after all", func(t *testing.T) {
		mustCode(t, "came back once more", post(ops, "came-back", map[string]any{"reason": "not_at_home"}), 200, "")
		got := read()
		if _, err := store.Exec(ctx, `INSERT INTO commerce.parcels (order_id, awb, step, updated_at) VALUES ($1::uuid, $2, 'delivered', now())
		    ON CONFLICT (order_id) DO UPDATE SET awb = EXCLUDED.awb, step = 'delivered', updated_at = now()`, id, got.str("tracking")); err != nil {
			t.Fatalf("the courier's delivered scan: %v", err)
		}
		if _, err := orders.NewService(e.pool).DeliverFromCourier(ctx); err != nil {
			t.Logf("other orders on development did not move: %v", err) // this order is what is checked below
		}
		if got := read(); got.str("status") != "delivered" {
			t.Fatalf("after the courier's scan: status %s", got.str("status"))
		}
		if how := e.queryStr(`SELECT settled_how FROM ops.parcel_returns WHERE order_id = $1::uuid ORDER BY id DESC LIMIT 1`, id); how != "delivered" {
			t.Errorf("the mark was settled as %q, want delivered", how)
		}
	})
}
