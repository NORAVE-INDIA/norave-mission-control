package app_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Blinking Dot (S10a1-4) through the real router: a paid test order and a request to cancel are news for everyone who
// sees orders; one owner opening the request clears it for that owner only; an editor never reaches complaints news.
func TestNewsHTTP(t *testing.T) {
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
	// People join first: news starts the day a person joined.
	first, second, editor := e.join(auth.RoleOwner), e.join(auth.RoleOwner), e.join(auth.RoleEditor)

	var order, request string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
	  VALUES ($1, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
	  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid").Scan(&order); err != nil {
		t.Fatalf("make a paid test order: %v", err)
	}
	if err := store.QueryRow(ctx, `INSERT INTO commerce.cancel_requests (order_id, reason) VALUES ($1::uuid, 'Ordered the wrong size') RETURNING id::text`, order).Scan(&request); err != nil {
		t.Fatalf("ask to cancel: %v", err)
	}
	t.Cleanup(func() {
		_, _ = store.Exec(context.Background(), `UPDATE commerce.cancel_requests SET state = 'kept', decided_at = now(), decided_by = 'shopper' WHERE id = $1::uuid AND state = 'open'`, request)
	})

	// has says whether a person's news holds an item of this kind and key, on the order's row.
	has := func(p *person, kind, key string) bool {
		t.Helper()
		r := p.b.get("/v1/news")
		mustCode(t, "news", r, 200, "")
		items, _ := r.json["items"].([]any)
		for _, it := range items {
			m := it.(map[string]any)
			if m["kind"] == kind && m["key"] == key && m["row"] == order {
				return true
			}
		}
		return false
	}

	t.Run("a new order and a request to cancel are news for everyone who sees orders", func(t *testing.T) {
		for name, p := range map[string]*person{"first": first, "second": second, "editor": editor} {
			if !has(p, "order_paid", order) || !has(p, "cancel_requested", request) {
				t.Errorf("%s does not see the news", name)
			}
		}
	})

	t.Run("seen is for the person who opened it only", func(t *testing.T) {
		mustCode(t, "seen", first.b.post("/v1/news/seen", map[string]any{"kind": "cancel_requested", "keys": []string{request}}), 200, "")
		mustCode(t, "seen again", first.b.post("/v1/news/seen", map[string]any{"kind": "cancel_requested", "keys": []string{request}}), 200, "")
		if has(first, "cancel_requested", request) {
			t.Error("the first owner still has the request after opening it")
		}
		if !has(second, "cancel_requested", request) || !has(editor, "cancel_requested", request) {
			t.Error("one person opening it cleared it for the others")
		}
	})

	t.Run("looking at a list is kept, and only for tabs with news for the role", func(t *testing.T) {
		mustCode(t, "looked", second.b.post("/v1/news/looked", map[string]any{"tab": "/orders"}), 200, "")
		r := second.b.get("/v1/news")
		looked, _ := r.json["looked"].(map[string]any)
		if looked["/orders"] == nil {
			t.Errorf("looked = %v", looked)
		}
		mustCode(t, "an editor on complaints", editor.b.post("/v1/news/looked", map[string]any{"tab": "/complaints"}), 422, "VALIDATION")
		mustCode(t, "an editor marking a ticket", editor.b.post("/v1/news/seen", map[string]any{"kind": "ticket_opened", "keys": []string{order}}), 403, "")
	})

	t.Run("mark all seen clears a tab for that person", func(t *testing.T) {
		r := second.b.post("/v1/news/seen-all", map[string]any{"tab": "/orders"})
		mustCode(t, "seen all", r, 200, "")
		if r.num("seen") < 2 {
			t.Errorf("seen %v, want at least the order and its request", r.num("seen"))
		}
		if has(second, "order_paid", order) || has(second, "cancel_requested", request) {
			t.Error("the second owner still has news on Orders")
		}
		if !has(editor, "order_paid", order) {
			t.Error("mark all seen cleared another person's news")
		}
	})
}
