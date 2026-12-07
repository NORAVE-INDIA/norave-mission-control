package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestOrdersRefundsList is D1: the dashboard's Refunds tile opens /orders?status=refunds, so that list holds exactly
// what the tile counts: real orders with a refund made in the last 7 days.
func TestOrdersRefundsList(t *testing.T) {
	e := newEnv(t)
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make orders")
	}
	ctx := context.Background()
	viewer := e.join(auth.RoleViewer)
	var made []string
	t.Cleanup(func() {
		for _, id := range made {
			_, _ = store.Exec(context.Background(), `UPDATE commerce.orders SET is_test = true WHERE id = $1::uuid`, id)
		}
	})
	// refunded makes an order with a processed refund made daysAgo.
	refunded := func(isTest bool, daysAgo int) string {
		t.Helper()
		var id, pay string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'cancelled', 100000, 100000, $2, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
		  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid", isTest).Scan(&id); err != nil {
			t.Fatalf("make an order: %v", err)
		}
		made = append(made, id)
		if err := store.QueryRow(ctx, `INSERT INTO commerce.payments (order_id, engine, mode, provider_order_id, amount_paise, status, captured_at)
		  VALUES ($1::uuid, 'simulator', 'test', $2, 100000, 'captured', now()) RETURNING id::text`, id, "test_"+randHex(8)).Scan(&pay); err != nil {
			t.Fatalf("its payment: %v", err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.refunds (order_id, payment_id, amount_paise, reason, actor, status, created_at)
		  VALUES ($1::uuid, $2::uuid, 100000, 'Test refund', 'store', 'processed', now() - make_interval(days => $3))`, id, pay, daysAgo); err != nil {
			t.Fatalf("its refund: %v", err)
		}
		return id
	}
	recent, old, test := refunded(false, 2), refunded(false, 10), refunded(true, 1)

	r := viewer.b.get("/v1/orders?status=refunds&size=100")
	mustCode(t, "refunds list", r, 200, "")
	body := string(r.body)
	if !strings.Contains(body, recent) {
		t.Errorf("a real order refunded 2 days ago is missing")
	}
	if strings.Contains(body, old) {
		t.Errorf("an order refunded 10 days ago shows")
	}
	if strings.Contains(body, test) {
		t.Errorf("a test order shows")
	}
}
