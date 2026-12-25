package app_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// alertInbox is a fake sender that keeps every email.
type alertInbox struct {
	mu  sync.Mutex
	got []mail.Message
}

func (a *alertInbox) Send(_ context.Context, m mail.Message) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.got = append(a.got, m)
	return "fake", nil
}

// downMail is a sender that refuses every email, as when Resend is down.
type downMail struct{}

func (downMail) Send(context.Context, mail.Message) (string, error) {
	return "", errors.New("mail is down")
}

func (a *alertInbox) to(email, number string) []mail.Message {
	var out []mail.Message
	for _, m := range a.got {
		if strings.EqualFold(m.To, email) && strings.HasSuffix(m.Subject, " "+number) {
			out = append(out, m)
		}
	}
	return out
}

// New order alerts (S9a-4d): the switch in Your account follows the role until the person chooses, a paid order is
// emailed once to everyone whose switch is on, and the amount goes only to money.view.
func TestOrderAlerts(t *testing.T) {
	e := newEnv(t)
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make test orders")
	}
	ctx := context.Background()
	owner, viewer, editor := e.join(auth.RoleOwner), e.join(auth.RoleViewer), e.join(auth.RoleEditor)

	switchOf := func(p *person) map[string]any {
		r := p.b.get("/v1/account/order-alerts")
		if r.code != 200 {
			t.Fatalf("%s order alerts: %d %s", p.role, r.code, r.body)
		}
		return r.json
	}
	if s := switchOf(owner); s["on"] != true || s["default"] != true || s["money"] != true {
		t.Fatalf("owner: %v", s)
	}
	if s := switchOf(viewer); s["on"] != false || s["money"] != false {
		t.Fatalf("viewer: %v", s)
	}
	if r := viewer.b.call("PUT", "/v1/account/order-alerts", map[string]any{"on": true}); r.code != 200 || r.json["on"] != true {
		t.Fatalf("viewer switches on: %d %s", r.code, r.body)
	}
	if r := viewer.b.call("PUT", "/v1/account/order-alerts", map[string]any{}); r.code != 400 && r.code != 422 {
		t.Fatalf("no choice is refused: %d %s", r.code, r.body)
	}

	var orderID, number string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
	  VALUES ($1, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
	  RETURNING id::text, number`, e.prefix+randHex(4)+"@example.invalid").Scan(&orderID, &number); err != nil {
		t.Fatalf("make a paid test order: %v", err)
	}

	// A database test's order (its shopper's address can never get email) is set aside and told to no one, so the
	// tests never fill the team's inbox; the rest of this test turns that off to see the alert itself.
	quiet := &alertInbox{}
	// A run takes 50, and nothing drains the test database between runs: go on until this order's turn.
	for i := 0; i < 20 && e.queryInt(`SELECT count(*) FROM ops.order_alerts WHERE order_id = $1::uuid`, orderID) == 0; i++ {
		if _, err := orders.NewService(e.pool).SendAlerts(ctx, quiet, "NORAVÉ <alerts@example.invalid>", "https://mc.example"); err != nil {
			t.Fatal(err)
		}
	}
	if got := quiet.to(owner.email, number); len(got) != 0 {
		t.Fatalf("a test address's order was emailed to the owner: %d", len(got))
	}
	if n := e.queryInt(`SELECT count(*) FROM ops.order_alerts WHERE order_id = $1::uuid AND sent_to = 0`, orderID); n != 1 {
		t.Fatalf("the test order is not set aside: %d", n)
	}
	e.exec(`DELETE FROM ops.order_alerts WHERE order_id = $1::uuid`, orderID)

	inbox := &alertInbox{}
	svc := orders.NewService(e.pool).WithTestShopperAlerts()
	// Email down: nothing goes out, and the order waits for the next run instead of being marked sent.
	if _, err := svc.SendAlerts(ctx, downMail{}, "NORAVÉ <alerts@example.invalid>", "https://mc.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SendAlerts(ctx, inbox, "NORAVÉ <alerts@example.invalid>", "https://mc.example"); err != nil {
		t.Fatal(err)
	}
	own := inbox.to(owner.email, number)
	if len(own) != 1 || own[0].Subject != "Test order "+number || !strings.Contains(own[0].Text, "₹1,499") {
		t.Fatalf("the owner gets one alert with the amount: %+v", own)
	}
	view := inbox.to(viewer.email, number)
	if len(view) != 1 || strings.Contains(view[0].Text+view[0].HTML, "₹") {
		t.Fatalf("the viewer who switched on gets one alert without the amount: %+v", view)
	}
	if got := inbox.to(editor.email, number); len(got) != 0 {
		t.Fatalf("an editor gets none unless they switch on: %d", len(got))
	}

	before := len(inbox.got)
	if _, err := svc.SendAlerts(ctx, inbox, "NORAVÉ <alerts@example.invalid>", "https://mc.example"); err != nil {
		t.Fatal(err)
	}
	if again := inbox.to(owner.email, number); len(again) != 1 {
		t.Fatalf("a second run sends the order again: %d emails, %d new in all", len(again), len(inbox.got)-before)
	}
}
