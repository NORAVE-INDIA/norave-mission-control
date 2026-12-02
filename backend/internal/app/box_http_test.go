package app_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// testBox is a packed box every test that packs an order sends (13b-3b: the box is asked at packing).
var testBox = map[string]any{"weight_g": 450, "length_cm": 30, "width_cm": 20, "height_cm": 10}

// Proof for a claim (13b-3b) through the real router: packing needs the box's weight and size, the order shows them,
// the people who pack correct them later (audited), and nobody else can.
func TestOrderBoxHTTP(t *testing.T) {
	e := newEnv(t)
	storeEnv, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || storeEnv["MIGRATION_DATABASE_URL"] == "" {
		t.Skip("the store's .env is needed to make paid test orders")
	}
	ctx := context.Background()
	store, err := pgx.Connect(ctx, storeEnv["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	paid := func() string {
		var id string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
		  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid").Scan(&id); err != nil {
			t.Fatalf("make a paid test order: %v", err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
		  VALUES ($1::uuid, uuidv7(), 'Test Belt', 'TEST-BELT', 'M', 149900, 1, 149900, current_date + 3)`, id); err != nil {
			t.Fatalf("make its line: %v", err)
		}
		return id
	}
	one, waiting := paid(), paid()
	ops, viewer := e.join(auth.RoleOperations), e.join(auth.RoleViewer)
	read := func(id string) *resp {
		r := ops.b.get("/v1/orders/" + id)
		mustCode(t, "read order", r, 200, "")
		return r
	}

	t.Run("packing asks the box and the order shows it", func(t *testing.T) {
		r := ops.b.post("/v1/orders/"+one+"/pack", map[string]any{"version": int(read(one).num("version"))})
		mustCode(t, "pack without a box", r, 422, "VALIDATION")
		if r.field("box.weight_g") == "" || r.field("box.height_cm") == "" {
			t.Errorf("fields: %s", r.body)
		}
		mustCode(t, "pack", ops.b.post("/v1/orders/"+one+"/pack", map[string]any{"version": int(read(one).num("version")), "box": testBox}), 200, "")
		got := read(one)
		if got.num("box", "weight_g") != 450 || got.num("box", "length_cm") != 30 || got.str("box", "by") != ops.name {
			t.Errorf("box after packing: %s", got.body)
		}
		// A second Mark packed: the same box is done, another box is refused so it is never dropped without a word.
		v := int(got.num("version"))
		mustCode(t, "pack again, same box", ops.b.post("/v1/orders/"+one+"/pack", map[string]any{"version": v, "box": testBox}), 200, "")
		other := map[string]any{"weight_g": 999, "length_cm": 30, "width_cm": 20, "height_cm": 10}
		mustCode(t, "pack again, another box", ops.b.post("/v1/orders/"+one+"/pack", map[string]any{"version": v, "box": other}), 409, "ALREADY_PACKED")
	})

	t.Run("the people who pack correct it later, audited; nobody else can", func(t *testing.T) {
		fixed := map[string]any{"weight_g": 520, "length_cm": 30, "width_cm": 20, "height_cm": 12}
		if r := viewer.b.put("/v1/orders/"+one+"/box", fixed); r.code != 403 {
			t.Errorf("viewer: %d %s, want 403", r.code, r.body)
		}
		r := ops.b.put("/v1/orders/"+one+"/box", fixed)
		mustCode(t, "correct the box", r, 200, "")
		if got := read(one); got.num("box", "weight_g") != 520 || got.num("box", "height_cm") != 12 {
			t.Errorf("box after the correction: %s", got.body)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE request_id = $1::text AND action = 'order.parcel_recorded'`, r.header.Get("X-Request-ID")); n != 1 {
			t.Errorf("audit rows for the correction: %d", n)
		}
		again := ops.b.put("/v1/orders/"+one+"/box", fixed)
		mustCode(t, "save the same box", again, 200, "")
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE request_id = $1::text AND action = 'order.parcel_recorded'`, again.header.Get("X-Request-ID")); n != 0 {
			t.Errorf("an unchanged box wrote %d audit rows", n)
		}
		mustCode(t, "too heavy", ops.b.put("/v1/orders/"+one+"/box", map[string]any{"weight_g": 60000, "length_cm": 30, "width_cm": 20, "height_cm": 12}), 422, "VALIDATION")
		mustCode(t, "not packed yet", ops.b.put("/v1/orders/"+waiting+"/box", fixed), 409, "NOT_PACKED")
	})
}
