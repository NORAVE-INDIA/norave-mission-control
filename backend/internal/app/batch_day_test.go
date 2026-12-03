package app_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestPackManyHTTP is batch day (13b-4): many orders packed at once into the same kind of box. Each is packed on its
// own, so a refused one says why and never stops the rest; only the people who pack may do it.
func TestPackManyHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make test orders")
	}
	ctx := context.Background()
	// A real product with its HSN code, so the orders' invoices (test copies) can print.
	product := c.newProduct("Batch Belt", c.skuPrefix("BDB"))
	c.generate(product, []string{"M"}, nil)
	variants, _ := c.variantIDs(product)
	e.exec(`UPDATE catalog.products SET hsn_code = '4203', gst_rate_bp = 1200 WHERE id = $1`, product)
	var made []string
	t.Cleanup(func() {
		// Orders are never deleted: once checked they are marked delivered, so none waits in Packed on development.
		for _, id := range made {
			_, _ = store.Exec(context.Background(), `UPDATE commerce.orders SET status = 'delivered', delivered_at = now(), is_test = true WHERE id = $1::uuid`, id)
		}
	})
	paid := func() string {
		var id string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
		  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid").Scan(&id); err != nil {
			t.Fatalf("make a paid test order: %v", err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
		  VALUES ($1::uuid, $2::uuid, 'Test Belt', 'TEST-BELT', 'M', 149900, 1, 149900, current_date + 3)`, id, variants[0]); err != nil {
			t.Fatalf("make its line: %v", err)
		}
		made = append(made, id)
		return id
	}
	owner, ops := e.join(auth.RoleOwner), e.join(auth.RoleOperations)
	finance, editor := e.join(auth.RoleFinance), e.join(auth.RoleEditor)
	version := func(id string) int {
		r := owner.b.get("/v1/orders/" + id)
		mustCode(t, "read order", r, 200, "")
		return int(r.num("version"))
	}
	status := func(id string) string { return owner.b.get("/v1/orders/" + id).str("status") }
	a, b, stale := paid(), paid(), paid()
	box := map[string]any{"weight_g": 450, "length_cm": 30, "width_cm": 20, "height_cm": 8}
	body := func(box map[string]any) map[string]any {
		return map[string]any{"box": box, "orders": []map[string]any{
			{"id": a, "version": version(a)}, {"id": b, "version": version(b)}, {"id": stale, "version": version(stale) + 5}}}
	}

	t.Run("only the people who pack, and a wrong box touches no order", func(t *testing.T) {
		for _, p := range []*person{finance, editor} {
			if r := p.b.post("/v1/orders/pack-many", body(box)); r.code != 403 {
				t.Errorf("%s packs many: %d, want 403", p.role, r.code)
			}
		}
		if r := ops.b.post("/v1/orders/pack-many", body(map[string]any{"weight_g": 0})); r.code == 200 {
			t.Errorf("a box without its weight was taken: %s", r.body)
		}
		if r := ops.b.post("/v1/orders/pack-many", map[string]any{"box": box, "orders": []any{}}); r.code != 400 {
			t.Errorf("no orders: %d, want 400", r.code)
		}
		for _, id := range []string{a, b, stale} {
			if status(id) != "paid" {
				t.Fatalf("an order moved on a refused ask")
			}
		}
	})

	t.Run("each order is packed on its own: two packed, the changed one refused by name", func(t *testing.T) {
		r := ops.b.post("/v1/orders/pack-many", body(box))
		mustCode(t, "pack many", r, 200, "")
		got := map[string]map[string]any{}
		for _, it := range r.arr("orders") {
			m := it.(map[string]any)
			got[m["id"].(string)] = m
		}
		if got[a]["packed"] != true || got[b]["packed"] != true {
			t.Errorf("the two good orders: %v %v", got[a], got[b])
		}
		if got[stale]["packed"] == true || got[stale]["message"] == "" {
			t.Errorf("the changed order: %v", got[stale])
		}
		if status(a) != "packed" || status(b) != "packed" || status(stale) != "paid" {
			t.Errorf("statuses %s %s %s", status(a), status(b), status(stale))
		}
		if d := owner.b.get("/v1/orders/" + a); d.num("box", "weight_g") != 450 {
			t.Errorf("the box is kept on each order: %s", d.body)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'orders.packed_together' AND after->'orders' ? $1 AND after->'orders' ? $2`, a, b); n != 1 {
			t.Errorf("batch audit rows %d, want 1", n)
		}
	})

	t.Run("their invoices print in one file for the people who print invoices, audited once", func(t *testing.T) {
		r := ops.b.get("/v1/orders/invoices-together?ids=" + a + "," + b)
		if r.code != 200 || r.header.Get("Content-Type") != "application/pdf" || len(r.body) < 1000 {
			t.Fatalf("invoices together: %d %s", r.code, r.header.Get("Content-Type"))
		}
		if r := finance.b.get("/v1/orders/invoices-together?ids=" + a); r.code != 200 {
			t.Errorf("finance prints invoices: %d", r.code)
		}
		if r := editor.b.get("/v1/orders/invoices-together?ids=" + a); r.code != 403 {
			t.Errorf("editor prints invoices: %d, want 403", r.code)
		}
		if r := finance.b.get("/v1/orders/labels-together?ids=" + a); r.code != 403 {
			t.Errorf("finance prints box labels: %d, want 403", r.code)
		}
		if r := ops.b.get("/v1/orders/invoices-together?ids="); r.code != 400 {
			t.Errorf("no orders: %d, want 400", r.code)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'invoices.printed_together' AND after->'orders' ? $1 AND after->'orders' ? $2`, a, b); n != 1 {
			t.Errorf("print audit rows %d, want 1", n)
		}
	})

	t.Run("the packed ones download as Shiprocket's bulk file, one row each; a paid one or a test one is refused by name", func(t *testing.T) {
		if r := ops.b.get("/v1/orders/shiprocket-file?ids=" + a); r.code != 409 || r.errCode() != "TEST_ORDER" {
			t.Errorf("a test order in the Shiprocket file: %d %s", r.code, r.body)
		}
		// As real orders (they go back to test orders when the test ends), they make the file.
		if _, err := store.Exec(ctx, `UPDATE commerce.orders SET is_test = false WHERE id = ANY($1::uuid[])`, []string{a, b}); err != nil {
			t.Fatal(err)
		}
		// A real and a test order's invoices never share a file: refused before anything is looked up or printed.
		if r := ops.b.get("/v1/orders/invoices-together?ids=" + a + "," + stale); r.code != 409 || r.errCode() != "TEST_AND_REAL" {
			t.Errorf("a real and a test order's invoices together: %d %s", r.code, r.body)
		}
		r := ops.b.get("/v1/orders/shiprocket-file?ids=" + a + "," + b)
		if r.code != 200 || !strings.HasPrefix(r.header.Get("Content-Type"), "text/csv") {
			t.Fatalf("shiprocket file: %d %s", r.code, r.body)
		}
		rows, err := csv.NewReader(bytes.NewReader(r.body)).ReadAll()
		if err != nil || len(rows) != 3 || rows[0][0] != "*Order Id" || rows[1][3] != "Prepaid" {
			t.Fatalf("rows %q %v", rows, err)
		}
		if r := ops.b.get("/v1/orders/shiprocket-file?ids=" + a + "," + stale); r.code != 409 || r.errCode() != "NOT_PACKED" {
			t.Errorf("a paid order in the file: %d %s", r.code, r.body)
		}
		for _, p := range []*person{finance, editor} {
			if r := p.b.get("/v1/orders/shiprocket-file?ids=" + a); r.code != 403 {
				t.Errorf("%s downloads the Shiprocket file: %d, want 403", p.role, r.code)
			}
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'orders.shiprocket_file' AND actor_id = $1::uuid AND after->>'rows' = '2'`, ops.id); n != 1 {
			t.Errorf("the download is not in the audit log")
		}
	})

	t.Run("tracking numbers back: matched and dispatched with Shiprocket, the rest named with why", func(t *testing.T) {
		num := func(id string) string { return owner.b.get("/v1/orders/" + id).str("number") }
		tag := strings.ToUpper(randHex(4))
		text := num(a) + " SRA" + tag + "01\n" + num(b) + ", SRB" + tag + "02\n" + num(stale) + " SRC" + tag + "03\nNRV-999999999 SRD" + tag + "04\n"
		if r := editor.b.post("/v1/orders/tracking-match", map[string]any{"text": text}); r.code != 403 {
			t.Errorf("editor matches tracking: %d, want 403", r.code)
		}
		r := ops.b.post("/v1/orders/tracking-match", map[string]any{"text": text})
		mustCode(t, "match", r, 200, "")
		var items []map[string]any
		for _, it := range r.arr("orders") {
			items = append(items, it.(map[string]any))
		}
		if len(items) != 4 || items[0]["ok"] != true || items[1]["ok"] != true || items[2]["ok"] == true || items[3]["message"] != "No order with this number." {
			t.Fatalf("matched %v", items)
		}
		var send []map[string]any
		for _, it := range items[:2] {
			send = append(send, map[string]any{"id": it["id"], "version": it["version"], "tracking": it["tracking"]})
		}
		d := ops.b.post("/v1/orders/dispatch-many", map[string]any{"orders": send})
		mustCode(t, "dispatch many", d, 200, "")
		for _, it := range d.arr("orders") {
			if m := it.(map[string]any); m["dispatched"] != true {
				t.Errorf("not dispatched: %v", m)
			}
		}
		if o := owner.b.get("/v1/orders/" + a); o.str("status") != "shipped" || o.str("courier") != "Shiprocket" || !strings.HasPrefix(strings.ToUpper(o.str("tracking")), "SRA") {
			t.Errorf("order a after dispatch: %s", o.body)
		}
		// Matched again, the same lines say they have left, and their numbers are taken.
		again := ops.b.post("/v1/orders/tracking-match", map[string]any{"text": text})
		if m := again.arr("orders")[0].(map[string]any); m["ok"] == true {
			t.Errorf("a dispatched order matched again: %v", m)
		}
	})

	t.Run("the dispatched ones print on the courier's handover list; one not on its way is refused by name", func(t *testing.T) {
		r := ops.b.get("/v1/orders/handover?ids=" + a + "," + b)
		if r.code != 200 || r.header.Get("Content-Type") != "application/pdf" || len(r.body) < 1000 {
			t.Fatalf("handover: %d %s", r.code, r.body)
		}
		if r := ops.b.get("/v1/orders/handover?ids=" + stale); r.code != 409 || r.errCode() != "NOT_ON_ITS_WAY" {
			t.Errorf("an order not on its way: %d %s", r.code, r.body)
		}
		if r := editor.b.get("/v1/orders/handover?ids=" + a); r.code != 403 {
			t.Errorf("editor prints the handover list: %d, want 403", r.code)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'orders.handover_printed' AND actor_id = $1::uuid`, ops.id); n != 1 {
			t.Errorf("handover audit rows %d, want 1", n)
		}
	})
}
