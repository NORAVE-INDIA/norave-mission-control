package app_test

import (
	"context"
	"strings"
	"testing"
)

// Phase 5b6: operations books a test return's pickup by hand and checks a piece in from the chat, each asked first and
// refused before asking when the request is not ready; finance's app lists neither tool, and a refund stays on the
// screen.
func TestMCPReturnsHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make a delivered test order")
	}
	ctx := context.Background()
	var order, number, request, line string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, delivered_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
	  VALUES ($1, 'delivered', 299800, 299800, true, now() - interval '5 days', now() - interval '1 day', 'simulator', 'test', 'Test Shopper',
	    '+919876543210', '1 Test Road', 'Test City', '07', '110001') RETURNING id::text`, e.testEmail()).Scan(&order); err != nil {
		t.Fatalf("make a delivered test order: %v", err)
	}
	var orderNo, orderLine string
	if err := store.QueryRow(ctx, `SELECT number FROM commerce.orders WHERE id = $1::uuid`, order).Scan(&orderNo); err != nil {
		t.Fatal(err)
	}
	if err := store.QueryRow(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
	  VALUES ($1::uuid, uuidv7(), 'Test Belt', 'TEST-BELT', 'M', 149900, 2, 299800, current_date) RETURNING id::text`, order).Scan(&orderLine); err != nil {
		t.Fatalf("its line: %v", err)
	}
	if err := store.QueryRow(ctx, `INSERT INTO commerce.return_requests (order_id, state, decided_by, decided_at)
	  VALUES ($1::uuid, 'approved', 'mc:00000000-0000-4000-8000-000000000000', now()) RETURNING id::text, number`, order).Scan(&request, &number); err != nil {
		t.Fatalf("the request: %v", err)
	}
	if err := store.QueryRow(ctx, `INSERT INTO commerce.return_lines (request_id, order_line_id, quantity, reason) VALUES ($1::uuid, $2::uuid, 2, 'damaged') RETURNING id::text`,
		request, orderLine).Scan(&line); err != nil {
		t.Fatalf("its pieces: %v", err)
	}
	// Requests and orders are never deleted; this test one is closed and its checks removed.
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = store.Exec(bg, `UPDATE commerce.return_requests SET state = 'called_off', closed_at = now() WHERE id = $1::uuid AND closed_at IS NULL`, request)
		_, _ = e.mig.Exec(bg, `DELETE FROM ops.return_checks WHERE order_id = $1::uuid`, order)
	})

	oa := newMCPApp(e)
	oa.connect(c.ops, true)
	call := func(tool string, args map[string]any) string {
		t.Helper()
		out, isErr := oa.call(oa.access, tool, args)
		if isErr {
			t.Fatalf("%s: %s", tool, out)
		}
		return out
	}
	yes := func(tool string, args map[string]any, want string) string {
		t.Helper()
		prev := call(tool, args)
		if !strings.Contains(prev, want) || !strings.Contains(prev, "confirm_key") {
			t.Fatalf("%s preview, want %q: %s", tool, want, prev)
		}
		args["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
		return call(tool, args)
	}
	refused := func(tool string, args map[string]any, want string) {
		t.Helper()
		if out, isErr := oa.call(oa.access, tool, args); !isErr || !strings.Contains(out, want) {
			t.Fatalf("%s should be refused with %q: %v %s", tool, want, isErr, out)
		}
	}
	ref := func(more map[string]any) map[string]any {
		args := map[string]any{"id": order, "number": strings.ToLower(number)}
		for k, v := range more {
			args[k] = v
		}
		return args
	}

	// The pickup: a test order never goes to Shiprocket, there is no failed pickup to ask again, by hand is asked first.
	refused("book_return_pickup", ref(map[string]any{"how": "shiprocket"}), "never goes to Shiprocket")
	refused("book_return_pickup", ref(map[string]any{"how": "again"}), "no failed Shiprocket pickup")
	refused("book_return_pickup", ref(map[string]any{"how": "by_hand", "courier": "Delhivery"}), "tracking: Type the tracking number: 6 to 30 letters and numbers.")
	refused("book_return_pickup", ref(map[string]any{"how": "by_hand", "courier": "Delhivery", "tracking": "DLTEST12345", "pickup_on": "2026-02-30"}), "pickup_on: Choose the day")
	yes("book_return_pickup", ref(map[string]any{"how": "by_hand", "courier": "Delhivery", "tracking": "DLTEST12345", "pickup_on": "2026-12-14"}),
		"as booked by hand: Delhivery, tracking DLTEST12345, coming 2026-12-14")
	steps := strings.Join(e.fake.returnSteps(), "\n")
	if !strings.Contains(steps, "/returns/"+number+"/pickup ") || !strings.Contains(steps, `"tracking":"DLTEST12345"`) {
		t.Fatalf("the store was not handed the pickup: %s", steps)
	}

	// A check: never more than came back, not fine needs why, and one asked first is kept once and tells the store.
	refused("check_return_piece", ref(map[string]any{"line": line, "outcome": "fine", "quantity": float64(3)}), "Only 2 of Test Belt, M on "+number)
	refused("check_return_piece", ref(map[string]any{"line": line, "outcome": "not_fine", "quantity": float64(1)}), "why is worn")
	yes("check_return_piece", ref(map[string]any{"line": line, "outcome": "not_fine", "quantity": float64(1), "why": "worn", "note": "Creased at the buckle"}),
		`2 of Test Belt, M on `+number+` (`+orderNo+`) are still to check. Check in 1 of them as not fine (Worn): they stay out of stock with the note \"Creased at the buckle\". The store is told the request is with us.`)
	if n := e.queryInt(`SELECT count(*) FROM ops.return_checks WHERE order_id = $1::uuid AND NOT fine`, order); n != 1 {
		t.Errorf("checks kept = %d, want 1", n)
	}
	if steps := strings.Join(e.fake.returnSteps(), "\n"); !strings.Contains(steps, "/returns/"+number+"/arrived") {
		t.Errorf("the store was not told the request is with us: %s", steps)
	}

	// Finance books and checks nothing: its app lists neither tool, and a refund's steps say it is done on the screen.
	fa := newMCPApp(e)
	fa.connect(c.finance, true)
	list := string(fa.rpc(fa.access, "tools/list", "", nil).body)
	for _, tool := range []string{"book_return_pickup", "check_return_piece"} {
		if strings.Contains(list, `"name":"`+tool+`"`) {
			t.Errorf("finance's app lists %s", tool)
		}
	}
	if out, _ := oa.call(oa.access, "how_to_in_mission_control", map[string]any{"task": "refund the return"}); !strings.Contains(out, "Settle the request") {
		t.Errorf("how_to for refunding a return: %s", out)
	}
}
