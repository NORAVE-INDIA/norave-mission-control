package app_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Blinking Dot's low stock rule (BD-3): news comes only for the movement that takes a size to its low stock line, and
// for the one that sells it out; the sales in between are not news.
func TestNewsStockLowCrossesTheLineOnce(t *testing.T) {
	c := newCatEnv(t)
	product := c.newProduct("low belt", c.skuPrefix("LOW"))
	c.generate(product, []string{"M"}, nil)
	ids, _ := c.variantIDs(product)
	c.e.exec(`UPDATE catalog.variants SET low_stock_threshold = 2 WHERE id = $1::uuid`, ids[0])
	for _, step := range []struct {
		mode string
		qty  int
	}{{"add", 5}, {"remove", 2}, {"remove", 1}, {"remove", 2}} { // 5, 3, 2 (low), 0 (sold out)
		reason := "adjustment"
		if step.mode == "add" {
			reason = "restock"
		}
		mustCode(t, "stock "+step.mode, c.adjust(ids[0], step.mode, step.qty, reason, "Low stock news test"), 200, "")
	}

	r := c.owner.b.get("/v1/news")
	mustCode(t, "news", r, 200, "")
	var lines []string
	for _, it := range r.arr("items") {
		m := it.(map[string]any)
		if m["kind"] == "stock_low" && m["row"] == product {
			lines = append(lines, m["line"].(string))
			if m["tab"] != "/products" || m["part"] != "sizes" {
				t.Errorf("leads to %v %v, want /products sizes", m["tab"], m["part"])
			}
		}
	}
	want := []string{"Sold out: " + c.name("low belt") + ", size M", "Low stock: " + c.name("low belt") + ", size M, 2 left"}
	if strings.Join(lines, " | ") != strings.Join(want, " | ") {
		t.Errorf("stock news %q, want %q (newest first)", lines, want)
	}
}

// Long on the road (13b-3a): a parcel on its way for the line's whole IST days (7 by default) is marked on On its way
// and is a Blinking Dot; one that left two days ago is neither.
func TestNewsParcelLongOnTheRoad(t *testing.T) {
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
	owner := e.join(auth.RoleOwner)
	// News starts the day a person joined: this test member "joined" a month ago, so an older dispatch can be news.
	e.exec(`UPDATE admin.staff_users SET created_at = now() - interval '30 days' WHERE id = $1::uuid`, owner.id)
	line := e.queryInt(`SELECT road_days FROM ops.delivery_settings ORDER BY version DESC LIMIT 1`)

	shipped := func(daysAgo int) string {
		var id string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode, shipped_at, courier, awb)
		  VALUES ($1, 'shipped', 149900, 149900, true, now() - make_interval(days => $2 + 2), 'simulator', 'test', 'Test Shopper', '+919876543210',
		    '1 Test Road', 'Test City', '07', '110001', now() - make_interval(days => $2), 'DTDC', $3)
		  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid", daysAgo, "TEST"+strings.ToUpper(randHex(5))).Scan(&id); err != nil {
			t.Fatalf("make a shipped test order: %v", err)
		}
		// Orders are never deleted: once checked, it is delivered so it never stays long on the road on development.
		t.Cleanup(func() {
			_, _ = store.Exec(context.Background(), `UPDATE commerce.orders SET status = 'delivered', delivered_at = now() WHERE id = $1::uuid`, id)
		})
		return id
	}
	long, fresh := shipped(line+1), shipped(2)

	r := owner.b.get("/v1/news")
	mustCode(t, "news", r, 200, "")
	got := map[string]string{}
	for _, it := range r.arr("items") {
		m := it.(map[string]any)
		if m["kind"] == "parcel_long" {
			got[m["row"].(string)] = m["line"].(string)
		}
	}
	if !strings.HasSuffix(got[long], " is long on the road") || got[fresh] != "" {
		t.Errorf("parcel_long news %v: want the order %d days out, not the one 2 days out", got, line+1)
	}

	list := owner.b.get("/v1/orders?status=shipped&size=100")
	mustCode(t, "on its way", list, 200, "")
	for _, it := range list.arr("items") {
		m := it.(map[string]any)
		switch m["id"] {
		case long:
			if m["long_on_road"] != true || m["road_days"] != float64(line+1) {
				t.Errorf("long one: long_on_road %v, road_days %v", m["long_on_road"], m["road_days"])
			}
		case fresh:
			if m["long_on_road"] != false || m["road_days"] != 2.0 {
				t.Errorf("fresh one: long_on_road %v, road_days %v", m["long_on_road"], m["road_days"])
			}
		}
	}
}

// A refund the payment engine refused is loud news on the order's refund part (13b-3d), until a later refund of the
// same order went through.
func TestNewsRefundFailed(t *testing.T) {
	e := newEnv(t)
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make test orders")
	}
	ctx := context.Background()
	owner, ops := e.join(auth.RoleOwner), e.join(auth.RoleOperations)
	var order, payment string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode, shipped_at, courier, awb)
	  VALUES ($1, 'returned', 149900, 149900, true, now() - interval '9 days', 'simulator', 'test', 'Test Shopper', '+919876543210',
	    '1 Test Road', 'Test City', '07', '110001', now() - interval '6 days', 'DTDC', $2)
	  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid", "TEST"+strings.ToUpper(randHex(5))).Scan(&order); err != nil {
		t.Fatalf("make a returned test order: %v", err)
	}
	if err := store.QueryRow(ctx, `INSERT INTO commerce.payments (order_id, engine, mode, provider_order_id, amount_paise, status, captured_at)
	  VALUES ($1::uuid, 'simulator', 'test', $2, 149900, 'captured', now() - interval '9 days') RETURNING id::text`, order, "test_"+randHex(8)).Scan(&payment); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exec(ctx, `INSERT INTO commerce.refunds (order_id, payment_id, amount_paise, reason, actor, status)
	  VALUES ($1::uuid, $2::uuid, 149900, 'Lost by the courier: test', 'store', 'failed')`, order, payment); err != nil {
		t.Fatal(err)
	}
	news := func(p *person) string {
		r := p.b.get("/v1/news")
		mustCode(t, "news", r, 200, "")
		for _, it := range r.arr("items") {
			if m := it.(map[string]any); m["kind"] == "refund_failed" && m["row"] == order {
				return m["line"].(string)
			}
		}
		return ""
	}
	if got := news(owner); !strings.HasSuffix(got, " did not go through. Send it again") {
		t.Errorf("owner's refund_failed news: %q", got)
	}
	if got := news(ops); got != "" {
		t.Errorf("operations, who cannot see money, got %q", got)
	}
	if _, err := store.Exec(ctx, `INSERT INTO commerce.refunds (order_id, payment_id, amount_paise, reason, actor, status)
	  VALUES ($1::uuid, $2::uuid, 149900, 'Lost by the courier: test', 'store', 'processed')`, order, payment); err != nil {
		t.Fatal(err)
	}
	if got := news(owner); got != "" {
		t.Errorf("a refund that went through after settles it, got %q", got)
	}
}

// An account locked everywhere after many wrong sign in tries (opening check 2, S14b) is news to the people who
// manage the team, on the Team tab and its row, and never to anyone else.
func TestNewsSignInLocked(t *testing.T) {
	e := newEnv(t)
	owner, admin, editor := e.join(auth.RoleOwner), e.join(auth.RoleAdmin), e.join(auth.RoleEditor)
	p := e.join(auth.RoleViewer)
	bad := loginBody(p.email, "not-the-password-123", goodTurnstile)
	for a := 0; a < 4; a++ {
		b := e.newBrowser()
		for i := 0; i < 5; i++ {
			b.post("/v1/auth/login", bad)
		}
	}
	news := func(q *person) (string, string) {
		r := q.b.get("/v1/news")
		mustCode(t, "news", r, 200, "")
		for _, it := range r.arr("items") {
			if m := it.(map[string]any); m["kind"] == "sign_in_locked" && m["row"] == p.id {
				return m["line"].(string), m["tab"].(string)
			}
		}
		return "", ""
	}
	for _, q := range []*person{owner, admin} {
		if line, tab := news(q); !strings.HasPrefix(line, "Sign in to ") || !strings.HasSuffix(line, " locked after many wrong tries") || tab != "/team" {
			t.Errorf("%s's sign_in_locked news: %q on %q", q.role, line, tab)
		}
	}
	if line, _ := news(editor); line != "" {
		t.Errorf("an editor, who cannot see the team, got %q", line)
	}
}
