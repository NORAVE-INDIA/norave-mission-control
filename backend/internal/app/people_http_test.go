package app_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// peopleEnv seeds people and lists the way the store does (through the store's own role, because Mission Control
// may not insert into commerce) and removes them at the end. Every number is +91900000000x and every email
// test-...@example.invalid.
type peopleEnv struct {
	e       *env
	store   *pgx.Conn
	product string
	coll    string
	people  []string
}

func newPeopleEnv(t *testing.T) *peopleEnv {
	t.Helper()
	e := newEnv(t)
	url := os.Getenv("PEER_DATABASE_URL")
	if url == "" {
		t.Fatal("PEER_DATABASE_URL is empty")
	}
	conn, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect as the store role: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	p := &peopleEnv{e: e, store: conn}
	p.product = e.queryStr(`INSERT INTO catalog.products (slug, name) VALUES ($1::text, $2::text) RETURNING id::text`, "test-"+e.run+"-people-hat", "Test People Hat "+e.run)
	p.coll = e.queryStr(`INSERT INTO catalog.collections (slug, name, position) VALUES ($1::text, $2::text, 9999) RETURNING id::text`, "test-"+e.run+"-people-coll", "Test People Collection "+e.run)
	t.Cleanup(func() {
		// Removing the people through Mission Control's own right also proves the cascade.
		_, _ = e.pg.Exec(context.Background(), `DELETE FROM commerce.customers WHERE id = ANY($1::uuid[])`, p.people)
		e.exec(`DELETE FROM catalog.collections WHERE id = $1::uuid`, p.coll)
		e.exec(`DELETE FROM catalog.products WHERE id = $1::uuid`, p.product)
	})
	return p
}

// person adds a customer. phone or email may be empty.
func (p *peopleEnv) person(phone, email string, ok bool) string {
	p.e.t.Helper()
	var id string
	err := p.store.QueryRow(context.Background(),
		`INSERT INTO commerce.customers (phone, email, contact_ok) VALUES (NULLIF($1::text, ''), NULLIF($2::text, '')::citext, $3::boolean) RETURNING id::text`,
		phone, email, ok).Scan(&id)
	if err != nil {
		p.e.t.Fatalf("seed a person: %v", err)
	}
	p.people = append(p.people, id)
	return id
}

func (p *peopleEnv) join(person, kind, list string, at time.Time) {
	p.e.t.Helper()
	if _, err := p.store.Exec(context.Background(),
		`INSERT INTO commerce.list_joins (customer_id, list_kind, list_id, joined_at) VALUES ($1::uuid, $2::text, $3::uuid, $4::timestamptz)`,
		person, kind, list, at); err != nil {
		p.e.t.Fatalf("seed a join: %v", err)
	}
}

// count runs a count as Mission Control's own role, which can read the store's tables.
func (p *peopleEnv) count(sql string, args ...any) int {
	p.e.t.Helper()
	var n int
	if err := p.e.pg.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		p.e.t.Fatalf("count: %v", err)
	}
	return n
}

func (p *peopleEnv) auditAfter(action string) string {
	p.e.t.Helper()
	return p.e.queryStr(`SELECT COALESCE(string_agg(after::text, ' '), '') FROM admin.audit_log WHERE action = $1::text AND request_id = ANY($2::text[])`,
		action, p.e.requestsSoFar())
}

var istZone = time.FixedZone("IST", 5*3600+30*60)

func urlEscape(s string) string { return url.QueryEscape(s) }

func randUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// requestsSoFar is every request id this run has sent.
func (e *env) requestsSoFar() []string {
	e.reqMu.Lock()
	defer e.reqMu.Unlock()
	return append([]string{}, e.requestIDs...)
}

func TestPeopleHTTP(t *testing.T) {
	p := newPeopleEnv(t)
	e := p.e
	owner, admin, ops := e.join(auth.RoleOwner), e.join(auth.RoleAdmin), e.join(auth.RoleOperations)
	editor, finance, viewer := e.join(auth.RoleEditor), e.join(auth.RoleFinance), e.join(auth.RoleViewer)
	e.stepUp(owner, owner.b)

	now := time.Now()
	a := p.person("+919000000001", "test-"+e.run+"-a@example.invalid", true)
	b := p.person("+919000000002", "", false)
	c := p.person("", "test-"+e.run+"-c@example.invalid", true)
	p.join(a, "product", p.product, now.Add(-2*time.Hour))
	p.join(b, "product", p.product, now.Add(-26*time.Hour))
	p.join(c, "product", p.product, now.Add(-30*24*time.Hour))
	p.join(a, "collection", p.coll, now.Add(-time.Hour))
	list := "product:" + p.product

	t.Run("roles", func(t *testing.T) {
		for role, pr := range map[string]*person{"owner": owner, "admin": admin, "operations": ops} {
			for _, path := range []string{"/v1/people", "/v1/lists", "/v1/people/" + a, "/v1/lists/product/" + p.product + "/days"} {
				if r := pr.b.get(path); r.code != 200 {
					t.Errorf("%s %s: %d %s", role, path, r.code, r.body)
				}
			}
		}
		for role, pr := range map[string]*person{"editor": editor, "finance": finance, "viewer": viewer} {
			if r := pr.b.get("/v1/people"); r.code != 403 || r.errCode() != "FORBIDDEN" {
				t.Errorf("%s people: %d %s", role, r.code, r.body)
			}
			if r := pr.b.get("/v1/lists"); r.code != 403 {
				t.Errorf("%s lists: %d", role, r.code)
			}
		}
		// Operations look but never download, mark as told or remove, and are refused before any code is asked.
		e.stepUp(ops, ops.b)
		for _, c := range []struct{ method, path string }{
			{"GET", "/v1/lists/product/" + p.product + "/export"}, {"POST", "/v1/lists/product/" + p.product + "/told"}, {"DELETE", "/v1/people/" + b},
		} {
			if r := ops.b.call(c.method, c.path, nil); r.code != 403 || r.errCode() != "FORBIDDEN" {
				t.Errorf("operations %s %s: %d %s", c.method, c.path, r.code, r.body)
			}
		}
		if r := e.newBrowser().get("/v1/people"); r.code != 401 {
			t.Errorf("signed out: %d", r.code)
		}
	})

	t.Run("the lists", func(t *testing.T) {
		r := owner.b.get("/v1/lists")
		mustCode(t, "lists", r, 200, "")
		var found map[string]any
		for _, it := range r.arr("lists") {
			if m := it.(map[string]any); m["id"] == p.product {
				found = m
			}
		}
		if found == nil {
			t.Fatalf("the product list is missing: %s", r.body)
		}
		if found["name"] != "Test People Hat "+e.run || found["kind"] != "product" || found["people"] != float64(3) || found["agreed"] != float64(2) ||
			found["untold"] != float64(3) || found["today"] != float64(1) || found["week"] != float64(2) || found["last_told_at"] != nil {
			t.Errorf("list row: %v", found)
		}
		d := owner.b.get("/v1/lists/product/" + p.product + "/days?from=" + now.Add(-48*time.Hour).In(istZone).Format("2006-01-02") + "&to=" + now.In(istZone).Format("2006-01-02"))
		mustCode(t, "days", d, 200, "")
		if len(d.arr("days")) != 3 || d.num("total") != 2 {
			t.Errorf("days: %s", d.body)
		}
		mustCode(t, "too many days", owner.b.get("/v1/lists/product/"+p.product+"/days?from=2026-01-01&to=2026-11-01"), 400, "VALIDATION")
		mustCode(t, "no such list", owner.b.get("/v1/lists/product/"+randHex(4)+"/days"), 404, "LIST_NOT_FOUND")
		mustCode(t, "bad kind", owner.b.get("/v1/lists/shoe/"+p.product+"/days"), 404, "LIST_NOT_FOUND")
	})

	t.Run("the people", func(t *testing.T) {
		r := owner.b.get("/v1/people?list=" + list)
		mustCode(t, "people", r, 200, "")
		if r.num("total") != 3 || len(r.arr("people")) != 3 {
			t.Fatalf("people: %s", r.body)
		}
		// Newest first: the person added last is first, and the one with two lists is the third.
		if first := r.arr("people")[0].(map[string]any); first["id"] != c || first["phone"] != "" || first["email"] != "t•••@example.invalid" {
			t.Errorf("newest person: %v", first)
		}
		if third := r.arr("people")[2].(map[string]any); third["id"] != a || third["phone"] != "+91 90••• ••001" || third["email"] != "t•••@example.invalid" || third["contact_ok"] != true || len(third["lists"].([]any)) != 2 {
			t.Errorf("person with two lists: %v", third)
		}
		for q, want := range map[string]float64{"9000000002": 1, "90000 00001": 1, "+91 90000 00002": 1, "test-" + e.run + "-c@": 1, "TEST-" + e.run: 2, "nobody-here": 0} {
			if got := owner.b.get("/v1/people?q=" + urlEscape(q)); got.code != 200 || got.num("total") != want {
				t.Errorf("search %q: %d %s", q, got.code, got.body)
			}
		}
		// The list never carries a full contact, for any role; the single person view does.
		for _, pr := range []*person{owner, admin, ops} {
			if body := string(pr.b.get("/v1/people?list=" + list).body); strings.Contains(body, "9000000001") || strings.Contains(body, "90000 00001") || strings.Contains(body, "@example.invalid") && !strings.Contains(body, "•••@example.invalid") {
				t.Errorf("the list must hold masked contacts only: %s", body)
			}
		}
		if got := owner.b.get("/v1/people?list=collection:" + p.coll); got.num("total") != 1 {
			t.Errorf("collection list: %s", got.body)
		}
		if got := owner.b.get("/v1/people?list=" + list + "&from=" + now.In(istZone).Format("2006-01-02") + "&to=" + now.In(istZone).Format("2006-01-02")); got.num("total") != 1 {
			t.Errorf("today only: %s", got.body)
		}
		mustCode(t, "bad list", owner.b.get("/v1/people?list=nope"), 400, "VALIDATION")
		mustCode(t, "bad size", owner.b.get("/v1/people?size=7"), 400, "VALIDATION")
		one := owner.b.get("/v1/people/" + a)
		mustCode(t, "one person", one, 200, "")
		if len(one.arr("person", "lists")) != 2 || one.str("person", "phone") != "+91 90000 00001" || one.str("person", "email") != "test-"+e.run+"-a@example.invalid" || one.arr("visits") == nil {
			t.Errorf("person: %s", one.body)
		}
		// Opening the same person again soon (a refresh) is covered by that row, not a new one.
		mustCode(t, "the same person again", owner.b.get("/v1/people/"+a), 200, "")
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'people.revealed' AND entity_id = $1 AND actor_id = $2::uuid`, a, owner.id); n != 1 {
			t.Errorf("opening a person in full twice in a few minutes should write one audit row, got %d", n)
		}
		// Operations may look but not manage: the contact stays partly hidden and nothing is recorded.
		seen := ops.b.get("/v1/people/" + a)
		if seen.code != 200 || seen.str("person", "phone") == "+91 90000 00001" || !strings.Contains(seen.str("person", "phone"), "•") || seen.str("person", "email") == "test-"+e.run+"-a@example.invalid" {
			t.Errorf("operations should see the contact hidden: %s", seen.body)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'people.revealed' AND entity_id = $1 AND actor_id = $2::uuid`, a, ops.id); n != 0 {
			t.Errorf("a hidden view should not be recorded as an opening, got %d", n)
		}
		mustCode(t, "no such person", owner.b.get("/v1/people/"+randUUID()), 404, "PERSON_NOT_FOUND")
		mustCode(t, "not an id", owner.b.get("/v1/people/x"), 404, "PERSON_NOT_FOUND")
		if v := owner.b.get("/v1/people/of-visit/" + randUUID()); v.code != 200 || v.json["person_id"] != nil {
			t.Errorf("of visit: %d %s", v.code, v.body)
		}
	})

	t.Run("the download", func(t *testing.T) {
		fresh := e.join(auth.RoleOwner)
		mustCode(t, "without a fresh code", fresh.b.get("/v1/lists/product/"+p.product+"/export"), 403, "STEP_UP_REQUIRED")
		r := owner.b.get("/v1/lists/product/" + p.product + "/export")
		mustCode(t, "download", r, 200, "")
		if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") || !strings.Contains(r.header.Get("Content-Disposition"), "attachment") {
			t.Errorf("headers: %s %s", ct, r.header.Get("Content-Disposition"))
		}
		if !strings.Contains(string(r.body), "+91 90000 00001") || !strings.Contains(string(r.body), "-c@example.invalid") || strings.Contains(string(r.body), "90000 00002") {
			t.Errorf("the download must hold only people who agreed:\n%s", r.body)
		}
		md := owner.b.get("/v1/lists/product/" + p.product + "/export?format=md")
		if md.code != 200 || !strings.Contains(string(md.body), "+91 90000 00001") || strings.Contains(string(md.body), "90000 00002") {
			t.Errorf("the list as Markdown holds the same people: %d %.300s", md.code, md.body)
		}
		if pdf := owner.b.get("/v1/lists/product/" + p.product + "/export?format=pdf"); pdf.code != 200 || !strings.HasPrefix(string(pdf.body), "%PDF") {
			t.Errorf("the list as a PDF: %d", pdf.code)
		}
		after := p.auditAfter("people.list_exported")
		if !strings.Contains(after, "Test People Hat") || !strings.Contains(after, `"people": 2`) || strings.Contains(after, "9000000") || strings.Contains(after, "@") {
			t.Errorf("audit row: %s", after)
		}
	})

	t.Run("mark as told", func(t *testing.T) {
		r := owner.b.post("/v1/lists/product/"+p.product+"/told", nil)
		mustCode(t, "told", r, 200, "")
		if r.num("marked") != 3 {
			t.Errorf("marked: %s", r.body)
		}
		if again := owner.b.post("/v1/lists/product/"+p.product+"/told", nil); again.num("marked") != 0 {
			t.Errorf("a second time marks nobody: %s", again.body)
		}
		var row map[string]any
		for _, it := range owner.b.get("/v1/lists").arr("lists") {
			if m := it.(map[string]any); m["id"] == p.product {
				row = m
			}
		}
		if row["untold"] != float64(0) || row["last_told_at"] == nil {
			t.Errorf("after told: %v", row)
		}
		// Someone who joins later stays untold.
		d := p.person("+919000000003", "", true)
		p.join(d, "product", p.product, time.Now())
		for _, it := range owner.b.get("/v1/lists").arr("lists") {
			if m := it.(map[string]any); m["id"] == p.product && m["untold"] != float64(1) {
				t.Errorf("a later join must be untold: %v", m)
			}
		}
		person := owner.b.get("/v1/people/" + a)
		if person.arr("person", "lists")[0].(map[string]any)["told_at"] == nil && person.arr("person", "lists")[1].(map[string]any)["told_at"] == nil {
			t.Errorf("the person's lists must show the told date: %s", person.body)
		}
		if after := p.auditAfter("people.list_told"); !strings.Contains(after, "Test People Hat") || !strings.Contains(after, `"people": 3`) {
			t.Errorf("audit row: %s", after)
		}
		mustCode(t, "told, no such list", owner.b.post("/v1/lists/product/"+randUUID()+"/told", nil), 404, "LIST_NOT_FOUND")
	})

	t.Run("remove a person", func(t *testing.T) {
		fresh := e.join(auth.RoleOwner)
		mustCode(t, "without a fresh code", fresh.b.del("/v1/people/"+b), 403, "STEP_UP_REQUIRED")
		if n := p.count(`SELECT count(*) FROM commerce.customers WHERE id = $1::uuid`, b); n != 1 {
			t.Fatalf("a refused removal must keep the person")
		}
		if r := owner.b.del("/v1/people/" + b); r.code != 204 {
			t.Fatalf("remove: %d %s", r.code, r.body)
		}
		if n := p.count(`SELECT count(*) FROM commerce.list_joins WHERE customer_id = $1::uuid`, b); n != 0 {
			t.Errorf("their lists must go with them: %d", n)
		}
		mustCode(t, "gone", owner.b.get("/v1/people/"+b), 404, "PERSON_NOT_FOUND")
		mustCode(t, "removed twice", owner.b.del("/v1/people/"+b), 404, "PERSON_NOT_FOUND")
		if got := owner.b.get("/v1/people?list=" + list); got.num("total") != 3 { // a, c and the later one
			t.Errorf("people after: %s", got.body)
		}
		after := p.auditAfter("people.removed")
		if !strings.Contains(after, `"lists": 1`) || !strings.Contains(after, "Test People Hat") || strings.Contains(after, "9000000") || strings.Contains(after, "@") {
			t.Errorf("audit row: %s", after)
		}
	})

	t.Run("the days, with only a last day", func(t *testing.T) {
		d := owner.b.get("/v1/lists/product/" + p.product + "/days?to=2026-09-01")
		mustCode(t, "days to only", d, 200, "")
		if days := d.arr("days"); len(days) != 30 || days[29].(map[string]any)["day"] != "2026-09-01" {
			t.Errorf("30 days ending on the last day: %s", d.body)
		}
	})

	t.Run("a person made anonymous is left out", func(t *testing.T) {
		var before map[string]any
		for _, it := range owner.b.get("/v1/lists").arr("lists") {
			if m := it.(map[string]any); m["id"] == p.product {
				before = m
			}
		}
		g := p.person("+919000000009", "test-"+e.run+"-g@example.invalid", true)
		p.join(g, "product", p.product, time.Now())
		if _, err := p.store.Exec(context.Background(), `UPDATE commerce.customers SET anonymised_at = now() WHERE id = $1::uuid`, g); err != nil {
			t.Fatalf("make a person anonymous: %v", err)
		}
		for _, it := range owner.b.get("/v1/lists").arr("lists") {
			if m := it.(map[string]any); m["id"] == p.product && (m["people"] != before["people"] || m["agreed"] != before["agreed"] || m["untold"] != before["untold"]) {
				t.Errorf("the counts must leave out an anonymous person: before %v, after %v", before, m)
			}
		}
		if r := owner.b.get("/v1/lists/product/" + p.product + "/export"); strings.Contains(string(r.body), "90000 00009") {
			t.Errorf("the download must leave out an anonymous person:\n%s", r.body)
		}
	})

	t.Run("two people removing the same person", func(t *testing.T) {
		h := p.person("+919000000008", "", false)
		p.join(h, "product", p.product, time.Now())
		ctx := context.Background()
		tx, err := e.pg.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `DELETE FROM commerce.customers WHERE id = $1::uuid`, h); err != nil {
			t.Fatalf("first removal: %v", err)
		}
		got := make(chan *resp, 1)
		go func() { got <- owner.b.del("/v1/people/" + h) }()
		// Wait until the second removal has read the person and is stuck on the first one's lock.
		for i := 0; ; i++ {
			if p.count(`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query ILIKE '%DELETE FROM commerce.customers%' AND pid <> pg_backend_pid()`) > 0 {
				break
			}
			if i > 60 {
				t.Fatal("the second removal never reached the database")
			}
			time.Sleep(250 * time.Millisecond)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit: %v", err)
		}
		r := <-got
		mustCode(t, "the second removal", r, 404, "PERSON_NOT_FOUND")
		if n := p.count(`SELECT count(*) FROM admin.audit_log WHERE action = 'people.removed' AND entity_id = $1::text`, h); n != 0 {
			t.Errorf("the second removal must write no audit row: %d", n)
		}
	})

	t.Run("deleting a customer never cascades into money", func(t *testing.T) {
		rows, err := e.pg.Query(context.Background(), `
			SELECT c.conrelid::regclass::text, c.conname, c.confdeltype::text
			FROM pg_constraint c WHERE c.contype = 'f' AND c.confrelid = 'commerce.customers'::regclass`)
		if err != nil {
			t.Fatalf("read the foreign keys: %v", err)
		}
		defer rows.Close()
		// The lists tables (S7e), the account tables (S8b), saved addresses (S9a), the store's saved sizes, saved pieces
		// and consent records, and the log of campaign emails sent to them (15a) go with the person; orders never do.
		cascades := map[string]bool{"commerce.list_joins": true, "commerce.customer_tokens": true, "commerce.customer_visitors": true,
			"commerce.customer_identities": true, "commerce.shopper_sessions": true, "commerce.sign_ins": true, "commerce.bags": true,
			"commerce.customer_passwords": true, "commerce.addresses": true, "commerce.customer_sizes": true, "commerce.saved_pieces": true,
			"commerce.consents": true, "commerce.message_sends": true,
			// The reviews they wrote (with the days they wrote on) and their onboarding answers and picture.
			"commerce.reviews": true, "commerce.review_writes": true, "commerce.customer_profiles": true}
		n := 0
		for rows.Next() {
			var table, name, rule string
			if err := rows.Scan(&table, &name, &rule); err != nil {
				t.Fatal(err)
			}
			n++
			if want := map[bool]string{true: "c", false: "a"}[cascades[table]]; rule != want {
				t.Errorf("%s (%s) has delete rule %q, want %q: only the lists and account tables may cascade from a customer", table, name, rule, want)
			}
		}
		if n < 3 {
			t.Errorf("expected at least the three list tables to point at customers, found %d", n)
		}
	})
}
