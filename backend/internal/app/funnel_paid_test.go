package app_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The Funnel's Checkout and Paid steps (S9a-4c) count a real paid order and leave a test order out. Everything is
// written in one transaction that is rolled back, so no money is left in the dev numbers. The store's login cannot
// read the catalogue, so Demand's Paid column is run by the Demand page test under Mission Control's own login.
func TestFunnelCountsPaidOrders(t *testing.T) {
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 to run against the dev database")
	}
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make orders")
	}
	ctx := context.Background()
	tx, err := store.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := dbq.New(tx)
	from, to := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)

	funnel := func() dbq.AnalyticsFunnelRow {
		r, err := q.AnalyticsFunnel(ctx, dbq.AnalyticsFunnelParams{FromAt: from, ToAt: to})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	before := funnel()

	// Two visits open checkout and start paying: one for a real order that is paid, one for a paid test order.
	for i, test := range []bool{false, true} {
		var visit, number string
		if err := tx.QueryRow(ctx, `INSERT INTO analytics.visits (day_id, landing_path, last_path, source, device, consent, pages)
		    VALUES ('test-funnel-paid-' || $1, '/', '/', 'direct', 'phone', false, 0) RETURNING id::text`, randHex(8)).Scan(&visit); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'paid', 299800, 299800, $2, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
		  RETURNING number`, "test-funnel-"+randHex(4)+"@example.invalid", test).Scan(&number); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO analytics.events (visit_id, name, path, props, occurred_at) VALUES
		    ($1::uuid, 'checkout_open', '/checkout', '{}', now()), ($1::uuid, 'pay_start', '/checkout', jsonb_build_object('order', $2::text), now())`,
			visit, number); err != nil {
			t.Fatalf("visit %d: %v", i, err)
		}
	}

	after := funnel()
	if after.Checkout-before.Checkout != 2 {
		t.Errorf("both visits opened checkout: %d to %d", before.Checkout, after.Checkout)
	}
	if after.Paid-before.Paid != 1 {
		t.Errorf("only the real order counts as paid: %d to %d", before.Paid, after.Paid)
	}
}
