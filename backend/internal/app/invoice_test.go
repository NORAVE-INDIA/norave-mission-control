package app_test

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
)

// Invoices through the real router and database (S6d). Issued invoices are never deleted in real use, so the
// cleanup, as the migrator, switches the guards off inside one transaction to remove only this run's invoices
// (buyer names start with test-<run>-) and puts the series counters back as they were.

type counterSnap struct {
	prefix, fy string
	next       int
	existed    bool
}

func (e *env) sellerPrefix() string {
	e.t.Helper()
	var prefix string
	var sig *string
	err := e.mig.QueryRow(context.Background(), `SELECT series_prefix, signature_id::text FROM finance.seller_profiles ORDER BY version DESC LIMIT 1`).Scan(&prefix, &sig)
	if err != nil || sig == nil {
		e.t.Skip("the dev database has no seller details with a signature yet; run TestSellerHTTP first")
	}
	return prefix
}

func (e *env) snapCounter(prefix, fy string) counterSnap {
	s := counterSnap{prefix: prefix, fy: fy}
	err := e.mig.QueryRow(context.Background(), `SELECT next_number FROM finance.invoice_counters WHERE prefix = $1 AND fy = $2`, prefix, fy).Scan(&s.next)
	s.existed = err == nil
	return s
}

func (e *env) invoiceCleanup(counters ...counterSnap) {
	e.t.Cleanup(func() {
		ctx := context.Background()
		tx, err := e.mig.Begin(ctx)
		if err != nil {
			e.t.Errorf("invoice cleanup: %v", err)
			return
		}
		defer func() { _ = tx.Rollback(ctx) }()
		steps := []string{
			`ALTER TABLE finance.invoices DISABLE TRIGGER invoices_guard`,
			`ALTER TABLE finance.invoice_lines DISABLE TRIGGER invoice_lines_guard`,
			`ALTER TABLE finance.invoice_events DISABLE TRIGGER invoice_events_append_only`,
			`ALTER TABLE finance.credit_notes DISABLE TRIGGER credit_notes_append_only`,
			`ALTER TABLE finance.credit_note_lines DISABLE TRIGGER credit_note_lines_append_only`,
			// A return's credit note lines (5b5) hold their note and its invoice's lines, so they go first.
			`DELETE FROM finance.credit_note_lines WHERE credit_note_id IN (SELECT cn.id FROM finance.credit_notes cn JOIN finance.invoices i ON i.id = cn.invoice_id
			   WHERE i.buyer_name LIKE $1 OR i.created_by_name LIKE $1)`,
			// Credit notes of this run's invoices (13b-3d), first: they hold their invoice.
			`DELETE FROM finance.credit_notes WHERE invoice_id IN (SELECT id FROM finance.invoices WHERE buyer_name LIKE $1 OR created_by_name LIKE $1)`,
			`DELETE FROM finance.invoice_events WHERE invoice_id IN (SELECT id FROM finance.invoices WHERE buyer_name LIKE $1 OR created_by_name LIKE $1)`,
			`DELETE FROM finance.invoice_lines WHERE invoice_id IN (SELECT id FROM finance.invoices WHERE buyer_name LIKE $1 OR created_by_name LIKE $1)`,
			`DELETE FROM finance.invoice_copies WHERE invoice_id IN (SELECT id FROM finance.invoices WHERE buyer_name LIKE $1 OR created_by_name LIKE $1)`,
			`DELETE FROM finance.invoices WHERE buyer_name LIKE $1 OR created_by_name LIKE $1`,
			// The year test runs the service with a named clock actor, not a signed in person, so its audit rows
			// are found by that name (this run's and any an interrupted run left).
			`DELETE FROM admin.audit_log WHERE entity = 'invoice' AND actor_label ~ '^test-[0-9a-f]{8}-clock$'`,
			`ALTER TABLE finance.invoices ENABLE TRIGGER invoices_guard`,
			`ALTER TABLE finance.invoice_lines ENABLE TRIGGER invoice_lines_guard`,
			`ALTER TABLE finance.invoice_events ENABLE TRIGGER invoice_events_append_only`,
			`ALTER TABLE finance.credit_notes ENABLE TRIGGER credit_notes_append_only`,
			`ALTER TABLE finance.credit_note_lines ENABLE TRIGGER credit_note_lines_append_only`,
		}
		for _, s := range steps {
			var args []any
			if strings.Contains(s, "$1") {
				args = []any{e.prefix + "%"}
			}
			if _, err := tx.Exec(ctx, s, args...); err != nil {
				e.t.Errorf("invoice cleanup (%s): %v", s, err)
				return
			}
		}
		for _, c := range counters {
			q, args := `DELETE FROM finance.invoice_counters WHERE prefix = $1 AND fy = $2`, []any{c.prefix, c.fy}
			if c.existed {
				q, args = `UPDATE finance.invoice_counters SET next_number = $3 WHERE prefix = $1 AND fy = $2`, []any{c.prefix, c.fy, c.next}
			}
			if _, err := tx.Exec(ctx, q, args...); err != nil {
				e.t.Errorf("invoice cleanup counter: %v", err)
				return
			}
		}
		if err := tx.Commit(ctx); err != nil {
			e.t.Errorf("invoice cleanup commit: %v", err)
		}
	})
}

// invoiceForm is a complete form for one ₹2,499 hat at 5 percent, sent to the given state.
func (e *env) invoiceForm(buyer, state string) map[string]any {
	return map[string]any{
		"source": "blank", "buyer_name": e.prefix + buyer, "buyer_phone": "98765 43210", "buyer_email": e.prefix + "buyer@example.invalid",
		"bill_line1": "12 Test Road", "bill_city": "Test City", "bill_pincode": "110001", "bill_state": state, "ship_same": true,
		"lines": []map[string]any{{"description": "Test hat, size M", "hsn": "6505", "quantity": 1, "unit": "NOS", "price_paise": 249900,
			"rate_bp": 500, "sku": "TEST-" + strings.ToUpper(e.run) + "-M"}},
	}
}

func num(r *resp, path ...string) float64 {
	var cur any = r.json
	for _, p := range path {
		m, _ := cur.(map[string]any)
		cur = m[p]
	}
	f, _ := cur.(float64)
	return f
}

func TestInvoicesHTTP(t *testing.T) {
	e := newEnv(t)
	prefix := e.sellerPrefix()
	fy := gst.FinancialYear(time.Now())
	e.invoiceCleanup(e.snapCounter(prefix, fy))
	owner, admin, finance := e.join(auth.RoleOwner), e.join(auth.RoleAdmin), e.join(auth.RoleFinance)
	editor, viewer := e.join(auth.RoleEditor), e.join(auth.RoleViewer)
	// A state other than the seller's, so the sale is between states.
	home := e.queryInt(`SELECT substring(gstin FROM 1 FOR 2)::int FROM finance.seller_profiles ORDER BY version DESC LIMIT 1`)
	away := "07"
	if home == 7 {
		away = "27"
	}

	t.Run("who may do what", func(t *testing.T) {
		for _, p := range []*person{editor, viewer} {
			if r := p.b.get("/v1/finance/invoices"); r.code != 403 {
				t.Errorf("%s list: %d", p.role, r.code)
			}
			if r := p.b.post("/v1/finance/invoices", e.invoiceForm("nobody", away)); r.code != 403 {
				t.Errorf("%s create: %d", p.role, r.code)
			}
		}
		for _, p := range []*person{owner, admin, finance} {
			if r := p.b.get("/v1/finance/invoices?q=" + e.prefix); r.code != 200 {
				t.Errorf("%s list: %d %s", p.role, r.code, r.body)
			}
		}
		// Sizes without a price yet must not break the product search.
		if r := admin.b.get("/v1/finance/invoices/products?q="); r.code != 200 {
			t.Errorf("product search: %d %s", r.code, r.body)
		}
		if r := e.newBrowser().get("/v1/finance/invoices"); r.code != 401 {
			t.Errorf("signed out: %d", r.code)
		}
	})

	var issuedID, issuedNumber string
	t.Run("draft, issue, and an issued invoice never changes", func(t *testing.T) {
		d := admin.b.post("/v1/finance/invoices", e.invoiceForm("Away Buyer", away))
		if d.code != 201 || d.str("status") != "draft" || d.json["number"] != nil {
			t.Fatalf("create: %d %s", d.code, d.body)
		}
		id := d.str("id")
		if num(d, "totals", "total_paise") != 249900 || num(d, "totals", "igst_paise") != 11900 || num(d, "totals", "cgst_paise") != 0 {
			t.Errorf("draft totals: %s", d.body)
		}
		if d.str("issue", "blocker") != "" || !strings.HasPrefix(d.str("issue", "next_number"), prefix+"/"+fy+"/") {
			t.Errorf("issue preview: %s", d.body)
		}
		bad := e.invoiceForm("Away Buyer", away)
		bad["bill_pincode"] = "12"
		if r := admin.b.call("PUT", "/v1/finance/invoices/"+id, bad); r.code != 422 || r.str("error", "fields", "bill_pincode") == "" {
			t.Errorf("bad PIN: %d %s", r.code, r.body)
		}
		iss := admin.b.post("/v1/finance/invoices/"+id+"/issue", nil)
		if iss.code != 200 || iss.str("status") != "issued" || !strings.HasPrefix(iss.str("number"), prefix+"/"+fy+"/") {
			t.Fatalf("issue: %d %s", iss.code, iss.body)
		}
		issuedID, issuedNumber = id, iss.str("number")
		if iss.str("seller", "gstin") == "" || iss.str("amount_words") != "Rupees Two Thousand Four Hundred Ninety Nine Only" || iss.str("place_of_supply_name") != gst.StateName(away) {
			t.Errorf("issued record: %s", iss.body)
		}
		if r := admin.b.post("/v1/finance/invoices/"+id+"/issue", nil); r.code != 409 || r.errCode() != "NOT_DRAFT" {
			t.Errorf("issue twice: %d %s", r.code, r.body)
		}
		if r := admin.b.call("PUT", "/v1/finance/invoices/"+id, e.invoiceForm("Changed", away)); r.code != 409 || r.errCode() != "NOT_DRAFT" {
			t.Errorf("edit issued: %d %s", r.code, r.body)
		}
		if r := admin.b.post("/v1/finance/invoices/"+id+"/discard", nil); r.code != 409 {
			t.Errorf("discard issued: %d %s", r.code, r.body)
		}
		// Straight SQL as the app's own role: refused too.
		ctx := context.Background()
		for _, s := range []string{
			`UPDATE finance.invoices SET buyer_name = 'changed' WHERE id = $1`,
			`UPDATE finance.invoices SET total_paise = 1 WHERE id = $1`,
			`UPDATE finance.invoices SET status = 'draft' WHERE id = $1`,
			`DELETE FROM finance.invoices WHERE id = $1`,
			`UPDATE finance.invoice_lines SET price_paise = 1 WHERE invoice_id = $1`,
			`DELETE FROM finance.invoice_lines WHERE invoice_id = $1`,
			`INSERT INTO finance.invoice_lines (invoice_id, position, description, hsn, quantity, unit, price_paise, base_rate_bp, rate_bp, taxable_paise, cgst_paise, sgst_paise, igst_paise, total_paise)
			 VALUES ($1, 9, 'x', '6505', 1, 'NOS', 100, 500, 500, 95, 0, 0, 5, 100)`,
			`UPDATE finance.invoice_events SET detail = 'x' WHERE invoice_id = $1`,
			`DELETE FROM finance.invoice_events WHERE invoice_id = $1`,
		} {
			if _, err := e.pool.Exec(ctx, s, id); err == nil {
				t.Errorf("mc_api was allowed: %s", s)
			}
		}
		if n := e.queryInt(`SELECT count(*) FROM finance.invoice_lines WHERE invoice_id = $1 AND price_paise = 249900`, id); n != 1 {
			t.Errorf("lines changed: %d", n)
		}
	})

	t.Run("same state gets CGST and SGST", func(t *testing.T) {
		r := owner.b.post("/v1/finance/invoices/preview", e.invoiceForm("Home Buyer", fmt.Sprintf("%02d", home)))
		if r.code != 200 || num(r, "totals", "cgst_paise") != 5950 || num(r, "totals", "sgst_paise") != 5950 || num(r, "totals", "igst_paise") != 0 || r.json["interstate"] != false {
			t.Errorf("preview: %d %s", r.code, r.body)
		}
	})

	t.Run("cancel needs the right role and a reason", func(t *testing.T) {
		if r := admin.b.post("/v1/finance/invoices/"+issuedID+"/cancel", map[string]string{"reason": "Goods not sent"}); r.code != 403 {
			t.Errorf("admin cancel: %d", r.code)
		}
		if r := finance.b.post("/v1/finance/invoices/"+issuedID+"/cancel", map[string]string{"reason": " "}); r.code != 422 {
			t.Errorf("no reason: %d %s", r.code, r.body)
		}
		r := finance.b.post("/v1/finance/invoices/"+issuedID+"/cancel", map[string]string{"reason": "Goods not sent"})
		if r.code != 200 || r.str("status") != "cancelled" || r.str("number") != issuedNumber || r.str("cancel_reason") != "Goods not sent" {
			t.Fatalf("cancel: %d %s", r.code, r.body)
		}
		if r := finance.b.post("/v1/finance/invoices/"+issuedID+"/cancel", map[string]string{"reason": "again"}); r.code != 409 {
			t.Errorf("cancel twice: %d", r.code)
		}
		kinds := []string{}
		for _, ev := range r.json["events"].([]any) {
			kinds = append(kinds, ev.(map[string]any)["kind"].(string))
		}
		if strings.Join(kinds, ",") != "cancelled,issued,created" {
			t.Errorf("history: %v", kinds)
		}
	})

	t.Run("one invoice per Amazon order", func(t *testing.T) {
		ref := fmt.Sprintf("402-%07d-%07d", time.Now().UnixNano()%10000000, time.Now().Unix()%10000000)
		form := e.invoiceForm("Amazon Buyer", away)
		form["source"], form["reference"] = "amazon_order", ref
		a := owner.b.post("/v1/finance/invoices", form)
		b := owner.b.post("/v1/finance/invoices", form)
		if a.code != 201 || b.code != 201 {
			t.Fatalf("drafts: %d %d", a.code, b.code)
		}
		first := owner.b.post("/v1/finance/invoices/"+a.str("id")+"/issue", nil)
		if first.code != 200 {
			t.Fatalf("first: %d %s", first.code, first.body)
		}
		if g := owner.b.get("/v1/finance/invoices/" + b.str("id")); g.str("issue", "duplicate") != first.str("number") {
			t.Errorf("second draft should warn: %s", g.body)
		}
		if r := owner.b.post("/v1/finance/invoices/"+b.str("id")+"/issue", nil); r.code != 409 || r.errCode() != "DOUBLE_INVOICE" {
			t.Errorf("second issue: %d %s", r.code, r.body)
		}
		owner.b.post("/v1/finance/invoices/"+a.str("id")+"/cancel", map[string]string{"reason": "Issued by mistake"})
		if r := owner.b.post("/v1/finance/invoices/"+b.str("id")+"/issue", nil); r.code != 200 {
			t.Errorf("after cancelling the first, the second may issue: %d %s", r.code, r.body)
		}
	})

	t.Run("20 at once give 20 numbers in a row", func(t *testing.T) {
		ids := make([]string, 20)
		for i := range ids {
			r := owner.b.post("/v1/finance/invoices", e.invoiceForm(fmt.Sprintf("Parallel %02d", i), away))
			if r.code != 201 {
				t.Fatalf("draft %d: %d %s", i, r.code, r.body)
			}
			ids[i] = r.str("id")
		}
		// Straight through the service: from this Mac every query to the dev database takes about 400 ms, so 20
		// issues waiting on one lock would hit the request time limit long before the lock itself is in question.
		svc := invoice.NewService(e.pool, nil)
		actor := invoice.Actor{ID: owner.id, Name: owner.name}
		var mu sync.Mutex
		var wg sync.WaitGroup
		seqs := []int{}
		for _, id := range ids {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				inv, err := svc.Issue(context.Background(), actor, id)
				if err != nil || inv.Number == nil {
					t.Errorf("parallel issue: %v", err)
					return
				}
				var n int
				if _, err := fmt.Sscanf((*inv.Number)[strings.LastIndex(*inv.Number, "/")+1:], "%d", &n); err != nil {
					t.Errorf("number %q: %v", *inv.Number, err)
				}
				mu.Lock()
				seqs = append(seqs, n)
				mu.Unlock()
			}(id)
		}
		wg.Wait()
		sort.Ints(seqs)
		if len(seqs) != 20 {
			t.Fatalf("got %d numbers", len(seqs))
		}
		for i := 1; i < len(seqs); i++ {
			if seqs[i] != seqs[i-1]+1 {
				t.Fatalf("numbers not consecutive: %v", seqs)
			}
		}
	})

	t.Run("one search box", func(t *testing.T) {
		for q, want := range map[string]int{"9876543210": 1, "+91 98765 43210": 1, "₹2,499": 1, "2499": 1, issuedNumber: 1,
			"TEST-" + strings.ToUpper(e.run) + "-M": 1, e.prefix + "buyer@example.invalid": 1, e.prefix + "away": 1, "no such thing at all": 0} {
			r := owner.b.get("/v1/finance/invoices?size=100&q=" + strings.ReplaceAll(strings.ReplaceAll(q, " ", "%20"), "+", "%2B"))
			got := int(num(r, "total"))
			if r.code != 200 || (want == 0) != (got == 0) {
				t.Errorf("search %q: %d total %d %s", q, r.code, got, r.body)
			}
		}
		if r := owner.b.get("/v1/finance/invoices?status=nope"); r.code != 400 {
			t.Errorf("bad status filter: %d", r.code)
		}
	})

	t.Run("discard a draft", func(t *testing.T) {
		d := owner.b.post("/v1/finance/invoices", e.invoiceForm("Discarded", away))
		if r := owner.b.post("/v1/finance/invoices/"+d.str("id")+"/discard", nil); r.code != 204 {
			t.Fatalf("discard: %d %s", r.code, r.body)
		}
		if r := owner.b.get("/v1/finance/invoices?q=" + e.prefix + "discarded"); num(r, "total") != 0 {
			t.Errorf("a discarded draft shows in the list: %s", r.body)
		}
		if r := owner.b.get("/v1/finance/invoices?status=discarded&q=" + e.prefix + "discarded"); num(r, "total") != 1 {
			t.Errorf("the discarded filter misses it: %s", r.body)
		}
	})
}

// The financial year turns at midnight IST on 1 April: 11:30 PM on 31 March is still the old year, 12:05 AM on
// 1 April starts the new series at 00001. Runs through the service with a fixed clock.
func TestInvoiceYearTurns(t *testing.T) {
	e := newEnv(t)
	prefix := e.sellerPrefix()
	before, after := time.Date(2027, time.March, 31, 23, 30, 0, 0, gst.IST), time.Date(2027, time.April, 1, 0, 5, 0, 0, gst.IST)
	e.invoiceCleanup(e.snapCounter(prefix, "26-27"), e.snapCounter(prefix, "27-28"))
	actor := invoice.Actor{Name: e.prefix + "clock"}
	ctx := context.Background()
	in := invoice.Input{Source: "blank", BuyerName: e.prefix + "Year Buyer", BillLine1: "1 Road", BillCity: "City", BillPincode: "110001",
		BillState: "07", ShipSame: true, Lines: []invoice.LineInput{{Description: "Test hat", HSN: "6505", Quantity: 1, Unit: "NOS", PricePaise: 100000, RateBP: 500}}}

	old := invoice.NewService(e.pool, func() time.Time { return before })
	a, err := old.Create(ctx, actor, in)
	if err != nil {
		t.Fatal(err)
	}
	a, err = old.Issue(ctx, actor, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if a.FY == nil || *a.FY != "26-27" || a.InvoiceDate != "2027-03-31" {
		t.Errorf("31 March 11:30 PM: fy %v, date %s", a.FY, a.InvoiceDate)
	}

	next := invoice.NewService(e.pool, func() time.Time { return after })
	b, err := next.Create(ctx, actor, in)
	if err != nil {
		t.Fatal(err)
	}
	b, err = next.Issue(ctx, actor, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if b.Number == nil || *b.Number != gst.InvoiceNumber(prefix, "27-28", 1) || b.InvoiceDate != "2027-04-01" {
		t.Errorf("1 April 12:05 AM: number %v, date %s", b.Number, b.InvoiceDate)
	}
	// On 1 April a date in March belongs to last year and is refused.
	late := in
	late.InvoiceDate = "2027-03-31"
	c, err := next.Create(ctx, actor, late)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := next.Issue(ctx, actor, c.ID); err == nil {
		t.Error("a date in the old year was accepted on 1 April")
	}
}
