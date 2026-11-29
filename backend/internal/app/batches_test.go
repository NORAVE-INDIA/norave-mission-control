package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

// storeDB connects as the store's migrator (from the store's own .env), which may write store orders; nil when the
// store's .env is not there, so the checks that need store orders are left out.
func storeDB(t *testing.T) *pgx.Conn {
	t.Helper()
	env, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || env["MIGRATION_DATABASE_URL"] == "" {
		return nil
	}
	c, err := pgx.Connect(context.Background(), env["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

// day is a date n days from today in IST, as the batch form sends it.
func (c *catEnv) day(n int) string {
	ist := time.FixedZone("IST", 5*3600+30*60)
	return c.e.clk.Now().In(ist).AddDate(0, 0, n).Format("2006-01-02")
}

func (c *catEnv) planBatch(t *testing.T, product string, pieces int) *resp {
	t.Helper()
	r := c.owner.b.post("/v1/products/"+product+"/batches", map[string]any{
		"pieces": pieces, "go_ahead": 1, "opens_on": c.day(0), "closes_on": c.day(14), "dispatch_by": c.day(60), "notes": "",
	})
	mustCode(t, "plan batch", c.wrote("plan batch", "batch.created", r), 201, "")
	return r
}

// batchDo runs a batch action as the owner with the batch's current version.
func (c *catEnv) batchDo(t *testing.T, id, action string, body map[string]any) *resp {
	t.Helper()
	cur := c.owner.b.get("/v1/batches/" + id)
	mustCode(t, "read batch", cur, 200, "")
	if body == nil {
		body = map[string]any{}
	}
	body["version"] = int(cur.num("version"))
	return c.owner.b.post("/v1/batches/"+id+"/"+action, body)
}

// testBatches walks a pre-order batch through Mission Control: who may do what, a fresh code for the actions
// that change what shoppers can buy, opening that turns the product Pre-order and keeps it there, one open
// batch per product, extending once, arrival into stock, dispatch, and calling off.
func (c *catEnv) testBatches(t *testing.T) {
	id, variants := c.readyProduct("batch")
	mustCode(t, "publish", c.wrote("publish product", "product.published", c.publishAs(c.owner.b, id, "First release")), 200, "")
	shown := func() string {
		return c.e.queryStr(`SELECT sell_state FROM catalog_public.products_v1 WHERE id = $1::uuid`, id)
	}

	// Who may: everyone looks, only owners and admins plan.
	for _, p := range []*person{c.viewer, c.ops, c.editor, c.finance} {
		mustCode(t, "list as "+p.role, p.b.get("/v1/batches?product="+id), 200, "")
		mustCode(t, "plan as "+p.role, p.b.post("/v1/products/"+id+"/batches", map[string]any{"pieces": 5}), 403, "")
	}
	// A bad plan names its fields.
	bad := c.owner.b.post("/v1/products/"+id+"/batches", map[string]any{
		"pieces": 5, "go_ahead": 9, "opens_on": c.day(0), "closes_on": c.day(-1), "dispatch_by": c.day(-2),
	})
	mustCode(t, "bad plan", bad, 400, "VALIDATION")
	if bad.field("go_ahead") == "" || bad.field("closes_on") == "" || bad.field("dispatch_by") == "" {
		t.Errorf("bad plan fields: %s", bad.body)
	}

	b := c.planBatch(t, id, 5)
	bid := b.str("id")
	if b.str("label") != "Batch 01" || b.str("state") != "planned" || b.str("closes_on") != c.day(14) || b.num("days_to_dispatch") != 60 {
		t.Errorf("planned batch: %s", b.body)
	}
	if n := c.inView("batches_v1", "product_id", id); n != 0 {
		t.Errorf("a planned batch shows on the store")
	}
	r := c.owner.b.patch("/v1/batches/"+bid, map[string]any{
		"version": int(b.num("version")), "pieces": 6, "go_ahead": 3, "opens_on": c.day(0), "closes_on": c.day(14), "dispatch_by": c.day(60),
	})
	mustCode(t, "edit planned", c.wrote("edit batch", "batch.updated", r), 200, "")
	if r.num("pieces") != 6 {
		t.Errorf("edit: %s", r.body)
	}
	mustCode(t, "stale edit", c.owner.b.patch("/v1/batches/"+bid, map[string]any{
		"version": int(b.num("version")), "pieces": 6, "go_ahead": 3, "opens_on": c.day(0), "closes_on": c.day(14), "dispatch_by": c.day(60),
	}), 409, "STALE_VERSION")

	// Opening asks for a fresh code, then turns the product Pre-order at once and tells the store.
	mustCode(t, "open without a fresh code", c.batchDo(t, bid, "open", nil), 403, "STEP_UP_REQUIRED")
	c.e.stepUp(c.owner, c.owner.b)
	calls := c.outboxRows(id, "")
	r = c.batchDo(t, bid, "open", nil)
	mustCode(t, "open", c.wrote("open batch", "batch.opened", r), 200, "")
	if r.str("state") != "open" || r.json["taking"] != true {
		t.Errorf("opened: %s", r.body)
	}
	if shown() != "preorder" || c.outboxRows(id, "") != calls+1 || c.inView("batches_v1", "product_id", id) != 1 {
		t.Errorf("after opening the store shows %q with %d new calls", shown(), c.outboxRows(id, "")-calls)
	}

	// While it is open, publishing the product as Ready to ship is refused in words.
	v := int(c.product(id).num("version"))
	mustCode(t, "ready in the working copy", c.wrote("edit product", "product.updated",
		c.owner.b.patch("/v1/products/"+id, map[string]any{"version": v, "sell_state": "ready"})), 200, "")
	mustCode(t, "publish while open", c.publishAs(c.owner.b, id, "Ready"), 409, "BATCH_OPEN")
	if shown() != "preorder" {
		t.Errorf("a refused publish changed the store to %q", shown())
	}
	v = int(c.product(id).num("version"))
	mustCode(t, "back to pre-order", c.wrote("edit product", "product.updated",
		c.owner.b.patch("/v1/products/"+id, map[string]any{"version": v, "sell_state": "preorder"})), 200, "")

	// One open batch per product.
	b2 := c.planBatch(t, id, 4)
	if b2.str("label") != "Batch 02" {
		t.Errorf("second batch: %s", b2.body)
	}
	mustCode(t, "second open", c.batchDo(t, b2.str("id"), "open", nil), 409, "ANOTHER_BATCH_OPEN")
	mustCode(t, "arrive while open", c.batchDo(t, bid, "arrive", map[string]any{"sizes": []any{}}), 409, "BAD_TRANSITION")

	// Orders holding the batch's pieces (13b-2c): one paid, one still paying, one cancelled. Orders are never
	// deleted, so they stay as test orders with an example.invalid email.
	store := storeDB(t)
	orderOf := func(status string) string {
		var oid string
		ctx := context.Background()
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, $2, 149900, 149900, true, 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
		  RETURNING id::text`, c.e.prefix+randHex(4)+"@example.invalid", status).Scan(&oid); err != nil {
			t.Fatalf("make a %s test order: %v", status, err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, batch_id, dispatch_by)
		  VALUES ($1::uuid, $2::uuid, 'Test Boot', 'TEST-BOOT', 'UK 9', 149900, 1, 149900, $3::uuid, $4::date)`, oid, variants[0], bid, c.day(60)); err != nil {
			t.Fatalf("make its line: %v", err)
		}
		return oid
	}
	var paidOrder, payingOrder, cancelledOrder string
	if store != nil {
		paidOrder, payingOrder, cancelledOrder = orderOf("paid"), orderOf("pending_payment"), orderOf("cancelled")
	} else {
		t.Log("the store's .env is not here, so the orders a new batch date moves are not checked")
	}

	// Extend once: later only, and only once. The first promise is kept.
	mustCode(t, "extend earlier", c.batchDo(t, bid, "extend", map[string]any{"dispatch_by": c.day(30)}), 400, "VALIDATION")
	r = c.batchDo(t, bid, "extend", map[string]any{"dispatch_by": c.day(75)})
	mustCode(t, "extend", c.wrote("extend batch", "batch.extended", r), 200, "")
	if r.str("dispatch_by") != c.day(75) || r.str("first_dispatch_by") != c.day(60) {
		t.Errorf("extended: %s", r.body)
	}
	if store != nil {
		// The orders still to pay or to pack take the new date; only the paid one is noted and its shopper emailed.
		lineDay := func(oid string) string {
			var d string
			if err := store.QueryRow(context.Background(), `SELECT dispatch_by::text FROM commerce.order_lines WHERE order_id = $1::uuid`, oid).Scan(&d); err != nil {
				t.Fatal(err)
			}
			return d
		}
		if lineDay(paidOrder) != c.day(75) || lineDay(payingOrder) != c.day(75) || lineDay(cancelledOrder) != c.day(60) {
			t.Errorf("line dates: paid %s, paying %s, cancelled %s", lineDay(paidOrder), lineDay(payingOrder), lineDay(cancelledOrder))
		}
		var notes int
		if err := store.QueryRow(context.Background(), `SELECT count(*) FROM commerce.order_events WHERE order_id = ANY($1::uuid[]) AND note LIKE 'New dispatch date: %'`,
			[]string{paidOrder, payingOrder, cancelledOrder}).Scan(&notes); err != nil || notes != 1 {
			t.Errorf("timeline notes = %d (%v), want 1 (the paid order)", notes, err)
		}
		for oid, want := range map[string]int{paidOrder: 1, payingOrder: 0, cancelledOrder: 0} {
			if n := c.e.queryInt(`SELECT count(*) FROM ops.outbox WHERE event = 'order.new_date' AND entity_id = $1`, oid); n != want {
				t.Errorf("order.new_date notices for %s = %d, want %d", oid, n, want)
			}
		}
		// Done with them: cancelled, so the batch can be marked dispatched further on (it waits for paid orders).
		if _, err := store.Exec(context.Background(), `UPDATE commerce.orders SET status = 'cancelled', cancelled_at = now() WHERE id = ANY($1::uuid[])`,
			[]string{paidOrder, payingOrder}); err != nil {
			t.Fatal(err)
		}
	}
	mustCode(t, "extend twice", c.batchDo(t, bid, "extend", map[string]any{"dispatch_by": c.day(90)}), 409, "BAD_TRANSITION")

	// Two numbers held on the first size (as the store would at payment), then reservations close.
	c.e.queryInt(`WITH x AS (INSERT INTO catalog.batch_pieces (batch_id, piece_no, variant_id, order_id)
		VALUES ($1::uuid, 1, $2::uuid, gen_random_uuid()), ($1::uuid, 2, $2::uuid, gen_random_uuid()) RETURNING 1) SELECT count(*)::int FROM x`, bid, variants[0])
	r = c.batchDo(t, bid, "close", nil)
	mustCode(t, "close", c.wrote("close batch", "batch.closed", r), 200, "")
	if r.json["taking"] != false || r.num("held") != 2 {
		t.Errorf("closed: %s", r.body)
	}
	mustCode(t, "call off with reservations", c.batchDo(t, bid, "call-off", map[string]any{"reason": "Maker let us down"}), 409, "PIECES_RESERVED")

	r = c.batchDo(t, bid, "go-ahead", map[string]any{"maker_name": "Test Maker", "cost_paise": 1200000})
	mustCode(t, "go ahead", c.wrote("go ahead", "batch.went_ahead", r), 200, "")
	if r.str("state") != "being_made" || r.str("maker_name") != "Test Maker" {
		t.Errorf("going ahead: %s", r.body)
	}

	// Arrival: fewer good pieces than reserved is refused; otherwise the rest goes into stock naming the batch.
	short := c.batchDo(t, bid, "arrive", map[string]any{"sizes": []map[string]any{{"variant_id": variants[0], "good": 1}}})
	mustCode(t, "short arrival", short, 422, "ARRIVAL_COUNTS")
	r = c.batchDo(t, bid, "arrive", map[string]any{"sizes": []map[string]any{
		{"variant_id": variants[0], "good": 4}, {"variant_id": variants[1], "good": 3},
	}})
	mustCode(t, "arrive", c.wrote("arrive", "batch.arrived", r), 200, "")
	if r.str("state") != "ready" {
		t.Errorf("arrived: %s", r.body)
	}
	for i, want := range []int{2, 3} {
		got := c.e.queryInt(`SELECT stock_on_hand FROM catalog.variants WHERE id = $1::uuid`, variants[i])
		moves := c.e.queryInt(`SELECT count(*)::int FROM catalog.stock_movements WHERE variant_id = $1::uuid AND batch_id = $2::uuid`, variants[i], bid)
		if got != want || moves != 1 {
			t.Errorf("size %d: stock %d with %d movements, want %d with 1", i, got, moves, want)
		}
	}
	r = c.batchDo(t, bid, "dispatch", nil)
	mustCode(t, "dispatch", c.wrote("dispatch", "batch.dispatched", r), 200, "")
	if r.json["clock_red"] != false {
		t.Errorf("a dispatched batch's clock is red: %s", r.body)
	}

	// Calling off an open batch with nothing reserved puts the product back to Notify me.
	mustCode(t, "open batch 02", c.wrote("open batch", "batch.opened", c.batchDo(t, b2.str("id"), "open", nil)), 200, "")
	mustCode(t, "call off without a reason", c.batchDo(t, b2.str("id"), "call-off", map[string]any{"reason": ""}), 400, "VALIDATION")
	r = c.batchDo(t, b2.str("id"), "call-off", map[string]any{"reason": "Not enough interest"})
	mustCode(t, "call off", c.wrote("call off", "batch.called_off", r), 200, "")
	if r.str("state") != "called_off" || shown() != "notify" || len(r.arr("actions")) != 0 {
		t.Errorf("called off: %s, store shows %q", r.body, shown())
	}

	// The list shows both, the moving ones first.
	list := c.viewer.b.get("/v1/batches?product=" + id)
	mustCode(t, "list", list, 200, "")
	if n := len(list.arr("items")); n != 2 {
		t.Errorf("list: %s", list.body)
	}

	// Calling off an older, closed batch while a newer one is open leaves the product Pre-order.
	b3 := c.planBatch(t, id, 4)
	mustCode(t, "open batch 03", c.wrote("open batch", "batch.opened", c.batchDo(t, b3.str("id"), "open", nil)), 200, "")
	mustCode(t, "close batch 03", c.wrote("close batch", "batch.closed", c.batchDo(t, b3.str("id"), "close", nil)), 200, "")
	b4 := c.planBatch(t, id, 4)
	mustCode(t, "open batch 04", c.wrote("open batch", "batch.opened", c.batchDo(t, b4.str("id"), "open", nil)), 200, "")
	r = c.batchDo(t, b3.str("id"), "call-off", map[string]any{"reason": "Merged into batch 04"})
	mustCode(t, "call off the older batch", c.wrote("call off", "batch.called_off", r), 200, "")
	if shown() != "preorder" {
		t.Errorf("calling off an older batch moved the product to %q while batch 04 is open", shown())
	}
	if n := c.e.queryInt(`SELECT number FROM catalog_public.batches_v1 WHERE product_id = $1::uuid`, id); n != 4 {
		t.Errorf("the store sees batch %d, want the open batch 4", n)
	}
}
