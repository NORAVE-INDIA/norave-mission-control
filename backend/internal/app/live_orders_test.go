package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Live tells each order moment (S9a-4b) from the store's own order history, with the amount only for money.view.
func TestLiveTellsOrderMoments(t *testing.T) {
	e := newEnv(t)
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make test orders")
	}
	ctx := context.Background()
	var id, number string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
	  VALUES ($1, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
	  RETURNING id::text, number`, e.prefix+randHex(4)+"@example.invalid").Scan(&id, &number); err != nil {
		t.Fatalf("make a paid test order: %v", err)
	}
	if _, err := store.Exec(ctx, `INSERT INTO commerce.order_events (order_id, from_status, to_status, actor) VALUES ($1, 'pending_payment', 'paid', 'store')`, id); err != nil {
		t.Fatalf("record the payment: %v", err)
	}
	feed := func(b *browser) string {
		r := b.get("/v1/analytics/live")
		if r.code != 200 {
			t.Fatalf("live: %d %s", r.code, r.body)
		}
		var lines []string
		for _, f := range r.json["feed"].([]any) {
			lines = append(lines, f.(map[string]any)["text"].(string))
		}
		return strings.Join(lines, "\n")
	}
	if f := feed(e.join(auth.RoleOwner).b); !strings.Contains(f, "Test order "+number+" paid, ₹1,499") {
		t.Errorf("the owner's feed has no paid line with the amount:\n%s", f)
	}
	f := feed(e.join(auth.RoleViewer).b)
	if !strings.Contains(f, "Test order "+number+" paid") || strings.Contains(f, number+" paid, ₹") {
		t.Errorf("a viewer sees the paid line without the amount:\n%s", f)
	}
}
