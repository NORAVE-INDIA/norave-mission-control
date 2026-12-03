package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
)

// TestWholeOrderEveryRole is opening check 2 (S14b, step 16a): one real order from paid to a complaint and a refund,
// each of the six roles trying every step. What a role may do works; what it may not is refused (403) and changes
// nothing, exactly as the role table in S14B-OPENING-CHECK-2-PLAN.md says.
func TestWholeOrderEveryRole(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make paid orders")
	}
	ctx := context.Background()
	e.invoiceCleanup(e.snapCounter(e.sellerPrefix(), gst.FinancialYear(time.Now())), e.snapCounter(invoice.CreditPrefix, gst.FinancialYear(time.Now())))
	product := c.newProduct("Walk Hat", c.skuPrefix("WLK"))
	c.generate(product, []string{"M"}, nil)
	variants, _ := c.variantIDs(product)
	e.exec(`UPDATE catalog.products SET hsn_code = '6505', gst_rate_bp = 1800 WHERE id = $1`, product)

	var orders, tickets []string
	t.Cleanup(func() {
		for _, id := range tickets {
			_, _ = store.Exec(context.Background(), `DELETE FROM commerce.order_tickets WHERE id = $1::uuid`, id)
		}
		// Orders are never deleted: they become test orders, so they never count as sales.
		for _, id := range orders {
			_, _ = store.Exec(context.Background(), `UPDATE commerce.orders SET is_test = true WHERE id = $1::uuid`, id)
		}
	})
	paid := func() string {
		t.Helper()
		var id string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'paid', 349900, 349900, false, now(), 'simulator', 'test', $2, '+919876543210', '1 Test Road', 'Test City', '07', '110001')
		  RETURNING id::text`, e.testEmail(), e.prefix+"Shopper").Scan(&id); err != nil {
			t.Fatalf("make a paid order: %v", err)
		}
		orders = append(orders, id)
		if _, err := store.Exec(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
		  VALUES ($1::uuid, $2::uuid, $3, 'TEST-WLK-M', 'M', 349900, 1, 349900, current_date + 3)`, id, variants[0], c.name("Walk Hat")); err != nil {
			t.Fatalf("make its line: %v", err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.payments (order_id, engine, mode, provider_order_id, amount_paise, status, captured_at)
		  VALUES ($1::uuid, 'simulator', 'test', $2, 349900, 'captured', now())`, id, "test_"+randHex(8)); err != nil {
			t.Fatalf("make its payment: %v", err)
		}
		return id
	}
	version := func(id string) int { return int(c.owner.b.get("/v1/orders/" + id).num("version")) }
	status := func(id string) string { return c.owner.b.get("/v1/orders/" + id).str("status") }
	all := map[string]*person{"owner": c.owner, "admin": c.admin, "editor": c.editor, "operations": c.ops, "finance": c.finance, "viewer": c.viewer}
	// refused checks that each named role is turned away (403) and the order is still where it was.
	refused := func(t *testing.T, id, what string, roles []string, call func(p *person) *resp) {
		t.Helper()
		before := status(id)
		for _, role := range roles {
			if r := call(all[role]); r.code != 403 {
				t.Errorf("%s: %s answered %d, want 403", what, role, r.code)
			}
		}
		if after := status(id); after != before {
			t.Errorf("%s: a refused try moved the order from %s to %s", what, before, after)
		}
	}
	order := paid()

	t.Run("everyone sees the order; only the roles that send parcels see where it goes", func(t *testing.T) {
		for role, p := range all {
			r := p.b.get("/v1/orders/" + order)
			if r.code != 200 {
				t.Fatalf("%s reads the order: %d", role, r.code)
			}
			sees := strings.Contains(string(r.body), "9876543210")
			want := role != "editor" && role != "viewer"
			if sees != want {
				t.Errorf("%s sees the phone: %v, want %v", role, sees, want)
			}
		}
	})

	t.Run("pack: operations packs, the invoice is issued; editor, finance and viewer are refused", func(t *testing.T) {
		pack := func(p *person) *resp {
			return p.b.post("/v1/orders/"+order+"/pack", map[string]any{"version": version(order), "box": testBox})
		}
		refused(t, order, "pack", []string{"editor", "finance", "viewer"}, pack)
		mustCode(t, "operations packs", pack(c.ops), 200, "")
		if s := status(order); s != "packed" {
			t.Fatalf("after packing: %s", s)
		}
	})

	t.Run("the invoice prints for owner, admin, operations and finance only", func(t *testing.T) {
		for _, role := range []string{"owner", "admin", "operations", "finance"} {
			if r := all[role].b.get("/v1/orders/" + order + "/invoice"); r.code != 200 || !strings.HasPrefix(string(r.body), "%PDF") {
				t.Errorf("%s prints the invoice: %d", role, r.code)
			}
		}
		refused(t, order, "print the invoice", []string{"editor", "viewer"}, func(p *person) *resp { return p.b.get("/v1/orders/" + order + "/invoice") })
		refused(t, order, "print the box labels", []string{"editor", "finance", "viewer"}, func(p *person) *resp { return p.b.get("/v1/orders/" + order + "/piece-labels") })
		refused(t, order, "the Shiprocket file", []string{"editor", "finance", "viewer"}, func(p *person) *resp { return p.b.get("/v1/orders/shiprocket-file?ids=" + order) })
	})

	t.Run("dispatch: admin sends it; editor, finance and viewer are refused", func(t *testing.T) {
		ship := func(p *person) *resp {
			return p.b.post("/v1/orders/"+order+"/ship", map[string]any{"courier": "Shiprocket", "tracking": "QA" + randHex(6), "version": version(order)})
		}
		refused(t, order, "dispatch", []string{"editor", "finance", "viewer"}, ship)
		mustCode(t, "admin dispatches", ship(c.admin), 200, "")
		if s := status(order); s != "shipped" {
			t.Fatalf("after dispatch: %s", s)
		}
	})

	t.Run("delivered: operations marks it; editor, finance and viewer are refused", func(t *testing.T) {
		deliver := func(p *person) *resp {
			return p.b.post("/v1/orders/"+order+"/deliver", map[string]any{"delivered_on": e.queryStr(`SELECT (now() AT TIME ZONE 'Asia/Kolkata')::date::text`), "version": version(order)})
		}
		refused(t, order, "mark delivered", []string{"editor", "finance", "viewer"}, deliver)
		mustCode(t, "operations marks delivered", deliver(c.ops), 200, "")
		if s := status(order); s != "delivered" {
			t.Fatalf("after delivery: %s", s)
		}
	})

	t.Run("a complaint: seen by owner, admin, operations and finance; answered only by owner, admin and operations", func(t *testing.T) {
		var ticket string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.order_tickets (order_id, topic) VALUES ($1::uuid, 'other') RETURNING id::text`, order).Scan(&ticket); err != nil {
			t.Fatalf("open a complaint: %v", err)
		}
		tickets = append(tickets, ticket)
		for _, role := range []string{"owner", "admin", "operations", "finance"} {
			if r := all[role].b.get("/v1/complaints/" + ticket); r.code != 200 {
				t.Errorf("%s reads the complaint: %d", role, r.code)
			}
		}
		for _, role := range []string{"editor", "viewer"} {
			if r := all[role].b.get("/v1/complaints/" + ticket); r.code != 403 {
				t.Errorf("%s reads the complaint: %d, want 403", role, r.code)
			}
		}
		reply := func(p *person) *resp {
			return p.b.post("/v1/complaints/"+ticket+"/reply", map[string]any{"text": "We are looking into it."})
		}
		refused(t, order, "reply to a complaint", []string{"finance", "editor", "viewer"}, reply)
		// The test store only takes published changes, so an allowed reply reaches it and is refused there, never 403.
		if r := reply(c.ops); r.code == 403 || r.code == 401 {
			t.Errorf("operations replies: %d, want past the permission check", r.code)
		}
	})

	t.Run("the CA download: owner, admin and finance only, after a fresh code", func(t *testing.T) {
		today := e.queryStr(`SELECT (now() AT TIME ZONE 'Asia/Kolkata')::date::text`)
		export := "/v1/orders/export?from=" + today + "&to=" + today
		refused(t, order, "download for the CA", []string{"editor", "operations", "viewer"}, func(p *person) *resp { return p.b.get(export) })
		if r := c.finance.b.get(export); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
			t.Errorf("finance without a fresh code: %d %s, want a step up", r.code, r.errCode())
		}
		e.stepUp(c.finance, c.finance.b)
		if r := c.finance.b.get(export); r.code != 200 {
			t.Errorf("finance downloads for the CA: %d %s", r.code, r.body)
		}
	})

	t.Run("cancel and refund: owner and admin only, after a fresh code", func(t *testing.T) {
		second := paid()
		cancel := func(p *person) *resp {
			return p.b.post("/v1/orders/"+second+"/cancel", map[string]any{"reason": "Opening check: the shopper asked."})
		}
		refused(t, second, "cancel and refund", []string{"editor", "operations", "finance", "viewer"}, cancel)
		refused(t, order, "refund after it left", []string{"editor", "operations", "finance", "viewer"}, func(p *person) *resp {
			return p.b.post("/v1/orders/"+order+"/refund-after-left", map[string]any{"after": "lost", "reason": "Opening check."})
		})
		if r := cancel(c.owner); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
			t.Errorf("owner without a fresh code: %d %s, want a step up", r.code, r.errCode())
		}
		e.stepUp(c.owner, c.owner.b)
		if r := cancel(c.owner); r.code == 403 || r.code == 401 {
			t.Errorf("owner cancels and refunds: %d %s, want past the permission check", r.code, r.body)
		}
	})
}
