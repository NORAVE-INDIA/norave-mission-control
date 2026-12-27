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

// TestAlertJourneys (G3): Back in stock tells who waits for a size or a piece once it can be bought, one email a person,
// and marks them told, so asking again is a new wait; someone who joined before it was switched on is told only by stock
// that came in after. A batch's Back for your size reaches who waits for a size too. A saved piece costs less goes to
// savers who said yes to offers, never to who saved it later or bought it. The birthday note goes on the day, once a
// year. A size wait shows on Lists as the piece and its size.
func TestAlertJourneys(t *testing.T) {
	p := newPeopleEnv(t)
	e := p.e
	ctx := context.Background()
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to save pieces and birthdays")
	}
	owner := e.join(auth.RoleOwner)
	start := time.Now().Add(-time.Second)
	saved := e.queryStr(`SELECT json_agg(j)::text FROM content.journeys j`)
	t.Cleanup(func() {
		e.exec(`DELETE FROM content.journey_emails WHERE handed_at >= $1::timestamptz`, start)
		e.exec(`UPDATE content.journeys j SET is_on = s.is_on, on_since = s.on_since FROM json_populate_recordset(NULL::content.journeys, $1::json) s WHERE s.kind = j.kind`, saved)
	})
	only := func(kinds ...string) {
		t.Helper()
		e.exec(`UPDATE content.journeys SET is_on = kind = ANY($1::text[]), on_since = now() - interval '1 hour'`, kinds)
	}
	client, err := outbox.NewClient(e.fake.srv.URL, []outbox.Key{{ID: "k1", Key: []byte(testHMACKey)}}, nil, e.clk.Now)
	if err != nil {
		t.Fatal(err)
	}
	// run answers the emails handed in one tick that hold any of this test's people.
	run := func() []string {
		t.Helper()
		before := len(e.fake.messageCalls())
		if err := campaigns.RunJourneys(ctx, e.pool, client.Post); err != nil {
			t.Fatalf("run journeys: %v", err)
		}
		var mine []string
		for _, c := range e.fake.messageCalls()[before:] {
			for _, id := range p.people {
				if strings.Contains(c, id) {
					mine = append(mine, c)
					break
				}
			}
		}
		return mine
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := store.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	mail := func(name string) string { return "test-" + e.run + "-" + name + "@example.com" }
	told := func(who string) int {
		return p.count(`SELECT count(*)::int FROM commerce.list_joins WHERE customer_id = $1::uuid AND told_at IS NOT NULL`, who)
	}

	size := func(name string) string {
		return e.queryStr(`INSERT INTO catalog.variants (product_id, sku, size, colour, price_paise, mrp_paise, status)
		  VALUES ($1::uuid, $2, $3, 'Tan', 100000, 120000, 'active') RETURNING id::text`, p.product, "TEST-"+strings.ToUpper(e.run)+"-"+name, name)
	}
	m, l := size("M"), size("L")
	e.exec(`UPDATE catalog.products SET status = 'active', sell_state = 'ready' WHERE id = $1::uuid`, p.product)
	t.Cleanup(func() {
		e.exec(`DELETE FROM catalog.stock_movements WHERE variant_id IN ($1::uuid, $2::uuid)`, m, l)
		e.exec(`DELETE FROM catalog.variant_prices WHERE variant_id IN ($1::uuid, $2::uuid)`, m, l)
		e.exec(`DELETE FROM catalog.batches WHERE product_id = $1::uuid`, p.product)
		e.exec(`DELETE FROM catalog.variants WHERE id IN ($1::uuid, $2::uuid)`, m, l)
	})
	stock := func(v string, n int) {
		t.Helper()
		e.exec(`UPDATE catalog.variants SET stock_on_hand = $2 WHERE id = $1::uuid`, v, n)
		if n > 0 {
			e.exec(`INSERT INTO catalog.stock_movements (variant_id, delta, reason, actor) VALUES ($1::uuid, $2, 'restock', 'test')`, v, n)
		}
	}

	// waits: M and L; both: the piece itself and M; phone: M, with only a number; early: M, from before the journey.
	waits, both, phone, early := p.person("", mail("waits"), true), p.person("", mail("both"), true), p.person("+919000000071", "", true), p.person("", mail("early"), true)
	now := time.Now()
	p.join(waits, "variant", m, now.Add(-30*time.Minute))
	p.join(waits, "variant", l, now.Add(-20*time.Minute))
	p.join(both, "product", p.product, now.Add(-10*time.Minute))
	p.join(both, "variant", m, now.Add(-9*time.Minute))
	p.join(phone, "variant", m, now.Add(-8*time.Minute))
	only("back_in_stock")
	if c := run(); len(c) != 0 {
		t.Fatalf("told while sold out: %v", c)
	}

	// The wait shows as the piece and its size on Lists and on the person, and its days open.
	r := owner.b.get("/v1/lists")
	mustCode(t, "lists", r, 200, "")
	if !strings.Contains(string(r.body), `"kind":"variant","id":"`+m+`","name":"Test People Hat `+e.run+`, M, Tan"`) {
		t.Errorf("the size wait on Lists: %s", r.body)
	}
	mustCode(t, "a size's days", owner.b.get("/v1/lists/variant/"+m+"/days"), 200, "")
	mustCode(t, "no such size", owner.b.get("/v1/lists/variant/"+randUUID()+"/days"), 404, "LIST_NOT_FOUND")

	// phone left only a number (G5): Lists and the owner's news count them once M can be bought, not while it is sold out.
	byPhone := func() (bool, bool) {
		t.Helper()
		lists := string(owner.b.get("/v1/lists").body)
		_, row, _ := strings.Cut(lists, `"id":"`+m+`"`)
		row, _, _ = strings.Cut(row, "}")
		return strings.Contains(row, `"by_phone":1`), strings.Contains(string(owner.b.get("/v1/news").body), `"variant:`+m+`"`) &&
			strings.Contains(string(owner.b.get("/v1/news").body), "waiting_by_phone")
	}
	if list, news := byPhone(); list || news {
		t.Errorf("by phone while sold out: list %v, news %v", list, news)
	}

	// M is there again: one email to the size's list, none for the piece's list (both already had it), nobody by phone.
	stock(m, 2)
	calls := run()
	if len(calls) != 1 || !strings.Contains(calls[0], `"list_kind":"variant","list_id":"`+m+`"`) || !strings.Contains(calls[0], waits) || !strings.Contains(calls[0], both) ||
		strings.Contains(calls[0], phone) || !strings.Contains(calls[0], "Test People Hat "+e.run+" in Tan, size M is here") || !strings.Contains(calls[0], "/products/test-"+e.run+"-people-hat") {
		t.Errorf("back in stock: %v", calls)
	}
	if told(waits) != 1 || told(both) != 2 || told(phone) != 0 {
		t.Errorf("told: waits %d, both %d, phone %d", told(waits), told(both), told(phone))
	}
	if c := run(); len(c) != 0 {
		t.Errorf("told again: %v", c)
	}
	if list, news := byPhone(); !list || !news {
		t.Errorf("by phone in stock: list %v, news %v", list, news)
	}
	// Asked again after being told: a new wait, so a new email with an id of its own.
	first := e.queryStr(`SELECT id::text FROM content.journey_emails WHERE kind = 'back_in_stock' AND handed_at >= $1::timestamptz ORDER BY handed_at DESC LIMIT 1`, start)
	exec(`UPDATE commerce.list_joins SET told_at = NULL, joined_at = now() WHERE customer_id = $1::uuid AND list_id = $2::uuid`, waits, m)
	if c := run(); len(c) != 1 || !strings.Contains(c[0], waits) || strings.Contains(c[0], first) {
		t.Errorf("asked again: %v", c)
	}
	// Someone from before the journey was switched on: not for stock already there, only for stock that comes after.
	p.join(early, "variant", m, now.Add(-3*time.Hour))
	e.exec(`UPDATE catalog.stock_movements SET created_at = now() - interval '2 hours' WHERE variant_id = $1::uuid`, m)
	if c := run(); len(c) != 0 {
		t.Errorf("an old wait told by old stock: %v", c)
	}
	stock(m, 3)
	if c := run(); len(c) != 1 || !strings.Contains(c[0], early) {
		t.Errorf("an old wait told by new stock: %v", c)
	}

	// A batch opens: whoever waits for a size hears of it, once, and Batch opening leaves them out.
	e.exec(`UPDATE catalog.products SET sell_state = 'preorder' WHERE id = $1::uuid`, p.product)
	exec(`UPDATE commerce.customers SET signup_page = 'home', contact_ok_at = now() WHERE id = $1::uuid`, waits)
	only("batch_opening", "back_in_size")
	e.exec(`INSERT INTO catalog.batches (product_id, number, pieces, go_ahead, opens_at, closes_at, dispatch_by, state, opened_at)
	  VALUES ($1::uuid, 1, 5, 1, now(), now() + interval '10 days', current_date + 30, 'open', now())`, p.product)
	size1 := 0
	for _, c := range run() {
		if strings.Contains(c, waits) {
			size1++
			if !strings.Contains(c, `"list_id":"`+l+`"`) || !strings.Contains(c, `"code":"back-in-size"`) {
				t.Errorf("a batch to a size's list: %s", c)
			}
		}
	}
	if size1 != 1 || told(waits) != 2 {
		t.Errorf("a batch reached the size's list %d times, told %d", size1, told(waits))
	}

	// The price came down yesterday: only the saver who said yes to offers and saved it before.
	saver, later, noOffers := p.person("", mail("saver"), false), p.person("", mail("later"), false), p.person("", mail("quiet"), false)
	exec(`UPDATE commerce.customers SET offers_ok = true, offers_ok_at = now() WHERE id IN ($1::uuid, $2::uuid)`, saver, later)
	exec(`INSERT INTO commerce.saved_pieces (customer_id, product_id, saved_at) VALUES ($1::uuid, $4::uuid, now() - interval '9 days'), ($2::uuid, $4::uuid, now()), ($3::uuid, $4::uuid, now() - interval '9 days')`,
		saver, later, noOffers, p.product)
	price := func(paise, ago string) {
		t.Helper()
		for _, v := range []string{m, l} {
			e.exec(`INSERT INTO catalog.variant_prices (variant_id, kind, price_paise, mrp_paise, starts_at) VALUES ($1::uuid, 'regular', $2::bigint, 120000, now() - $3::interval)`, v, paise, ago)
		}
	}
	price("90000", "20 days")
	price("95000", "40 minutes")
	only("saved_less")
	if c := run(); len(c) != 0 {
		t.Errorf("a price that went up: %v", c)
	}
	price("80000", "30 minutes")
	calls = run()
	if len(calls) != 1 || !strings.Contains(calls[0], `"people":["`+saver+`"]`) || !strings.Contains(calls[0], "Test People Hat "+e.run+" costs less now") || strings.Contains(calls[0], "₹") {
		t.Errorf("a saved piece costs less: %v", calls)
	}
	price("70000", "1 minute")
	if c := run(); len(c) != 0 {
		t.Errorf("twice in a week: %v", c)
	}

	// The birthday note: today's, once; not tomorrow's.
	today := time.Now().In(istZone)
	exec(`INSERT INTO commerce.customer_profiles (customer_id, birth_day, birth_month) VALUES ($1::uuid, $3, $4), ($2::uuid, $5, $6)`,
		saver, later, today.Day(), int(today.Month()), today.AddDate(0, 0, 1).Day(), int(today.AddDate(0, 0, 1).Month()))
	only("birthday")
	calls = run()
	if len(calls) != 1 || !strings.Contains(calls[0], saver) || !strings.Contains(calls[0], `"channel":"birthday"`) {
		t.Errorf("birthday: %v", calls)
	}
	if c := run(); len(c) != 0 {
		t.Errorf("a second note: %v", c)
	}

	// Welcome (G5): an account made over an hour ago by someone who said yes to offers, once; not one made just now, nor
	// one whose person said no.
	exec(`UPDATE commerce.customers SET signed_up_at = now() - interval '70 minutes', offers_ok = (id = $1::uuid) WHERE id IN ($1::uuid, $2::uuid)`, saver, later)
	e.exec(`UPDATE content.journeys SET is_on = kind = 'welcome', on_since = now() - interval '2 hours'`)
	calls = run()
	if len(calls) != 1 || !strings.Contains(calls[0], `"people":["`+saver+`"]`) || !strings.Contains(calls[0], `"channel":"offers"`) {
		t.Errorf("welcome: %v", calls)
	}
	exec(`UPDATE commerce.customers SET signed_up_at = now(), offers_ok = true WHERE id = $1::uuid`, later)
	if c := run(); len(c) != 0 {
		t.Errorf("a second welcome, or one too soon: %v", c)
	}

	// phone still waits for M, which the open batch lets people reserve: told, it leaves Lists' count and the news.
	if list, news := byPhone(); !list || !news {
		t.Errorf("by phone with a batch open: list %v, news %v", list, news)
	}
	exec(`UPDATE commerce.list_joins SET told_at = now() WHERE customer_id = $1::uuid`, phone)
	if list, news := byPhone(); list || news {
		t.Errorf("by phone once told: list %v, news %v", list, news)
	}
}
