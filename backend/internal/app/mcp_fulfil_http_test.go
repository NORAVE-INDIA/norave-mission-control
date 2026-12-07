package app_test

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Phase 18, F4b: operations takes a test order from paid to delivered from the chat, each step asked first and
// refused before asking when the order is not ready; finance is refused with the screen's steps.
func TestMCPFulfilHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make paid orders")
	}
	ctx := context.Background()
	paid := func() string {
		t.Helper()
		var id string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
		  RETURNING id::text`, e.testEmail()).Scan(&id); err != nil {
			t.Fatalf("make a paid test order: %v", err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
		  VALUES ($1::uuid, uuidv7(), 'Test Belt', 'TEST-BELT', 'M', 149900, 1, 149900, current_date + 3)`, id); err != nil {
			t.Fatalf("make its line: %v", err)
		}
		return id
	}
	order, other := paid(), paid()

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
	read := func(id string) *resp { return c.ops.b.get("/v1/orders/" + id) }
	version := func(id string) int { return int(read(id).num("version")) }
	status := func(id string) string { return read(id).str("status") }
	number := read(order).str("number")
	box := map[string]any{"weight_g": 450, "length_cm": 30, "width_cm": 20, "height_cm": 10}

	// Hold and release; a held order is not packed.
	yes("hold_order", map[string]any{"id": order, "reason": "Shopper asked to wait"}, "nobody packs or dispatches it")
	refused("pack_orders", map[string]any{"orders": []any{map[string]any{"id": order, "version": version(order)}}, "box": box}, "on hold")
	yes("release_order", map[string]any{"id": order}, "Shopper asked to wait")

	// A new address before packing; an old version is refused.
	addr := map[string]any{"id": order, "version": version(order), "name": "Test Shopper", "phone": "+919876543210", "line1": "2 New Road",
		"city": "Test City", "state_code": "07", "pincode": "110002", "reason": "The shopper moved"}
	bad := map[string]any{}
	for k, v := range addr {
		bad[k] = v
	}
	bad["pincode"] = "1234"
	refused("change_order_address", bad, "pincode")
	yes("change_order_address", addr, "2 New Road")
	refused("change_order_address", map[string]any{"id": order, "version": version(order) - 1, "name": "x", "phone": "1", "line1": "x", "city": "x",
		"state_code": "07", "pincode": "110002", "reason": "again"}, "read get_order again")

	// Pack the two together; a box with no weight is refused before asking.
	two := []any{map[string]any{"id": order, "version": version(order)}, map[string]any{"id": other, "version": version(other)}}
	refused("pack_orders", map[string]any{"orders": two, "box": map[string]any{"weight_g": 0, "length_cm": 30, "width_cm": 20, "height_cm": 10}}, "box.weight_g")
	yes("pack_orders", map[string]any{"orders": two, "box": box}, "Pack "+number)
	if status(order) != "packed" || status(other) != "packed" {
		t.Fatalf("after packing: %s, %s", status(order), status(other))
	}
	refused("change_order_address", map[string]any{"id": order, "version": version(order), "name": "x", "phone": "1", "line1": "x", "city": "x",
		"state_code": "07", "pincode": "110002", "reason": "late"}, "only before packing")
	call("set_box", map[string]any{"id": order, "box": map[string]any{"weight_g": 500, "length_cm": 30, "width_cm": 20, "height_cm": 10}})
	call("add_order_note", map[string]any{"id": order, "body": "Packed with a dust bag"})

	// Dispatch: an unknown courier is refused before asking; one order with a courier and its charge.
	track := "QA" + strings.ToUpper(randHex(6))
	one := func(tr string) []any {
		return []any{map[string]any{"id": order, "version": version(order), "tracking": tr}}
	}
	refused("ship_orders", map[string]any{"orders": one(track), "courier": "No Such Courier"}, "Choose a courier from the list")
	refused("ship_orders", map[string]any{"orders": []any{map[string]any{"id": order, "version": version(order), "tracking": track},
		map[string]any{"id": other, "version": version(other), "tracking": track + "B"}}, "courier": "Shiprocket"}, "go with one order")
	refused("ship_orders", map[string]any{"orders": one(track), "charge_rupees": 85}, "goes with a courier")
	yes("ship_orders", map[string]any{"orders": one(track), "courier": "Shiprocket", "charge_rupees": 85}, "the courier charged ₹85")
	if status(order) != "shipped" {
		t.Fatalf("after dispatch: %s", status(order))
	}

	// Tracking corrected, came back, sent again, delivered; a day after today is refused.
	fixed := track + "X"
	yes("correct_tracking", map[string]any{"id": order, "version": version(order), "courier": "Shiprocket", "tracking": fixed, "reason": "Typed the wrong number"}, fixed)
	refused("send_again", map[string]any{"id": order, "version": version(order), "courier": "Shiprocket", "tracking": fixed}, "not marked as come back")
	yes("mark_came_back", map[string]any{"id": order, "reason": "not_at_home"}, "Nobody at home")
	refused("mark_delivered", map[string]any{"id": order, "version": version(order), "delivered_on": time.Now().Format(time.DateOnly)}, "came back to us")
	again := fixed + "Y"
	yes("send_again", map[string]any{"id": order, "version": version(order), "courier": "Shiprocket", "tracking": again}, again)
	refused("mark_delivered", map[string]any{"id": order, "version": version(order), "delivered_on": time.Now().AddDate(0, 0, 2).Format(time.DateOnly)}, "not after today")
	yes("mark_delivered", map[string]any{"id": order, "version": version(order), "delivered_on": time.Now().Format(time.DateOnly)}, "delivered on")
	if status(order) != "delivered" || read(order).str("tracking") != again {
		t.Fatalf("after delivery: %s, %s", status(order), read(order).str("tracking"))
	}

	// Keep is for owners and admins: operations' app does not list it; an owner is refused on an order nobody asked to cancel.
	if strings.Contains(string(oa.rpc(oa.access, "tools/list", "", nil).body), `"name":"keep_order"`) {
		t.Fatal("operations' app lists keep_order")
	}
	owner := newMCPApp(e)
	owner.connect(c.owner, true)
	if out, isErr := owner.call(owner.access, "keep_order", map[string]any{"id": other}); !isErr || !strings.Contains(out, "no open request to cancel") {
		t.Fatalf("keep_order without a request: %s", out)
	}

	// Finance packs nothing: its app does not list the tools, and how_to gives the screen's steps.
	fa := newMCPApp(e)
	fa.connect(c.finance, true)
	if strings.Contains(string(fa.rpc(fa.access, "tools/list", "", nil).body), `"name":"pack_orders"`) {
		t.Fatal("finance's app lists pack_orders")
	}
	if out, _ := fa.call(fa.access, "how_to_in_mission_control", map[string]any{"task": "pack orders"}); !strings.Contains(out, "Mark packed") {
		t.Fatalf("finance's how_to for packing: %s", out)
	}
}
