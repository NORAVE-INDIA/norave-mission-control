package app_test

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// Pack, dispatch and delivered (S10a1-1) through the real router and database. The store's migrator (read from the
// store's own .env) makes two paid test orders, because only the store may take payment; orders are never deleted,
// so they stay as test orders on the development database, with an example.invalid email.
func TestFulfilHTTP(t *testing.T) {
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
	one, two := paid(), paid()
	owner, ops := e.join(auth.RoleOwner), e.join(auth.RoleOperations)
	finance, editor := e.join(auth.RoleFinance), e.join(auth.RoleEditor)
	version := func(id string) int {
		r := owner.b.get("/v1/orders/" + id)
		mustCode(t, "read order", r, 200, "")
		return int(r.num("version"))
	}
	post := func(p *person, id, step string, body map[string]any) *resp {
		return p.b.post("/v1/orders/"+id+"/"+step, body)
	}
	notices := func(id, event string) int {
		return e.queryInt(`SELECT count(*) FROM ops.outbox WHERE entity = 'order' AND entity_id = $1 AND event = $2`, id, event)
	}
	awb := strings.ToUpper("T" + randHex(8))
	// storeInt counts in the store's tables, which Mission Control's migrator cannot read.
	storeInt := func(sql string, args ...any) int {
		var n int
		if err := store.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("store query: %v", err)
		}
		return n
	}

	t.Run("only owners, admins and operations pack", func(t *testing.T) {
		for role, p := range map[string]*person{"finance": finance, "editor": editor} {
			if r := post(p, one, "pack", map[string]any{"version": version(one), "box": testBox}); r.code != 403 {
				t.Errorf("%s pack: %d %s, want 403", role, r.code, r.body)
			}
		}
	})

	t.Run("pack, and a second tap is done too", func(t *testing.T) {
		v := version(one)
		r := post(ops, one, "pack", map[string]any{"version": v, "box": testBox})
		mustCode(t, "pack", r, 200, "")
		if r.str("status") != "packed" || int(r.num("version")) != v+1 {
			t.Fatalf("pack answer %s", r.body)
		}
		mustCode(t, "pack again with the old version", post(ops, one, "pack", map[string]any{"version": v, "box": testBox}), 200, "")
		if n := storeInt(`SELECT count(*) FROM commerce.order_events WHERE order_id = $1::uuid AND to_status = 'packed'`, one); n != 1 {
			t.Errorf("packed %d times", n)
		}
	})

	t.Run("dispatch checks the courier and the tracking number", func(t *testing.T) {
		r := post(ops, one, "ship", map[string]any{"courier": "Nobody Express", "tracking": "12", "version": version(one)})
		mustCode(t, "bad dispatch", r, 422, "VALIDATION")
		if r.field("courier") == "" || r.field("tracking") == "" {
			t.Errorf("fields: %s", r.body)
		}
		if r := post(ops, two, "ship", map[string]any{"courier": "Shiprocket", "tracking": awb, "version": version(two)}); r.code != 409 {
			t.Errorf("dispatch before packing: %d %s, want 409", r.code, r.body)
		}
	})

	t.Run("dispatch keeps the tracking link, the charge and one notice for the email", func(t *testing.T) {
		r := post(ops, one, "ship", map[string]any{"courier": "Shiprocket", "tracking": " " + awb + " ", "charge_paise": 8500, "version": version(one)})
		mustCode(t, "ship", r, 200, "")
		d := owner.b.get("/v1/orders/" + one)
		if d.str("status") != "shipped" || d.str("tracking") != awb || d.str("tracking_url") != "https://shiprocket.co/tracking/"+awb || d.num("charge_paise") != 8500 {
			t.Fatalf("after dispatch %s", d.body)
		}
		// The store hears at once, so the On its way email goes now and not at the next scheduled tick.
		if n := e.queryInt(`SELECT count(*) FROM ops.outbox WHERE entity = 'order' AND entity_id = $1 AND event = 'order.shipped' AND status = 'sent'`, one); n != 1 {
			t.Errorf("dispatch notice sent at once: %d, want 1", n)
		}
		if ed := editor.b.get("/v1/orders/" + one); ed.json["charge_paise"] != nil {
			t.Errorf("an editor sees what the parcel cost: %v", ed.json["charge_paise"])
		}
		mustCode(t, "ship again", post(ops, one, "ship", map[string]any{"courier": "Shiprocket", "tracking": awb, "version": version(one) - 1}), 200, "")
		r = post(ops, one, "ship", map[string]any{"courier": "DTDC", "tracking": "OTHER" + awb, "version": version(one) - 1})
		mustCode(t, "ship again with another tracking number", r, 409, "ALREADY_SHIPPED")
		if !strings.Contains(string(r.body), awb) {
			t.Errorf("the refusal names the saved tracking number: %s", r.body)
		}
		mustCode(t, "no version", post(ops, one, "ship", map[string]any{"courier": "Shiprocket", "tracking": awb}), 422, "VALIDATION")
		if n := notices(one, "order.shipped"); n != 1 {
			t.Errorf("order.shipped notices = %d, want 1", n)
		}
	})

	t.Run("a tracking number already on another order is refused", func(t *testing.T) {
		mustCode(t, "pack two", post(ops, two, "pack", map[string]any{"version": version(two), "box": testBox}), 200, "")
		r := post(ops, two, "ship", map[string]any{"courier": "Delhivery", "tracking": strings.ToLower(awb), "version": version(two)})
		mustCode(t, "same tracking", r, 422, "VALIDATION")
		if !strings.Contains(r.field("tracking"), "Another order") {
			t.Errorf("message: %s", r.body)
		}
	})

	t.Run("tracking is corrected with a reason while on its way", func(t *testing.T) {
		mustCode(t, "ship two", post(ops, two, "ship", map[string]any{"courier": "Delhivery", "tracking": awb + "X", "version": version(two)}), 200, "")
		r := post(ops, two, "tracking", map[string]any{"courier": "Shiprocket", "tracking": awb + "Y", "reason": "Typed the wrong number", "version": version(two)})
		mustCode(t, "correct", r, 200, "")
		d := owner.b.get("/v1/orders/" + two)
		if d.str("courier") != "Shiprocket" || d.str("tracking") != awb+"Y" || d.str("tracking_url") != "https://shiprocket.co/tracking/"+awb+"Y" {
			t.Fatalf("after correcting %s", d.body)
		}
		same := post(ops, two, "tracking", map[string]any{"courier": "Shiprocket", "tracking": strings.ToLower(awb + "Y"), "reason": "Typed it again", "version": version(two)})
		mustCode(t, "correct with nothing changed", same, 422, "VALIDATION")
		if !strings.Contains(same.field("tracking"), "already has") {
			t.Errorf("message: %s", same.body)
		}
		if n := notices(two, "order.tracking"); n != 1 {
			t.Errorf("order.tracking notices = %d, want 1", n)
		}
		if n := storeInt(`SELECT count(*) FROM commerce.order_events WHERE order_id = $1::uuid AND note LIKE 'Tracking corrected: Typed%'`, two); n != 1 {
			t.Errorf("timeline rows for the correction = %d", n)
		}
	})

	t.Run("delivered on a day, never a later one", func(t *testing.T) {
		ist := time.FixedZone("IST", 5*3600+30*60)
		tomorrow := time.Now().In(ist).AddDate(0, 0, 1).Format(time.DateOnly)
		r := post(ops, one, "deliver", map[string]any{"delivered_on": tomorrow, "version": version(one)})
		mustCode(t, "tomorrow", r, 422, "VALIDATION")
		if r.field("delivered_on") == "" {
			t.Errorf("fields: %s", r.body)
		}
		today := time.Now().In(ist).Format(time.DateOnly)
		mustCode(t, "deliver", post(ops, one, "deliver", map[string]any{"delivered_on": today, "version": version(one)}), 200, "")
		if n := notices(one, "order.delivered"); n != 1 {
			t.Errorf("order.delivered notices = %d, want 1", n)
		}
		if r := post(ops, one, "tracking", map[string]any{"courier": "Shiprocket", "tracking": awb + "Z", "reason": "Too late", "version": version(one)}); r.code != http.StatusConflict {
			t.Errorf("correcting a delivered order: %d %s, want 409", r.code, r.body)
		}
	})

	t.Run("a held order is not packed until released, and team notes stay with the team", func(t *testing.T) {
		held := paid()
		if r := post(editor, held, "hold", map[string]any{"reason": "Check the address"}); r.code != 403 {
			t.Errorf("editor hold: %d %s, want 403", r.code, r.body)
		}
		mustCode(t, "hold with no reason", post(ops, held, "hold", map[string]any{"reason": " "}), 422, "VALIDATION")
		mustCode(t, "hold", post(ops, held, "hold", map[string]any{"reason": "Check the address"}), 200, "")
		mustCode(t, "hold again", post(ops, held, "hold", map[string]any{"reason": "Another reason"}), 200, "")
		r := post(ops, held, "pack", map[string]any{"version": version(held), "box": testBox})
		mustCode(t, "pack while held", r, 409, "ON_HOLD")
		if !strings.Contains(string(r.body), "Check the address") {
			t.Errorf("the refusal names the reason: %s", r.body)
		}
		inHeld := owner.b.get("/v1/orders?status=held&size=100")
		mustCode(t, "held list", inHeld, 200, "")
		toPack := owner.b.get("/v1/orders?status=paid&size=100")
		if !strings.Contains(string(inHeld.body), held) || strings.Contains(string(toPack.body), held) {
			t.Errorf("a held order shows under On hold only")
		}
		mustCode(t, "note", post(ops, held, "notes", map[string]any{"body": "Shopper asked to call before dispatch"}), 200, "")
		if f := finance.b.get("/v1/orders/" + held); !strings.Contains(string(f.body), "Shopper asked to call") || !strings.Contains(string(f.body), "Check the address") {
			t.Errorf("finance sees the hold and the note: %s", f.body)
		}
		if ed := editor.b.get("/v1/orders/" + held); strings.Contains(string(ed.body), "Shopper asked to call") {
			t.Errorf("an editor sees a team note")
		}
		mustCode(t, "release", post(ops, held, "release", map[string]any{}), 200, "")
		mustCode(t, "release again", post(ops, held, "release", map[string]any{}), 200, "")
		mustCode(t, "pack after release", post(ops, held, "pack", map[string]any{"version": version(held), "box": testBox}), 200, "")
		for _, action := range []string{"order.held", "order.released", "order.noted"} {
			if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND action = $2`, held, action); n != 1 {
				t.Errorf("%s audit rows = %d, want 1", action, n)
			}
		}
	})

	t.Run("a batch waits for an order that also waits for another batch, and says so", func(t *testing.T) {
		prod := e.queryStr(`INSERT INTO catalog.products (slug, name, status, sell_state) VALUES ($1, $2, 'active', 'preorder') RETURNING id::text`,
			e.prefix+"two-batches", e.prefix+"Two batches")
		batch := func(n int, state string) string {
			return e.queryStr(`INSERT INTO catalog.batches (product_id, number, pieces, go_ahead, opens_at, closes_at, dispatch_by, state)
			  VALUES ($1::uuid, $2, 5, 1, now() - interval '20 days', now() - interval '10 days', current_date + 30, $3) RETURNING id::text`, prod, n, state)
		}
		arrived, making := batch(1, "ready"), batch(2, "being_made")
		order := paid()
		if _, err := store.Exec(ctx, `UPDATE commerce.order_lines SET batch_id = $2::uuid WHERE order_id = $1::uuid`, order, arrived); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by, batch_id)
		  VALUES ($1::uuid, uuidv7(), 'Test Belt', 'TEST-BELT', 'L', 149900, 1, 149900, current_date + 30, $2::uuid)`, order, making); err != nil {
			t.Fatal(err)
		}
		cur := owner.b.get("/v1/batches/" + arrived)
		mustCode(t, "read batch", cur, 200, "")
		r := owner.b.post("/v1/batches/"+arrived+"/dispatch", map[string]any{"version": int(cur.num("version"))})
		mustCode(t, "dispatch the arrived batch", r, 409, "ORDERS_WAITING")
		if !strings.Contains(string(r.body), "1 order of this batch has not left us yet") || !strings.Contains(string(r.body), "1 of them also waits for another batch to arrive") {
			t.Errorf("message: %s", r.body)
		}
	})

	t.Run("a packed order the shopper asked to cancel is not dispatched, and after a day it is cancelled and refunded", func(t *testing.T) {
		three := paid()
		mustCode(t, "pack three", post(ops, three, "pack", map[string]any{"version": version(three), "box": testBox}), 200, "")
		if _, err := store.Exec(ctx, `INSERT INTO commerce.payments (order_id, engine, mode, provider_order_id, provider_payment_id, amount_paise, status, captured_at)
		  VALUES ($1::uuid, 'simulator', 'test', $2, $3, 149900, 'captured', now())`, three, "sim_order_"+randHex(8), "sim_pay_"+randHex(8)); err != nil {
			t.Fatalf("its payment: %v", err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.cancel_requests (order_id, reason, requested_at) VALUES ($1::uuid, 'Ordered the wrong size', now() - interval '25 hours')`, three); err != nil {
			t.Fatalf("ask to cancel: %v", err)
		}
		t.Cleanup(func() {
			_, _ = store.Exec(context.Background(), `UPDATE commerce.cancel_requests SET state = 'accepted', decided_at = now(), decided_by = 'store' WHERE order_id = $1::uuid AND state = 'open'`, three)
		})
		r := post(ops, three, "ship", map[string]any{"courier": "Shiprocket", "tracking": "C" + awb, "version": version(three)})
		mustCode(t, "dispatch while asked to cancel", r, 409, "CANCEL_REQUESTED")
		if !strings.Contains(string(r.body), "before dispatching") {
			t.Errorf("the refusal says what to do first: %s", r.body)
		}
		var refunded []string
		fake := func(_ context.Context, path string, _ []byte) (int, []byte, error) {
			refunded = append(refunded, path)
			return http.StatusOK, []byte(`{"status":"processed"}`), nil
		}
		s := orders.NewService(e.pg).WithInvoices(invoice.NewService(e.pg, nil)).WithStore(fake)
		if _, err := s.AcceptDuePacked(ctx, time.Now()); err != nil {
			t.Logf("other due requests on the development database: %v", err)
		}
		if d := owner.b.get("/v1/orders/" + three); d.str("status") != "cancelled" {
			t.Fatalf("after a day: %s, want cancelled", d.str("status"))
		}
		if !strings.Contains(strings.Join(refunded, " "), "/internal/v1/orders/"+three+"/refund") {
			t.Errorf("the store was not asked to refund it: %v", refunded)
		}
	})

	t.Run("every step is in the audit log with who did it", func(t *testing.T) {
		for _, action := range []string{"order.packed", "order.shipped", "order.delivered"} {
			if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND action = $2 AND actor_id = $3::uuid`, one, action, ops.id); n != 1 {
				t.Errorf("%s audit rows = %d, want 1", action, n)
			}
		}
		if n := storeInt(`SELECT count(*) FROM commerce.order_events WHERE order_id = $1::uuid AND actor = $2`, one, fmt.Sprintf("mc:%s", ops.id)); n != 3 {
			t.Errorf("timeline rows by the packer = %d, want 3", n)
		}
	})
}
