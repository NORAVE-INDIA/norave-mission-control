package app_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Change the address before packing (13b-2b) through the real router and database: the whole save, including the
// store's function, the notice for the shopper's email (ops.outbox's own check refused it once) and the timeline.
// Like TestFulfilHTTP, the store's migrator makes the paid test orders, which stay as test orders.
func TestChangeAddressHTTP(t *testing.T) {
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
	paid := func(gstin *string) string {
		var id string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode, gstin)
		  VALUES ($1, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001', $2)
		  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid", gstin).Scan(&id); err != nil {
			t.Fatalf("make a paid test order: %v", err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
		  VALUES ($1::uuid, uuidv7(), 'Test Belt', 'TEST-BELT', 'M', 149900, 1, 149900, current_date + 3)`, id); err != nil {
			t.Fatalf("make its line: %v", err)
		}
		return id
	}
	gstin := "07ABCDE1234F1Z5"
	one, taxed := paid(nil), paid(&gstin)
	owner, ops := e.join(auth.RoleOwner), e.join(auth.RoleOperations)
	finance, viewer := e.join(auth.RoleFinance), e.join(auth.RoleViewer)
	version := func(id string) int {
		r := owner.b.get("/v1/orders/" + id)
		mustCode(t, "read order", r, 200, "")
		return int(r.num("version"))
	}
	body := func(id string, edit func(map[string]any)) map[string]any {
		b := map[string]any{"name": "Test Shopper", "phone": "98765 43210", "line1": "12 New Road", "line2": "", "landmark": "",
			"city": "Noida", "state_code": "09", "pincode": "201301", "note": "", "reason": "Shopper asked for a new address", "version": version(id)}
		if edit != nil {
			edit(b)
		}
		return b
	}
	change := func(p *person, id string, b map[string]any) *resp { return p.b.post("/v1/orders/"+id+"/address", b) }

	t.Run("only owners, admins and operations change it", func(t *testing.T) {
		for role, p := range map[string]*person{"finance": finance, "viewer": viewer} {
			if r := change(p, one, body(one, nil)); r.code != 403 {
				t.Errorf("%s: %d %s, want 403", role, r.code, r.body)
			}
		}
	})

	t.Run("checkout's checks, said per field", func(t *testing.T) {
		r := change(ops, one, body(one, func(b map[string]any) { b["pincode"], b["reason"], b["state_code"] = "2013", "", "97" }))
		mustCode(t, "bad address", r, 422, "VALIDATION")
		for _, f := range []string{"pincode", "reason", "state_code"} {
			if r.field(f) == "" {
				t.Errorf("no message for %s: %s", f, r.body)
			}
		}
	})

	t.Run("a change saves, is on the timeline and queues one notice for the email", func(t *testing.T) {
		v := version(one)
		r := change(ops, one, body(one, nil))
		mustCode(t, "change", r, 200, "")
		if int(r.num("version")) != v+1 {
			t.Fatalf("answer %s", r.body)
		}
		d := owner.b.get("/v1/orders/" + one)
		if d.str("address", "line1") != "12 New Road" || d.str("address", "city") != "Noida" || d.str("address", "state_code") != "09" ||
			d.str("address", "phone") != "+919876543210" {
			t.Fatalf("after the change %s", d.body)
		}
		if n := e.queryInt(`SELECT count(*) FROM ops.outbox WHERE entity = 'order' AND entity_id = $1 AND event = 'order.address'`, one); n != 1 {
			t.Errorf("order.address notices = %d, want 1", n)
		}
		var notes int
		if err := store.QueryRow(ctx, `SELECT count(*) FROM commerce.order_events WHERE order_id = $1::uuid AND note = 'Address changed: Shopper asked for a new address'`, one).Scan(&notes); err != nil || notes != 1 {
			t.Errorf("timeline notes = %d (%v), want 1", notes, err)
		}
	})

	t.Run("an old version is refused, so two people never overwrite each other", func(t *testing.T) {
		mustCode(t, "stale", change(ops, one, body(one, func(b map[string]any) { b["version"] = version(one) - 1 })), 409, "STALE_VERSION")
	})

	t.Run("a GSTIN keeps its state", func(t *testing.T) {
		r := change(ops, taxed, body(taxed, nil))
		mustCode(t, "other state", r, 422, "VALIDATION")
		if r.field("state_code") == "" {
			t.Errorf("message: %s", r.body)
		}
		mustCode(t, "same state", change(ops, taxed, body(taxed, func(b map[string]any) { b["state_code"], b["city"], b["pincode"] = "07", "New Delhi", "110002" })), 200, "")
	})

	t.Run("refused once packed", func(t *testing.T) {
		mustCode(t, "pack", owner.b.post("/v1/orders/"+one+"/pack", map[string]any{"version": version(one), "box": testBox}), 200, "")
		mustCode(t, "change a packed order", change(ops, one, body(one, nil)), 409, "CANNOT_MOVE")
	})
}
