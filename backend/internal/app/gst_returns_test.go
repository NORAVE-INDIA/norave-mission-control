package app_test

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// GST returns (13c-6): owners, admins and finance see a month; downloading its files asks for a fresh 2FA code and
// is written in the audit log; the other roles are refused.
func TestGSTReturnsHTTP(t *testing.T) {
	e := newEnv(t)
	owner, admin, finance := e.join(auth.RoleOwner), e.join(auth.RoleAdmin), e.join(auth.RoleFinance)
	editor, operations, viewer := e.join(auth.RoleEditor), e.join(auth.RoleOperations), e.join(auth.RoleViewer)
	month := time.Now().In(time.FixedZone("IST", 19800)).Format("2006-01")

	for _, p := range []*person{editor, operations, viewer} {
		if r := p.b.get("/v1/finance/gst-returns?month=" + month); r.code != 403 {
			t.Errorf("%s sees GST returns: %d", p.role, r.code)
		}
		if r := p.b.get("/v1/finance/gst-returns/download?month=" + month); r.code != 403 {
			t.Errorf("%s downloads GST returns: %d", p.role, r.code)
		}
	}
	for _, p := range []*person{owner, admin, finance} {
		r := p.b.get("/v1/finance/gst-returns?month=" + month)
		if r.code != 200 || r.str("month") != month || r.json["b2cs"] == nil || r.json["docs"] == nil || r.json["gstr3b"] == nil {
			t.Errorf("%s month: %d %s", p.role, r.code, r.body)
		}
	}
	for _, bad := range []string{"", "2026-13", "2024-12", "2099-01", "Dec"} {
		if r := owner.b.get("/v1/finance/gst-returns?month=" + bad); r.code != 400 {
			t.Errorf("month %q: %d", bad, r.code)
		}
	}

	if r := finance.b.get("/v1/finance/gst-returns/download?month=" + month); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Errorf("download without a fresh code: %d %s", r.code, r.errCode())
	}
	e.stepUp(finance, finance.b)
	r := finance.b.get("/v1/finance/gst-returns/download?month=" + month)
	if r.code != 200 || r.header.Get("Content-Type") != "application/zip" || len(r.body) < 100 {
		t.Fatalf("download: %d %s", r.code, r.header.Get("Content-Type"))
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'gst_return.downloaded' AND actor_id = $1::uuid AND entity_id = $2`, finance.id, month); n != 1 {
		t.Errorf("the download is audited once, found %d", n)
	}
}

// A quiet month (Feb 2025, no real invoices on the dev database) with real invoices: a business buyer, a shopper in
// another state, one cancelled inside the month and one cancelled after it. The tables come from the real SQL.
func TestGSTReturnsFromRealInvoices(t *testing.T) {
	e := newEnv(t)
	e.sellerPrefix() // skips when the dev database has no seller details yet
	e.invoiceCleanup()
	owner := e.join(auth.RoleOwner)
	base := 90000 + rand.IntN(9000) //nolint:gosec // a test number, not a secret
	invoice := func(n int, gstin, pos string, inter bool, cancelledAt string) {
		t.Helper()
		id := e.queryStr(`INSERT INTO finance.invoices (source, buyer_name, buyer_gstin, bill_state, place_of_supply, interstate,
		    taxable_paise, cgst_paise, sgst_paise, igst_paise, total_paise, created_by_name, updated_by_name)
		  VALUES ('blank', $1, $2, $3, $3, $4, 100000, $5, $5, $6, 105000, $1, $1) RETURNING id::text`,
			e.prefix+"gst", gstin, pos, inter, map[bool]int{true: 0, false: 2500}[inter], map[bool]int{true: 5000, false: 0}[inter])
		e.exec(`INSERT INTO finance.invoice_lines (invoice_id, position, description, hsn, quantity, unit, price_paise, base_rate_bp, rate_bp,
		    taxable_paise, cgst_paise, sgst_paise, igst_paise, total_paise)
		  SELECT id, 0, 'Test hat', '6505', 1, 'NOS', 105000, 500, 500, taxable_paise, cgst_paise, sgst_paise, igst_paise, total_paise
		  FROM finance.invoices WHERE id = $1::uuid`, id)
		e.exec(`UPDATE finance.invoices i SET status = 'issued', number = $2, prefix = 'QAT', fy = '24-25', seq = $3, invoice_date = '2025-02-10',
		    seller_profile_id = p.id, seller = '{}', issued_at = '2025-02-10'
		  FROM (SELECT id FROM finance.seller_profiles ORDER BY version DESC LIMIT 1) p WHERE i.id = $1::uuid`, id, fmt.Sprintf("QAT-24-25-%05d", base+n), base+n)
		if cancelledAt != "" {
			e.exec(`UPDATE finance.invoices SET status = 'cancelled', cancel_reason = 'Test', cancelled_by_name = 'Test', cancelled_at = $2::timestamptz
			  WHERE id = $1::uuid`, id, cancelledAt)
		}
	}
	invoice(1, "07AAAAA0000A1Z5", "07", true, "")           // business buyer
	invoice(2, "", "27", true, "")                          // shopper in another state, small
	invoice(3, "", "27", true, "2025-02-20T10:00:00+05:30") // cancelled within the month: not a sale
	invoice(4, "", "27", true, "2025-03-05T10:00:00+05:30") // cancelled after the month: still a sale in February

	r := owner.b.get("/v1/finance/gst-returns?month=2025-02")
	if r.code != 200 {
		t.Fatalf("month: %d %s", r.code, r.body)
	}
	if n := num(r, "invoices"); n != 3 {
		t.Errorf("invoices %v, want 3 (the one cancelled within the month is left out)", n)
	}
	if b2b, _ := r.json["b2b"].([]any); len(b2b) != 1 {
		t.Errorf("b2b %v", r.json["b2b"])
	}
	b2cs, _ := r.json["b2cs"].([]any)
	if len(b2cs) != 1 || b2cs[0].(map[string]any)["taxable_paise"].(float64) != 200000 || b2cs[0].(map[string]any)["place_name"] != "Maharashtra" {
		t.Errorf("b2cs adds the two February sales to Maharashtra: %v", b2cs)
	}
	docs, _ := r.json["docs"].([]any)
	if len(docs) != 1 {
		t.Fatalf("docs %v", docs)
	}
	d := docs[0].(map[string]any)
	if d["total"].(float64) != 4 || d["cancelled"].(float64) != 1 || d["from"] != fmt.Sprintf("QAT-24-25-%05d", base+1) || d["to"] != fmt.Sprintf("QAT-24-25-%05d", base+4) {
		t.Errorf("table 13: %v", d)
	}
	if u, _ := r.json["gstr3b"].(map[string]any)["unregistered"].([]any); len(u) != 1 {
		t.Errorf("3.2 has the shopper sales to Maharashtra only: %v", u)
	}
}
