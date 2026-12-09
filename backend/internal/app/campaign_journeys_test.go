package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/campaigns"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
)

// journeyIn finds one journey on the Journeys tab.
func journeyIn(t *testing.T, r *resp, kind string) map[string]any {
	t.Helper()
	for _, it := range r.arr("items") {
		if m := it.(map[string]any); m["kind"] == kind {
			return m
		}
	}
	t.Fatalf("no journey %q in %s", kind, r.body)
	return nil
}

// TestCampaignJourneysHTTP (15f): who may read, change and switch journeys; words checked with their details; default
// words kept as the defaults; and the worker's run: a batch opening hands Back for your size to the product's list
// (marked told) and Batch opening to everyone else on Every new batch, an unpaid order gets one reminder that is called
// off once it is paid, a quiet buyer gets Win back, and a second run hands nothing again.
func TestCampaignJourneysHTTP(t *testing.T) {
	p := newPeopleEnv(t)
	e := p.e
	ctx := context.Background()
	owner, editor, viewer, finance := e.join(auth.RoleOwner), e.join(auth.RoleEditor), e.join(auth.RoleViewer), e.join(auth.RoleFinance)
	start := time.Now().Add(-time.Second)
	// The journeys are shared with every development run: put them back as they were, and drop what this run handed.
	saved := e.queryStr(`SELECT json_agg(j)::text FROM content.journeys j`)
	t.Cleanup(func() {
		e.exec(`DELETE FROM content.journey_emails WHERE handed_at >= $1::timestamptz`, start)
		e.exec(`UPDATE content.journeys j SET is_on = s.is_on, on_since = s.on_since, wait_hours = s.wait_hours, subject = s.subject,
		          body = s.body, button_label = s.button_label, button_path = s.button_path, updated_by_name = s.updated_by_name
		        FROM json_populate_recordset(NULL::content.journeys, $1::json) s WHERE s.kind = j.kind`, saved)
	})

	// Everyone who sees campaigns reads the journeys; finance does not.
	r := viewer.b.get("/v1/campaigns/journeys")
	mustCode(t, "viewer reads", r, 200, "")
	if len(r.arr("items")) != 4 || boolAt(r, "can_edit") || boolAt(r, "can_switch") {
		t.Errorf("viewer reads: %s", r.body)
	}
	if j := journeyIn(t, r, "batch_opening"); j["batch"] != true || !strings.Contains(j["words"].(map[string]any)["subject"].(string), "{product}") {
		t.Errorf("batch opening: %v", j)
	}
	mustCode(t, "finance reads", finance.b.get("/v1/campaigns/journeys"), 403, "")

	// Editors change words and waits; only owners and admins switch. Each save carries when the screen read it.
	seen := func(kind string) string {
		return journeyIn(t, owner.b.get("/v1/campaigns/journeys"), kind)["updated_at"].(string)
	}
	words := map[string]any{"subject": "{product} is back for you", "body": "{first_name}, {batch} is open.", "button_label": "Reserve", "button_path": "", "updated_at": seen("back_in_size")}
	mustCode(t, "viewer saves", viewer.b.put("/v1/campaigns/journeys/back_in_size", words), 403, "FORBIDDEN")
	mustCode(t, "editor saves", editor.b.put("/v1/campaigns/journeys/back_in_size", words), 200, "")
	mustCode(t, "a save over a newer change", editor.b.put("/v1/campaigns/journeys/back_in_size", words), 409, "STALE_VERSION")
	mustCode(t, "editor switches", editor.b.post("/v1/campaigns/journeys/back_in_size/switch", map[string]any{"on": true}), 403, "FORBIDDEN")
	mustCode(t, "no such journey", editor.b.put("/v1/campaigns/journeys/nothing", words), 404, "")
	r = editor.b.put("/v1/campaigns/journeys/checkout_left", map[string]any{"subject": "{product} waits", "body": "x", "button_label": "Go", "button_path": "/checkout", "wait_hours": 3, "updated_at": seen("checkout_left")})
	if r.code != 422 || r.field("subject") == "" {
		t.Errorf("{product} outside a batch journey: %d %s", r.code, r.body)
	}
	r = editor.b.put("/v1/campaigns/journeys/checkout_left", map[string]any{"subject": "x", "body": "y", "button_label": "Go", "button_path": "/checkout", "wait_hours": 200, "updated_at": seen("checkout_left")})
	if r.code != 422 || r.field("wait_hours") == "" {
		t.Errorf("wait too long: %d %s", r.code, r.body)
	}
	r = editor.b.put("/v1/campaigns/journeys/win_back", map[string]any{"subject": "x", "body": "y", "button_label": "Go", "button_path": "/shop", "wait_hours": 31*24 + 5, "updated_at": seen("win_back")})
	if r.code != 422 || r.field("wait_hours") == "" {
		t.Errorf("wait not in days: %d %s", r.code, r.body)
	}
	// The default words are kept as the defaults (empty), so a new default reaches them.
	r = owner.b.get("/v1/campaigns/journeys")
	def := journeyIn(t, r, "win_back")["defaults"].(map[string]any)
	def["wait_hours"] = 30 * 24
	def["updated_at"] = seen("win_back")
	mustCode(t, "save the defaults", editor.b.put("/v1/campaigns/journeys/win_back", def), 200, "")
	if n := p.count(`SELECT count(*)::int FROM content.journeys WHERE kind = 'win_back' AND subject IS NULL AND body IS NULL AND wait_hours = 720`); n != 1 {
		t.Errorf("defaults kept as words")
	}
	r = viewer.b.post("/v1/campaigns/journeys/batch_opening/preview", map[string]any{"subject": "{batch} of {product}", "body": "{first_name}, it is open.", "button_label": "Reserve"})
	mustCode(t, "viewer preview", r, 200, "")
	if calls := e.fake.messageCalls(); len(calls) == 0 || !strings.Contains(calls[len(calls)-1], `"subject":"Batch 02 of The Ranger"`) ||
		!strings.Contains(calls[len(calls)-1], `"channel":"new_batches"`) {
		t.Errorf("preview at the store: %v", calls)
	}

	// The people. listed: on the product's Notify me list and on Every new batch; batch: on Every new batch only;
	// cart: said yes to offers and left an order unpaid; quiet: said yes to offers, last bought 31 days ago.
	person := func(name string, offers bool) string {
		var id string
		if err := p.store.QueryRow(ctx, `INSERT INTO commerce.customers (email, full_name, contact_ok, contact_ok_at, signup_page, offers_ok, offers_ok_at)
			VALUES ($1::citext, 'Test Journey', true, now(), 'journeys', $2::boolean, now()) RETURNING id::text`, "test-"+e.run+"-"+name+"@example.com", offers).Scan(&id); err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
		p.people = append(p.people, id)
		return id
	}
	// Orders are never deleted: once checked they become test orders that name nobody, so the people can go.
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make test orders")
	}
	// A run stopped half way leaves its people and orders: clear only those, so they are not owed emails now.
	leftover := `SELECT id FROM commerce.customers WHERE email ~ '^test-[0-9a-f]+-(listed|batch|cart|quiet|late)@example\.com$'`
	if _, err := store.Exec(ctx, `UPDATE commerce.orders SET is_test = true, customer_id = NULL WHERE customer_id IN (`+leftover+`)`); err != nil {
		t.Fatalf("clear leftover orders: %v", err)
	}
	if _, err := store.Exec(ctx, `DELETE FROM commerce.customers WHERE id IN (`+leftover+`)`); err != nil {
		t.Fatalf("clear leftover people: %v", err)
	}
	listed, batch, cart, quiet := person("listed", false), person("batch", false), person("cart", true), person("quiet", true)
	p.join(listed, "product", p.product, time.Now())
	var orders []string
	t.Cleanup(func() {
		for _, id := range orders {
			_, _ = store.Exec(context.Background(), `UPDATE commerce.orders SET is_test = true, customer_id = NULL WHERE id = $1::uuid`, id)
		}
	})
	order := func(who, status string, created time.Time, paid *time.Time) string {
		var id string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (customer_id, email, status, subtotal_paise, total_paise, is_test, paid_at, created_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1::uuid, $2, $3, 149900, 149900, false, $4, $5, 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
		  RETURNING id::text`, who, e.prefix+randHex(4)+"@example.invalid", status, paid, created).Scan(&id); err != nil {
			t.Fatalf("make an order: %v", err)
		}
		orders = append(orders, id)
		return id
	}
	unpaid := order(cart, "pending_payment", time.Now().Add(-4*time.Hour), nil)
	// The team cancelled quiet's unpaid order (out of stock): no reminder, only the store's own let go ones count.
	teamCancelled := order(quiet, "cancelled", time.Now().Add(-4*time.Hour), nil)
	if _, err := store.Exec(ctx, `UPDATE commerce.orders SET cancel_reason = 'Out of stock' WHERE id = $1::uuid`, teamCancelled); err != nil {
		t.Fatal(err)
	}
	long := time.Now().Add(-31 * 24 * time.Hour)
	order(quiet, "delivered", long.Add(-time.Hour), &long)

	// Switch them on; Batch opening and Back for your size count batches opened from now, the reminder orders from 5
	// hours ago (moved back by hand, as no real order waits that long in a test).
	for _, k := range []string{"batch_opening", "back_in_size", "checkout_left", "win_back"} {
		mustCode(t, "owner switches off "+k, owner.b.post("/v1/campaigns/journeys/"+k+"/switch", map[string]any{"on": false}), 200, "")
		mustCode(t, "owner switches on "+k, owner.b.post("/v1/campaigns/journeys/"+k+"/switch", map[string]any{"on": true}), 200, "")
	}
	e.exec(`UPDATE content.journeys SET on_since = now() - interval '5 hours' WHERE kind = 'checkout_left'`)
	e.exec(`UPDATE content.journeys SET wait_hours = 3 WHERE kind = 'checkout_left'`)
	opened := e.queryStr(`INSERT INTO catalog.batches (product_id, number, pieces, go_ahead, opens_at, closes_at, dispatch_by, state, opened_at)
	  VALUES ($1::uuid, 1, 5, 1, now(), now() + interval '10 days', current_date + 30, 'open', now()) RETURNING id::text`, p.product)
	t.Cleanup(func() { e.exec(`DELETE FROM catalog.batches WHERE id = $1::uuid`, opened) })

	client, err := outbox.NewClient(e.fake.srv.URL, []outbox.Key{{ID: "k1", Key: []byte(testHMACKey)}}, nil, e.clk.Now)
	if err != nil {
		t.Fatal(err)
	}
	before := len(e.fake.messageCalls())
	if err := campaigns.RunJourneys(ctx, e.pool, client.Post); err != nil {
		t.Fatalf("run journeys: %v", err)
	}
	calls := e.fake.messageCalls()[before:]
	// Other development people may be owed emails too; each check looks at the call that holds its person.
	handed := func(code, who string) string {
		t.Helper()
		for _, c := range calls {
			if strings.Contains(c, `"code":"`+code+`"`) && strings.Contains(c, "/messages/email") && strings.Contains(c, who) {
				return c
			}
		}
		t.Errorf("nothing handed for %s: %v", code, calls)
		return ""
	}
	if c := handed("back-in-size", listed); !strings.Contains(c, listed) || strings.Contains(c, batch) || !strings.Contains(c, `"list_kind":"product"`) ||
		!strings.Contains(c, `Test People Hat `+e.run+` is back for you`) || !strings.Contains(c, "/products/test-"+e.run+"-people-hat") {
		t.Errorf("back for your size: %s", c)
	}
	if c := handed("batch-opening", batch); !strings.Contains(c, batch) || strings.Contains(c, listed) || !strings.Contains(c, `"channel":"new_batches"`) {
		t.Errorf("batch opening: %s", c)
	}
	if c := handed("checkout-reminder", cart); !strings.Contains(c, `"people":["`+cart+`"]`) {
		t.Errorf("checkout reminder: %s", c)
	}
	if c := handed("win-back", quiet); !strings.Contains(c, `"people":["`+quiet+`"]`) {
		t.Errorf("win back: %s", c)
	}
	for _, c := range calls {
		if strings.Contains(c, `"code":"checkout-reminder"`) && strings.Contains(c, quiet) {
			t.Errorf("a reminder for an order the team cancelled: %s", c)
		}
	}
	if n := p.count(`SELECT count(*)::int FROM commerce.list_joins WHERE customer_id = $1::uuid AND told_at IS NOT NULL`, listed); n != 1 {
		t.Errorf("the list was not marked told")
	}

	// A second run hands nothing again for the same batch, order or buyer.
	before = len(e.fake.messageCalls())
	if err := campaigns.RunJourneys(ctx, e.pool, client.Post); err != nil {
		t.Fatalf("run again: %v", err)
	}
	for _, c := range e.fake.messageCalls()[before:] {
		if strings.Contains(c, listed) || strings.Contains(c, batch) || strings.Contains(c, cart) || strings.Contains(c, quiet) {
			t.Errorf("handed again: %s", c)
		}
	}

	// Paid after all: the reminder is called off at the store.
	if _, err := store.Exec(ctx, `UPDATE commerce.orders SET status = 'paid', paid_at = now() WHERE id = $1::uuid`, unpaid); err != nil {
		t.Fatal(err)
	}
	before = len(e.fake.messageCalls())
	if err := campaigns.RunJourneys(ctx, e.pool, client.Post); err != nil {
		t.Fatalf("run after paying: %v", err)
	}
	reminder := e.queryStr(`SELECT id::text FROM content.journey_emails WHERE kind = 'checkout_left' AND ref_id = $1::uuid`, unpaid)
	if c := e.fake.messageCalls()[before:]; len(c) != 1 || !strings.Contains(c[0], `"call_off":true`) || !strings.Contains(c[0], reminder) {
		t.Errorf("call off: %v", c)
	}
	if n := p.count(`SELECT count(*)::int FROM content.journey_emails WHERE id = $1::uuid AND called_off_at IS NOT NULL`, reminder); n != 1 {
		t.Errorf("reminder not marked called off")
	}

	// Back for your size switched on after a batch opened does not cover that batch, so Batch opening still reaches the
	// people on its Notify me list: nobody is left with neither.
	late := person("late", false)
	p.join(late, "product", p.product, time.Now())
	e.exec(`UPDATE content.journeys SET on_since = now() + interval '1 minute' WHERE kind = 'back_in_size'`)
	e.exec(`UPDATE catalog.batches SET state = 'closed' WHERE id = $1::uuid`, opened) // one open batch a product
	second := e.queryStr(`INSERT INTO catalog.batches (product_id, number, pieces, go_ahead, opens_at, closes_at, dispatch_by, state, opened_at)
	  VALUES ($1::uuid, 2, 5, 1, now(), now() + interval '10 days', current_date + 30, 'open', now()) RETURNING id::text`, p.product)
	t.Cleanup(func() { e.exec(`DELETE FROM catalog.batches WHERE id = $1::uuid`, second) })
	before = len(e.fake.messageCalls())
	if err := campaigns.RunJourneys(ctx, e.pool, client.Post); err != nil {
		t.Fatalf("run for the second batch: %v", err)
	}
	calls = e.fake.messageCalls()[before:]
	if c := handed("batch-opening", late); !strings.Contains(c, "Batch 02") {
		t.Errorf("batch opening for a batch Back for your size does not cover: %s", c)
	}

	// Audit: every real switch and save, never an address. Switching off one that is off changes nothing, so it is not
	// written: Batch opening off and on, the other three on.
	if n := p.count(`SELECT count(*)::int FROM admin.audit_log WHERE action = 'campaign.journey_switched' AND request_id = ANY($1::text[])`, e.requestsSoFar()); n != 5 {
		t.Errorf("switch audit rows: %d", n)
	}
	if a := p.auditAfter("campaign.journey_saved"); !strings.Contains(a, "is back for you") || strings.Contains(a, "@") {
		t.Errorf("save audit: %s", a)
	}
}
