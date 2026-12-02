package app_test

import (
	"context"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// account signs a test shopper up with Google the way the store does (its own guarded function, through the store's
// role), with one device, and returns the person's id. The email is test-...@example.invalid.
func (p *peopleEnv) account(tag string) string {
	p.e.t.Helper()
	token := make([]byte, 32)
	_, _ = rand.Read(token)
	var id string
	err := p.store.QueryRow(context.Background(),
		`SELECT customer_id::text FROM commerce.sign_in_google($1::text, $2::text, $3::text, $4::text, $5::bytea, NULL, $6::text, NULL)`,
		"test-sub-"+p.e.run+"-"+tag, "test-"+p.e.run+"-"+tag+"@example.invalid", "Test Shopper "+tag+" "+p.e.run,
		"https://lh3.googleusercontent.com/a/test-"+tag, token, "iPhone, Safari").Scan(&id)
	if err != nil {
		p.e.t.Fatalf("sign a test shopper up: %v", err)
	}
	p.people = append(p.people, id)
	return id
}

// accountBag gives the account a bag with two pieces of a variant that is not on the store (so no price).
func (p *peopleEnv) accountBag(person string) {
	p.e.t.Helper()
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	var bag string
	if err := p.store.QueryRow(context.Background(),
		`INSERT INTO commerce.bags (key_hash, customer_id, expires_at) VALUES ($1::bytea, $2::uuid, now() + interval '30 days') RETURNING id::text`,
		key, person).Scan(&bag); err != nil {
		p.e.t.Fatalf("seed a bag: %v", err)
	}
	if _, err := p.store.Exec(context.Background(),
		`INSERT INTO commerce.bag_lines (bag_id, variant_id, quantity, price_paise_added) VALUES ($1::uuid, $2::uuid, 2, 149900)`,
		bag, randUUID()); err != nil {
		p.e.t.Fatalf("seed a bag line: %v", err)
	}
}

// signInAgain tries the store's Google sign in for an account already made, and returns the error it raised ("" when
// it worked).
func (p *peopleEnv) signInAgain(tag string) string {
	token := make([]byte, 32)
	_, _ = rand.Read(token)
	_, err := p.store.Exec(context.Background(),
		`SELECT * FROM commerce.sign_in_google($1::text, $2::text, '', '', $3::bytea, NULL, 'Mac, Chrome', NULL)`,
		"test-sub-"+p.e.run+"-"+tag, "test-"+p.e.run+"-"+tag+"@example.invalid", token)
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestPeopleAccountsHTTP(t *testing.T) {
	p := newPeopleEnv(t)
	e := p.e
	owner, admin, ops := e.join(auth.RoleOwner), e.join(auth.RoleAdmin), e.join(auth.RoleOperations)
	editor, viewer := e.join(auth.RoleEditor), e.join(auth.RoleViewer)
	e.stepUp(owner, owner.b)

	acct := p.account("acct")
	p.accountBag(acct)
	listed := p.account("listed")
	p.join(listed, "product", p.product, time.Now())
	notify := p.person("+919000000011", "test-"+e.run+"-notify@example.invalid", true)
	p.join(notify, "product", p.product, time.Now())
	name := "Test Shopper acct " + e.run

	find := func(r *resp, id string) map[string]any {
		for _, it := range r.arr("people") {
			if m := it.(map[string]any); m["id"] == id {
				return m
			}
		}
		return nil
	}

	t.Run("the list shows accounts", func(t *testing.T) {
		everyone := owner.b.get("/v1/people?size=100&q=" + urlEscape("test-"+e.run))
		mustCode(t, "everyone", everyone, 200, "")
		row := find(everyone, acct)
		if row == nil {
			t.Fatalf("an account on no list must still show: %s", everyone.body)
		}
		a, _ := row["account"].(map[string]any)
		if row["name"] != name || a == nil || a["google"] != true || a["blocked"] != false || a["signed_up_at"] == nil {
			t.Errorf("account row: %v", row)
		}
		if n := find(everyone, notify); n == nil || n["account"] != nil {
			t.Errorf("a Notify me person has no account: %v", n)
		}
		with := owner.b.get("/v1/people?size=100&account=yes&q=" + urlEscape("test-"+e.run))
		if find(with, acct) == nil || find(with, listed) == nil || find(with, notify) != nil {
			t.Errorf("with an account: %s", with.body)
		}
		only := owner.b.get("/v1/people?size=100&account=no&q=" + urlEscape("test-"+e.run))
		if find(only, notify) == nil || find(only, acct) != nil || find(only, listed) != nil {
			t.Errorf("Notify me only: %s", only.body)
		}
		// A list filter looks at list joins only: the account on no list is not on it.
		onList := owner.b.get("/v1/people?size=100&list=product:" + p.product)
		if find(onList, listed) == nil || find(onList, acct) != nil {
			t.Errorf("the list filter: %s", onList.body)
		}
		if byName := owner.b.get("/v1/people?q=" + urlEscape("shopper acct "+e.run)); byName.num("total") != 1 || find(byName, acct) == nil {
			t.Errorf("search by name: %s", byName.body)
		}
		// A day range takes a sign up in those days, so an account made today on no list is in "today".
		today := time.Now().In(istZone).Format("2006-01-02")
		if days := owner.b.get("/v1/people?size=100&account=yes&from=" + today + "&to=" + today + "&q=" + urlEscape("test-"+e.run)); find(days, acct) == nil {
			t.Errorf("an account made today must be in today's range: %s", days.body)
		}
		if old := owner.b.get("/v1/people?size=100&account=yes&from=2026-01-01&to=2026-01-02&q=" + urlEscape("test-"+e.run)); find(old, acct) != nil {
			t.Errorf("an account made today is not in an old range: %s", old.body)
		}
		mustCode(t, "bad account filter", owner.b.get("/v1/people?account=maybe"), 400, "VALIDATION")
	})

	t.Run("the sheet shows the account", func(t *testing.T) {
		for _, pr := range []*person{owner, ops} {
			r := pr.b.get("/v1/people/" + acct)
			mustCode(t, "sheet", r, 200, "")
			devices := r.arr("account", "devices")
			if r.str("person", "name") != name || r.str("account", "last_method") != "google" || len(devices) != 1 ||
				devices[0].(map[string]any)["name"] != "iPhone, Safari" || r.num("account", "bag", "pieces") != 2 ||
				r.str("account", "photo_url") != "https://lh3.googleusercontent.com/a/test-acct" {
				t.Errorf("account part: %s", r.body)
			}
			if strings.Contains(string(r.body), "test-sub-") || strings.Contains(string(r.body), "token") {
				t.Errorf("the sheet must never carry Google's account number or a token: %s", r.body)
			}
		}
		if r := owner.b.get("/v1/people/" + notify); r.code != 200 || r.json["account"] != nil {
			t.Errorf("no account part for a Notify me person: %s", r.body)
		}
	})

	t.Run("the accounts card", func(t *testing.T) {
		for _, pr := range []*person{owner, admin, ops} {
			r := pr.b.get("/v1/people/accounts")
			if r.code != 200 || r.num("total") < 2 || r.num("today") < 2 {
				t.Errorf("accounts: %d %s", r.code, r.body)
			}
		}
		for _, pr := range []*person{editor, viewer} {
			mustCode(t, "accounts, refused", pr.b.get("/v1/people/accounts"), 403, "FORBIDDEN")
		}
	})

	t.Run("operations and limited roles are refused the actions", func(t *testing.T) {
		for _, pr := range []*person{ops, editor, viewer} {
			for _, action := range []string{"sign-out", "block", "unblock"} {
				if r := pr.b.post("/v1/people/"+acct+"/"+action, nil); r.code != 403 || r.errCode() != "FORBIDDEN" {
					t.Errorf("%s: %d %s", action, r.code, r.body)
				}
			}
		}
		if n := p.count(`SELECT count(*) FROM commerce.shopper_sessions WHERE customer_id = $1::uuid`, acct); n != 1 {
			t.Errorf("a refused action must change nothing: %d sessions", n)
		}
	})

	t.Run("sign out everywhere", func(t *testing.T) {
		r := admin.b.post("/v1/people/"+acct+"/sign-out", nil)
		mustCode(t, "sign out", r, 200, "")
		if r.num("devices") != 1 || p.count(`SELECT count(*) FROM commerce.shopper_sessions WHERE customer_id = $1::uuid`, acct) != 0 {
			t.Errorf("sign out: %s", r.body)
		}
		if n := p.count(`SELECT count(*) FROM commerce.bags WHERE customer_id = $1::uuid`, acct); n != 1 {
			t.Errorf("the bag stays with the account: %d", n)
		}
		if after := p.auditAfter("people.signed_out"); !strings.Contains(after, `"devices": 1`) || strings.Contains(after, "@") {
			t.Errorf("audit row: %s", after)
		}
		mustCode(t, "no account", owner.b.post("/v1/people/"+notify+"/sign-out", nil), 409, "NO_ACCOUNT")
		mustCode(t, "no such person", owner.b.post("/v1/people/"+randUUID()+"/sign-out", nil), 404, "PERSON_NOT_FOUND")
	})

	t.Run("block and unblock", func(t *testing.T) {
		if code := p.signInAgain("acct"); code != "" {
			t.Fatalf("signing in before the block: %s", code)
		}
		if r := owner.b.post("/v1/people/"+acct+"/block", nil); r.code != 204 {
			t.Fatalf("block: %d %s", r.code, r.body)
		}
		if n := p.count(`SELECT count(*) FROM commerce.shopper_sessions WHERE customer_id = $1::uuid`, acct); n != 0 {
			t.Errorf("a block signs them out everywhere: %d", n)
		}
		if code := p.signInAgain("acct"); !strings.Contains(code, "SIGN_IN_BLOCKED") {
			t.Errorf("a blocked shopper must be refused at sign in, got %q", code)
		}
		mustCode(t, "blocked twice", owner.b.post("/v1/people/"+acct+"/block", nil), 409, "ALREADY_BLOCKED")
		if row := find(owner.b.get("/v1/people?size=100&account=yes&q="+urlEscape("test-"+e.run)), acct); row == nil || row["account"].(map[string]any)["blocked"] != true {
			t.Errorf("the list shows the block: %v", row)
		}
		if got := owner.b.get("/v1/people/" + acct); got.str("account", "blocked_at") == "" {
			t.Errorf("the sheet shows the block: %s", got.body)
		}
		if r := admin.b.post("/v1/people/"+acct+"/unblock", nil); r.code != 204 {
			t.Fatalf("unblock: %d %s", r.code, r.body)
		}
		mustCode(t, "unblocked twice", owner.b.post("/v1/people/"+acct+"/unblock", nil), 409, "NOT_BLOCKED")
		if code := p.signInAgain("acct"); code != "" {
			t.Errorf("signing in after the unblock: %s", code)
		}
		if n := p.count(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1::text AND action IN ('people.sign_in_blocked', 'people.sign_in_unblocked')`, acct); n != 2 {
			t.Errorf("one audit row each for block and unblock, got %d", n)
		}
	})

	t.Run("the sheet shows the bag's pieces and the activity", func(t *testing.T) {
		r := owner.b.get("/v1/people/" + acct)
		lines := r.arr("account", "bag", "lines")
		if len(lines) != 1 || lines[0].(map[string]any)["name"] != "A piece no longer on the store" || lines[0].(map[string]any)["quantity"] != float64(2) || lines[0].(map[string]any)["price_paise"] != nil {
			t.Errorf("bag lines: %s", r.body)
		}
		if r.num("activity", "visits") != 0 || r.json["activity"].(map[string]any)["last_seen_at"] != nil || len(r.arr("activity", "products")) != 0 {
			t.Errorf("no visits yet: %s", r.body)
		}
		// A visit the shopper signed in on, where they opened the test product twice and saw 3 pages.
		ctx := context.Background()
		var visit string
		if err := p.store.QueryRow(ctx, `INSERT INTO analytics.visits (day_id, started_at, last_at, landing_path, last_path, source, device, pages)
			VALUES ($1::text, now() - interval '1 hour', now() - interval '50 minutes', '/', '/', 'instagram', 'phone', 3) RETURNING id::text`,
			"test-"+e.run+"-acct-visit").Scan(&visit); err != nil {
			t.Fatalf("seed a visit: %v", err)
		}
		t.Cleanup(func() {
			_, _ = p.store.Exec(ctx, `DELETE FROM analytics.events WHERE visit_id = $1::uuid`, visit)
			_, _ = p.store.Exec(ctx, `DELETE FROM analytics.visits WHERE id = $1::uuid`, visit)
		})
		slug := e.queryStr(`SELECT slug FROM catalog.products WHERE id = $1::uuid`, p.product)
		for i := 0; i < 2; i++ {
			if _, err := p.store.Exec(ctx, `INSERT INTO analytics.events (visit_id, name, path, props) VALUES ($1::uuid, 'product_view', '/products/' || $2::text, jsonb_build_object('slug', $2::text))`, visit, slug); err != nil {
				t.Fatalf("seed a product view: %v", err)
			}
		}
		token := make([]byte, 32)
		_, _ = rand.Read(token)
		if _, err := p.store.Exec(ctx, `SELECT * FROM commerce.sign_in_google($1::text, $2::text, '', '', $3::bytea, NULL, 'Mac, Chrome', $4::uuid)`,
			"test-sub-"+e.run+"-acct", "test-"+e.run+"-acct@example.invalid", token, visit); err != nil {
			t.Fatalf("sign in on the visit: %v", err)
		}
		r = ops.b.get("/v1/people/" + acct)
		products := r.arr("activity", "products")
		if r.num("activity", "visits") != 1 || r.num("activity", "pages") != 3 || r.str("activity", "last_seen_at") == "" || len(products) != 1 ||
			products[0].(map[string]any)["name"] != "Test People Hat "+e.run || products[0].(map[string]any)["visits"] != float64(1) {
			t.Errorf("activity: %s", r.body)
		}
		if len(r.arr("visits")) != 1 {
			t.Errorf("the visit signed in on is in the visit list: %s", r.body)
		}
		if v := owner.b.get("/v1/people/of-visit/" + visit); v.str("person_id") != acct {
			t.Errorf("Visitors links the visit to the person: %s", v.body)
		}
	})

	t.Run("remove ends the sessions and the bag", func(t *testing.T) {
		if r := owner.b.del("/v1/people/" + acct); r.code != 204 {
			t.Fatalf("remove: %d %s", r.code, r.body)
		}
		for table, sql := range map[string]string{
			"sessions":   `SELECT count(*) FROM commerce.shopper_sessions WHERE customer_id = $1::uuid`,
			"bag":        `SELECT count(*) FROM commerce.bags WHERE customer_id = $1::uuid`,
			"Google":     `SELECT count(*) FROM commerce.customer_identities WHERE customer_id = $1::uuid`,
			"sign ins":   `SELECT count(*) FROM commerce.sign_ins WHERE customer_id = $1::uuid`,
			"the person": `SELECT count(*) FROM commerce.customers WHERE id = $1::uuid`,
		} {
			if n := p.count(sql, acct); n != 0 {
				t.Errorf("%s must go with the person: %d", table, n)
			}
		}
	})
}

// S9a-4e: a person's orders. A test order on their account is listed and marked, never counted or spent; operations
// see the orders without amounts. Its own test, on an account only, so it needs none of the fixed test phone numbers.
func TestPersonOrdersHTTP(t *testing.T) {
	p := newPeopleEnv(t)
	e := p.e
	owner, ops := e.join(auth.RoleOwner), e.join(auth.RoleOperations)
	acct := p.account("orders")
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make an order")
	}
	var number string
	if err := store.QueryRow(context.Background(), `INSERT INTO commerce.orders (customer_id, email, status, subtotal_paise, total_paise, is_test, paid_at,
	    pay_engine, pay_mode, ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
	  VALUES ($1::uuid, $2, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
	  RETURNING number`, acct, e.prefix+randHex(4)+"@example.invalid").Scan(&number); err != nil {
		t.Fatalf("make a paid test order: %v", err)
	}
	r := owner.b.get("/v1/people/" + acct)
	recent := r.arr("orders", "recent")
	if r.num("orders", "count") != 0 || r.num("orders", "spent_paise") != 0 || len(recent) != 1 {
		t.Fatalf("owner: %s", r.body)
	}
	first := recent[0].(map[string]any)
	if first["number"] != number || first["test"] != true || first["total_paise"] != float64(149900) {
		t.Errorf("the order line: %v", first)
	}
	o := ops.b.get("/v1/people/" + acct)
	if o.json["orders"].(map[string]any)["spent_paise"] != nil || o.arr("orders", "recent")[0].(map[string]any)["total_paise"] != nil {
		t.Errorf("operations must not see amounts: %s", o.body)
	}
}
