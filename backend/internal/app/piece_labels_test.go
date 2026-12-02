package app_test

import (
	"context"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Piece labels (13c-5) print only for an order whose pieces are going to a shopper: a cancelled order is refused by
// the server, whatever the screen shows, and only the roles that pack may ask. Test orders are made by the store's
// migrator and kept, like every order.
func TestPieceLabelsOnlyForOrdersGoingOut(t *testing.T) {
	e := newEnv(t)
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make test orders")
	}
	ctx := context.Background()
	order := func(status string) string {
		var id string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode, cancelled_at)
		  VALUES ($1, $2, 149900, 149900, true, now() - interval '1 day', 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road',
		    'Test City', '07', '110001', CASE WHEN $2 = 'cancelled' THEN now() END)
		  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid", status).Scan(&id); err != nil {
			t.Fatalf("make a %s test order: %v", status, err)
		}
		return id
	}
	cancelled, packed := order("cancelled"), order("packed")
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)

	mustCode(t, "a cancelled order", owner.b.get("/v1/orders/"+cancelled+"/piece-labels"), 409, "NOT_LABELLED")
	// A packed order passes the status check; this one has no pieces, so it stops at the next one.
	mustCode(t, "a packed order", owner.b.get("/v1/orders/"+packed+"/piece-labels"), 409, "NO_PIECES")
	mustCode(t, "a viewer", viewer.b.get("/v1/orders/"+packed+"/piece-labels"), 403, "")
}
