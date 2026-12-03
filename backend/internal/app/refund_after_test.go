package app_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// TestRefundAfterLeft is 13b-3d: an order on its way that came back to us, or that the courier lost, refunded in
// full. One save returns the order, corrects the stock, credits the invoice and settles the mark; then the store is
// asked to refund, saying which of the two happened. Only owners and admins, with a fresh code.
func TestRefundAfterLeft(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make paid orders")
	}
	ctx := context.Background()
	prefix := e.sellerPrefix()
	e.invoiceCleanup(e.snapCounter(prefix, gst.FinancialYear(time.Now())), e.snapCounter(invoice.CreditPrefix, gst.FinancialYear(time.Now())))

	product := c.newProduct("Return Hat", c.skuPrefix("RET"))
	c.generate(product, []string{"M"}, nil)
	variants, _ := c.variantIDs(product)
	e.exec(`UPDATE catalog.products SET hsn_code = '6505', gst_rate_bp = 1800 WHERE id = $1`, product)
	stock := func() int {
		return e.queryInt(`SELECT stock_on_hand FROM catalog.variants WHERE id = $1::uuid`, variants[0])
	}

	var made []string
	t.Cleanup(func() {
		for _, id := range made {
			_, _ = store.Exec(context.Background(), `UPDATE commerce.orders SET is_test = true WHERE id = $1::uuid`, id)
		}
	})
	version := func(id string) int {
		r := c.owner.b.get("/v1/orders/" + id)
		mustCode(t, "read order", r, 200, "")
		return int(r.num("version"))
	}
	// shipped is a paid order on its way, packed (its invoice issued) and dispatched. ready gives its line a stock
	// reservation, as a Ready to ship piece has; without one it is a pre-order piece.
	shipped := func(ready bool) (id, number string) {
		t.Helper()
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'paid', 349900, 349900, false, now(), 'simulator', 'test', $2, '+919876543210', '1 Test Road', 'Test City', '07', '110001')
		  RETURNING id::text, number`, e.testEmail(), e.prefix+"Shopper").Scan(&id, &number); err != nil {
			t.Fatalf("make a paid order: %v", err)
		}
		made = append(made, id)
		var line string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
		  VALUES ($1::uuid, $2::uuid, $3, 'TEST-RET-M', 'M', 349900, 1, 349900, current_date + 3) RETURNING id::text`, id, variants[0], c.name("Return Hat")).Scan(&line); err != nil {
			t.Fatalf("make its line: %v", err)
		}
		if ready {
			var res string
			if err := e.mig.QueryRow(ctx, `INSERT INTO catalog.stock_reservations (variant_id, order_id, session_key, quantity, status, expires_at, committed_at)
			  VALUES ($1::uuid, $2::uuid, 'test-return', 1, 'committed', now(), now()) RETURNING id::text`, variants[0], id).Scan(&res); err != nil {
				t.Fatalf("its reservation: %v", err)
			}
			if _, err := store.Exec(ctx, `UPDATE commerce.order_lines SET reservation_id = $1::uuid WHERE id = $2::uuid`, res, line); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.payments (order_id, engine, mode, provider_order_id, amount_paise, status, captured_at)
		  VALUES ($1::uuid, 'simulator', 'test', $2, 349900, 'captured', now())`, id, "test_"+randHex(8)); err != nil {
			t.Fatalf("its payment: %v", err)
		}
		mustCode(t, "pack", c.ops.b.post("/v1/orders/"+id+"/pack", map[string]any{"version": version(id), "box": testBox}), 200, "")
		mustCode(t, "dispatch", c.ops.b.post("/v1/orders/"+id+"/ship", map[string]any{"courier": "DTDC", "tracking": "TEST" + strings.ToUpper(randHex(5)), "version": version(id)}), 200, "")
		return id, number
	}
	var bodies []string
	fake := func(_ context.Context, path string, body []byte) (int, []byte, error) {
		bodies = append(bodies, path+" "+string(body))
		return http.StatusOK, []byte(`{"status":"processed"}`), nil
	}
	s := orders.NewService(e.pg).WithInvoices(invoice.NewService(e.pg, nil)).WithStore(fake)
	owner := orders.Actor{ID: c.owner.id, Name: c.owner.name}
	credits := func(number string) int {
		return e.queryInt(`SELECT count(*) FROM finance.credit_notes cn JOIN finance.invoices i ON i.id = cn.invoice_id WHERE lower(i.reference) = lower($1)`, number)
	}
	status := func(id string) string { return c.owner.b.get("/v1/orders/" + id).str("status") }

	t.Run("only owners and admins refund, with a fresh code", func(t *testing.T) {
		id, _ := shipped(false)
		for _, p := range []*person{c.ops, c.viewer} {
			if r := p.b.post("/v1/orders/"+id+"/refund-after-left", map[string]any{"after": "lost", "reason": "Lost by the courier"}); r.code != 403 {
				t.Errorf("%s refunds: %d, want 403", p.name, r.code)
			}
		}
		if status(id) != "shipped" {
			t.Errorf("a refused refund moved the order")
		}
	})

	t.Run("came back: the pre-order piece becomes stock, the invoice is credited and the mark settled, once", func(t *testing.T) {
		id, number := shipped(false)
		in := orders.RefundAfterInput{After: "came_back", Reason: "Refused at the door"}
		if _, err := s.RefundAfterLeft(ctx, owner, id, in); err == nil || !strings.Contains(err.Error(), "Mark the parcel as come back to us first") {
			t.Fatalf("came back before it is marked: %v", err)
		}
		mustCode(t, "mark came back", c.ops.b.post("/v1/orders/"+id+"/came-back", map[string]any{"reason": "refused"}), 200, "")
		before := stock()
		bodies = nil
		out, err := s.RefundAfterLeft(ctx, owner, id, in)
		if err != nil || out.RefundStatus != "processed" {
			t.Fatalf("refund: %+v %v", out, err)
		}
		if got := status(id); got != "returned" {
			t.Errorf("status %q, want returned", got)
		}
		if got := stock(); got != before+1 {
			t.Errorf("stock %d, want %d: the pre-order piece is ready to ship now", got, before+1)
		}
		if credits(number) != 1 {
			t.Errorf("credit notes for %s: %d, want 1", number, credits(number))
		}
		if n := e.queryInt(`SELECT count(*) FROM ops.parcel_returns WHERE order_id = $1::uuid AND settled_how = 'refunded'`, id); n != 1 {
			t.Errorf("the mark is not settled as refunded")
		}
		if len(bodies) != 1 || !strings.Contains(bodies[0], "/internal/v1/orders/"+id+"/refund") || !strings.Contains(bodies[0], `"after":"came_back"`) {
			t.Errorf("store asked %v", bodies)
		}
		for _, action := range []string{"order.returned", "order.returned_refunded"} {
			if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = $1 AND entity_id = $2`, action, id); n != 1 {
				t.Errorf("%s audit rows %d, want 1", action, n)
			}
		}
		// Asked again (a refund that did not go through): the store is asked again, nothing else moves, and what
		// happened is read from the order, never from the form.
		if _, err := s.RefundAfterLeft(ctx, owner, id, orders.RefundAfterInput{After: "lost", Reason: "Refused at the door"}); err != nil {
			t.Fatalf("again: %v", err)
		}
		if len(bodies) != 2 || !strings.Contains(bodies[1], `"after":"came_back"`) {
			t.Errorf("the retry told the store %v", bodies)
		}
		if stock() != before+1 || credits(number) != 1 || len(bodies) != 2 {
			t.Errorf("a repeat moved something: stock %d, credit notes %d, store calls %d", stock(), credits(number), len(bodies))
		}
	})

	t.Run("lost: the Ready to ship piece the store's rule put back comes off again, and a parcel back with us is never lost", func(t *testing.T) {
		id, number := shipped(true)
		mustCode(t, "mark came back", c.ops.b.post("/v1/orders/"+id+"/came-back", map[string]any{"reason": "refused"}), 200, "")
		lost := orders.RefundAfterInput{After: "lost", Reason: "No scan for three weeks"}
		if _, err := s.RefundAfterLeft(ctx, owner, id, lost); err == nil || !strings.Contains(err.Error(), "back with us") {
			t.Fatalf("lost while back with us: %v", err)
		}
		mustCode(t, "take the mark back", c.ops.b.post("/v1/orders/"+id+"/came-back/undo", nil), 200, "")
		before := stock()
		if _, err := s.RefundAfterLeft(ctx, owner, id, lost); err != nil {
			t.Fatalf("refund lost: %v", err)
		}
		if got := stock(); got != before {
			t.Errorf("stock %d, want %d: nothing came back", got, before)
		}
		if n := e.queryInt(`SELECT count(*) FROM catalog.stock_movements WHERE variant_id = $1::uuid AND reason = 'adjustment' AND delta = -1 AND note LIKE 'Lost by the courier%'`, variants[0]); n != 1 {
			t.Errorf("the lost piece's adjustment: %d rows, want 1", n)
		}
		if status(id) != "returned" || credits(number) != 1 {
			t.Errorf("status %q, credit notes %d", status(id), credits(number))
		}
	})

	t.Run("a delivered order, or a bad form, is refused", func(t *testing.T) {
		id, _ := shipped(false)
		if _, err := s.RefundAfterLeft(ctx, owner, id, orders.RefundAfterInput{After: "gone", Reason: "x"}); err == nil || !strings.Contains(err.Error(), "check the form") {
			t.Errorf("bad form: %v", err)
		}
		mustCode(t, "deliver", c.ops.b.post("/v1/orders/"+id+"/deliver", map[string]any{"version": version(id), "delivered_on": time.Now().In(gst.IST).Format(time.DateOnly)}), 200, "")
		if _, err := s.RefundAfterLeft(ctx, owner, id, orders.RefundAfterInput{After: "lost", Reason: "Lost by the courier"}); err == nil || !strings.Contains(err.Error(), "on its way") {
			t.Errorf("delivered: %v", err)
		}
	})
}
