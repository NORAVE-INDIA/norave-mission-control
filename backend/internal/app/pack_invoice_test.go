package app_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// The invoice at packing (13c-1) through the real router and database. A real order (not a test one) takes a number
// from the series when it is packed, so the cleanup removes this run's invoices and puts the counter back, and the
// orders, which are never deleted, are marked test orders at the end so they never count as sales.
func TestPackInvoiceHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	prefix := e.sellerPrefix()
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make paid orders")
	}
	ctx := context.Background()
	// The credit notes' CN series too (13b-3d), so a test run leaves no gap in it.
	e.invoiceCleanup(e.snapCounter(prefix, gst.FinancialYear(time.Now())), e.snapCounter(invoice.CreditPrefix, gst.FinancialYear(time.Now())))

	product := c.newProduct("Invoice Hat", c.skuPrefix("INV"))
	c.generate(product, []string{"M"}, nil)
	variants, _ := c.variantIDs(product)
	e.exec(`UPDATE catalog.products SET hsn_code = '6505', gst_rate_bp = 1800 WHERE id = $1`, product)
	bare := c.newProduct("Invoice Belt", c.skuPrefix("INB"))
	c.generate(bare, []string{"M"}, nil)
	bareVariants, _ := c.variantIDs(bare)

	var orders []string
	t.Cleanup(func() {
		for _, id := range orders {
			if _, err := store.Exec(context.Background(), `UPDATE commerce.orders SET is_test = true WHERE id = $1::uuid`, id); err != nil {
				t.Errorf("mark order %s a test order: %v", id, err)
			}
		}
	})
	order := func(test bool, variant, name string) (id, number string) {
		t.Helper()
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'paid', 349900, 349900, $2, now(), 'simulator', 'test', $3, '+919876543210', '1 Test Road', 'Test City', '07', '110001')
		  RETURNING id::text, number`, e.testEmail(), test, e.prefix+"Shopper").Scan(&id, &number); err != nil {
			t.Fatalf("make a paid order: %v", err)
		}
		orders = append(orders, id)
		if _, err := store.Exec(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
		  VALUES ($1::uuid, $2::uuid, $3, 'TEST-INV-M', 'M', 349900, 1, 349900, current_date + 3)`, id, variant, name); err != nil {
			t.Fatalf("make its line: %v", err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.payments (order_id, engine, mode, provider_order_id, amount_paise, status, captured_at)
		  VALUES ($1::uuid, 'simulator', 'test', $2, 349900, 'captured', now())`, id, "test_"+randHex(8)); err != nil {
			t.Fatalf("make its payment: %v", err)
		}
		return id, number
	}
	version := func(id string) int {
		r := c.owner.b.get("/v1/orders/" + id)
		mustCode(t, "read order", r, 200, "")
		return int(r.num("version"))
	}
	pack := func(id string) *resp {
		return c.ops.b.post("/v1/orders/"+id+"/pack", map[string]any{"version": version(id), "box": testBox})
	}
	shopperCopy := func(order string) (number string, size int) {
		_ = e.mig.QueryRow(ctx, `SELECT number, octet_length(pdf) FROM content_public.order_invoices_v1 WHERE order_number = $1`, order).Scan(&number, &size)
		return number, size
	}
	issued := func(number string) int {
		return e.queryInt(`SELECT count(*) FROM finance.invoices WHERE lower(reference) = lower($1) AND status = 'issued'`, number)
	}

	real, realNo := order(false, variants[0], c.name("Invoice Hat"))
	var invoiceNo string

	t.Run("packing a real order issues its invoice in the same save", func(t *testing.T) {
		r := pack(real)
		mustCode(t, "pack", r, 200, "")
		invoiceNo = r.str("invoice_number")
		if !strings.HasPrefix(invoiceNo, prefix+"/") {
			t.Fatalf("invoice number %q, want the %s series", invoiceNo, prefix)
		}
		d := c.owner.b.get("/v1/orders/" + real)
		if d.str("status") != "packed" || d.str("invoice", "number") != invoiceNo || d.str("invoice", "status") != "issued" {
			t.Fatalf("order after packing: %s", d.body)
		}
		var desc, hsn string
		var total int64
		if err := e.mig.QueryRow(ctx, `SELECT l.description, l.hsn, i.total_paise FROM finance.invoices i JOIN finance.invoice_lines l ON l.invoice_id = i.id
		  WHERE i.number = $1`, invoiceNo).Scan(&desc, &hsn, &total); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(desc, "Invoice Hat, M") || hsn != "6505" || total != 349900 {
			t.Errorf("invoice line %q %q %d", desc, hsn, total)
		}
		// The lockup prints the brand as the store shows it, kept on the invoice when issued, never the trade name.
		var payload []byte
		_ = e.mig.QueryRow(ctx, `SELECT payload FROM content.site_versions WHERE status = 'published'`).Scan(&payload)
		var brand string
		if err := e.mig.QueryRow(ctx, `SELECT COALESCE(seller->>'brand_name', '') FROM finance.invoices WHERE number = $1`, invoiceNo).Scan(&brand); err != nil {
			t.Fatal(err)
		}
		if want := site.BrandName(payload); brand != want {
			t.Errorf("brand kept on the invoice = %q, want %q", brand, want)
		}
		// The store reads the shopper's copy by order number (13c-3).
		if number, size := shopperCopy(realNo); number != invoiceNo || size < 1000 {
			t.Errorf("shopper's copy for %s: %q, %d bytes", realNo, number, size)
		}
	})

	t.Run("a second tap never issues a second invoice", func(t *testing.T) {
		mustCode(t, "pack again", c.ops.b.post("/v1/orders/"+real+"/pack", map[string]any{"version": version(real) - 1, "box": testBox}), 200, "")
		if n := issued(realNo); n != 1 {
			t.Errorf("issued invoices for %s = %d, want 1", realNo, n)
		}
	})

	t.Run("two packers at the same moment make one invoice", func(t *testing.T) {
		id, number := order(false, variants[0], c.name("Invoice Hat"))
		v := version(id)
		codes := make([]int, 2)
		var wg sync.WaitGroup
		for i, p := range []*person{c.ops, c.owner} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				codes[i] = p.b.post("/v1/orders/"+id+"/pack", map[string]any{"version": v, "box": testBox}).code
			}()
		}
		wg.Wait()
		if codes[0] != 200 || codes[1] != 200 {
			t.Errorf("pack answers %v, want both 200", codes)
		}
		if n := issued(number); n != 1 {
			t.Errorf("issued invoices for %s = %d, want 1", number, n)
		}
	})

	t.Run("dispatch makes the shopper's copy when packing could not", func(t *testing.T) {
		id, number := order(false, variants[0], c.name("Invoice Hat"))
		mustCode(t, "pack", pack(id), 200, "")
		// As if the print after packing had failed: the copy is not there.
		if _, err := e.mig.Exec(ctx, `DELETE FROM finance.invoice_copies c USING finance.invoices i WHERE c.invoice_id = i.id AND i.reference = $1`, number); err != nil {
			t.Fatal(err)
		}
		if n, _ := shopperCopy(number); n != "" {
			t.Fatalf("copy still there: %s", n)
		}
		awb := "QA" + randHex(6)
		mustCode(t, "ship", c.ops.b.post("/v1/orders/"+id+"/ship", map[string]any{"courier": "Shiprocket", "tracking": awb, "version": version(id)}), 200, "")
		if n, size := shopperCopy(number); n == "" || size < 1000 {
			t.Errorf("no shopper's copy after dispatch: %q %d", n, size)
		}
	})

	t.Run("who sees and prints the invoice", func(t *testing.T) {
		for role, p := range map[string]*person{"owner": c.owner, "operations": c.ops, "finance": c.finance} {
			r := p.b.get("/v1/orders/" + real + "/invoice")
			if r.code != 200 || r.header.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(string(r.body), "%PDF") {
				t.Errorf("%s print: %d %s", role, r.code, r.header.Get("Content-Type"))
			}
		}
		for role, p := range map[string]*person{"editor": c.editor, "viewer": c.viewer} {
			if r := p.b.get("/v1/orders/" + real + "/invoice"); r.code != 403 {
				t.Errorf("%s print: %d, want 403", role, r.code)
			}
			if d := p.b.get("/v1/orders/" + real); d.json["invoice"] != nil {
				t.Errorf("%s sees the invoice on the order: %v", role, d.json["invoice"])
			}
		}
	})

	// 13e: over the e-way bill limit (lowered to ₹1 here), the order asks for its number, kept by whoever packs.
	t.Run("an invoice over the e-way bill limit asks for its number", func(t *testing.T) {
		var between, within int64
		var by string
		var at time.Time
		if err := e.mig.QueryRow(ctx, `SELECT between_paise, within_paise, updated_by_name, updated_at FROM finance.eway_settings`).Scan(&between, &within, &by, &at); err != nil {
			t.Fatal(err)
		}
		defer e.exec(`UPDATE finance.eway_settings SET between_paise = $1, within_paise = $2, updated_by_name = $3, updated_at = $4`, between, within, by, at)
		if d := c.owner.b.get("/v1/orders/" + real); d.json["invoice"].(map[string]any)["eway_needed"] != false || d.json["eway"] != nil {
			t.Fatalf("₹3,499 needs no e-way bill: %s", d.body)
		}
		e.exec(`UPDATE finance.eway_settings SET between_paise = 100, within_paise = 100`)
		d := c.owner.b.get("/v1/orders/" + real)
		if d.json["invoice"].(map[string]any)["eway_needed"] != true || d.str("eway", "number") != "" {
			t.Fatalf("over the limit, no number yet: %s", d.body)
		}
		mustCode(t, "an editor types no number", c.editor.b.put("/v1/orders/"+real+"/eway", map[string]any{"number": "331009876543"}), 403, "")
		mustCode(t, "ops keeps it", c.wrote("eway number", "order.eway_set", c.ops.b.put("/v1/orders/"+real+"/eway", map[string]any{"number": "331009876543"})), 200, "")
		if d := c.finance.b.get("/v1/orders/" + real); d.str("eway", "number") != "331009876543" {
			t.Errorf("finance sees the number: %s", d.body)
		}
		if d := c.editor.b.get("/v1/orders/" + real); d.json["eway"] != nil {
			t.Errorf("an editor does not see it: %s", d.body)
		}
		e.exec(`UPDATE finance.eway_settings SET between_paise = $1, within_paise = $2, updated_by_name = $3, updated_at = $4`, between, within, by, at)
		mustCode(t, "under the limit again, no number", c.ops.b.put("/v1/orders/"+real+"/eway", map[string]any{"number": "331009876544"}), 409, "EWAY_NOT_NEEDED")
		e.exec(`DELETE FROM ops.order_eway WHERE order_id = $1::uuid`, real)
	})

	// Batch day (13b-4): a real order's invoice printed with others is its stored original, noted as a download.
	t.Run("printed with others, a real invoice is its stored original", func(t *testing.T) {
		pageCount := func(b []byte) int {
			return strings.Count(string(b), "/Type /Page") - strings.Count(string(b), "/Type /Pages")
		}
		single := c.ops.b.get("/v1/orders/" + real + "/invoice")
		mustCode(t, "single", single, 200, "")
		r := c.ops.b.get("/v1/orders/invoices-together?ids=" + real)
		if r.code != 200 || r.header.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(string(r.body), "%PDF-") {
			t.Fatalf("invoices together: %d %s", r.code, r.body)
		}
		if got, want := pageCount(r.body), pageCount(single.body); got != want || want == 0 {
			t.Errorf("together %d pages, the invoice alone %d", got, want)
		}
		if n := e.queryInt(`SELECT count(*) FROM finance.invoice_events v JOIN finance.invoices i ON i.id = v.invoice_id
		  WHERE i.number = $1 AND v.kind = 'downloaded' AND v.detail = 'Printed with other invoices'`, invoiceNo); n != 1 {
			t.Errorf("batch prints in the invoice's history: %d, want 1", n)
		}
		if r := c.editor.b.get("/v1/orders/invoices-together?ids=" + real); r.code != 403 {
			t.Errorf("editor prints invoices: %d, want 403", r.code)
		}
	})

	// Credit notes (13b-3d): the refund after a parcel left us credits the order's invoice in full, once.
	t.Run("a credit note credits the order's invoice in full, once, in its own series, and prints", func(t *testing.T) {
		// Its own real order, packed (its invoice issued); the order above is cancelled further down.
		real, realNo := order(false, variants[0], c.name("Credit Hat"))
		mustCode(t, "pack", pack(real), 200, "")
		if r := c.owner.b.get("/v1/orders/" + real + "/credit-note"); r.code != 404 || r.errCode() != "NO_CREDIT_NOTE" {
			t.Errorf("before any credit note: %d %s", r.code, r.body)
		}
		inv := invoice.NewService(c.e.pg, nil)
		credit := func() string {
			var n string
			if err := db.InTx(context.Background(), c.e.pg, func(tx pgx.Tx) error {
				var err error
				n, err = inv.CreditForOrder(context.Background(), dbq.New(tx), invoice.Actor{ID: c.owner.id, Name: c.owner.name}, realNo, "Came back to us: refused by the shopper")
				return err
			}); err != nil {
				t.Fatalf("credit note: %v", err)
			}
			return n
		}
		first, again := credit(), credit()
		if !strings.HasPrefix(first, invoice.CreditPrefix+"/"+gst.FinancialYear(time.Now())+"/") || again != first {
			t.Fatalf("credit notes %q then %q: want one, in the CN series", first, again)
		}
		d := c.owner.b.get("/v1/orders/" + real)
		if d.str("invoice", "credit_note", "number") != first || d.str("invoice", "credit_note", "reason") != "Came back to us: refused by the shopper" {
			t.Errorf("the order's invoice part: %s", d.body)
		}
		if n := c.e.queryInt(`SELECT count(*) FROM finance.credit_notes cn JOIN finance.invoices i ON i.id = cn.invoice_id
		    WHERE cn.number = $1 AND cn.total_paise = i.total_paise AND cn.taxable_paise = i.taxable_paise
		      AND cn.cgst_paise + cn.sgst_paise + cn.igst_paise = i.cgst_paise + i.sgst_paise + i.igst_paise`, first); n != 1 {
			t.Errorf("the credit note does not credit its invoice in full")
		}
		r := c.owner.b.get("/v1/orders/" + real + "/credit-note")
		if r.code != 200 || r.header.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(string(r.body), "%PDF") {
			t.Errorf("credit note PDF: %d %s", r.code, r.header.Get("Content-Type"))
		}
		if r := c.viewer.b.get("/v1/orders/" + real + "/credit-note"); r.code != 403 {
			t.Errorf("viewer prints the credit note: %d, want 403", r.code)
		}
		// A credited invoice is reversed already: cancelling it too would reverse the sale twice.
		invoiceID := d.str("invoice", "id")
		c.e.stepUp(c.owner, c.owner.b)
		if r := c.owner.b.post("/v1/finance/invoices/"+invoiceID+"/cancel", map[string]any{"reason": "Typed twice by mistake"}); r.code != 409 || r.errCode() != "CREDITED" {
			t.Errorf("cancel a credited invoice: %d %s, want 409 CREDITED", r.code, r.body)
		}
		// Every copy taken is in the audit log.
		if n := c.e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'invoice.credit_note_downloaded' AND after->>'name' = $1`, first); n < 1 {
			t.Errorf("the credit note download was not audited")
		}
		// The month's GST returns count it: its series in Table 13 and its value as credited.
		g := c.owner.b.get("/v1/finance/gst-returns?month=" + time.Now().In(gst.IST).Format("2006-01"))
		found := false
		for _, row := range g.arr("docs") {
			if m, _ := row.(map[string]any); m["nature"] == "Credit Note" && m["to"] != "" {
				found = true
			}
		}
		if g.code != 200 || !found || g.num("credit_notes") < 1 || g.num("credited", "taxable_paise") <= 0 {
			t.Errorf("the month's returns leave out the credit note: %d %s", g.code, g.body)
		}
	})

	t.Run("a product without its HSN code stops packing, and nothing changes", func(t *testing.T) {
		id, number := order(false, bareVariants[0], c.name("Invoice Belt"))
		r := pack(id)
		mustCode(t, "pack without HSN", r, 422, "INVOICE_NOT_READY")
		if !strings.Contains(r.str("error", "message"), "Add the HSN code and GST rate to "+c.name("Invoice Belt")) {
			t.Errorf("message: %s", r.body)
		}
		if d := c.owner.b.get("/v1/orders/" + id); d.str("status") != "paid" || issued(number) != 0 {
			t.Errorf("the order moved or got an invoice: %s", d.body)
		}
		if r := c.owner.b.get("/v1/orders/" + id + "/invoice"); r.code != 404 {
			t.Errorf("print before packing: %d, want 404", r.code)
		}
	})

	t.Run("a test order takes no number and prints a marked test copy", func(t *testing.T) {
		id, number := order(true, variants[0], c.name("Invoice Hat"))
		r := pack(id)
		mustCode(t, "pack test order", r, 200, "")
		if r.str("invoice_number") != "" || issued(number) != 0 {
			t.Fatalf("a test order took a number: %s", r.body)
		}
		p := c.ops.b.get("/v1/orders/" + id + "/invoice")
		if p.code != 200 || !strings.HasPrefix(string(p.body), "%PDF") || !strings.Contains(p.header.Get("Content-Disposition"), "Test-"+number) {
			t.Errorf("test copy: %d %s", p.code, p.header.Get("Content-Disposition"))
		}
	})

	t.Run("cancelling a packed order cancels its invoice", func(t *testing.T) {
		e.stepUp(c.owner, c.owner.b)
		// The order and its invoice are cancelled first, then the store refunds. The fake store does not take refund
		// calls, so the refund answers "try again"; the cancel itself is already saved, which is what is checked.
		r := c.owner.b.post("/v1/orders/"+real+"/cancel", map[string]any{"reason": "Shopper changed their mind"})
		if r.code != 200 && r.str("error", "code") != "STORE_UNREACHABLE" {
			t.Fatalf("cancel packed: %d %s", r.code, r.body)
		}
		var status, reason string
		if err := e.mig.QueryRow(ctx, `SELECT status, COALESCE(cancel_reason, '') FROM finance.invoices WHERE number = $1`, invoiceNo).Scan(&status, &reason); err != nil {
			t.Fatal(err)
		}
		if status != "cancelled" || !strings.Contains(reason, "Shopper changed their mind") {
			t.Errorf("invoice after cancel: %s %q", status, reason)
		}
		if number, _ := shopperCopy(realNo); number != "" {
			t.Errorf("the store still sees cancelled invoice %s", number)
		}
		if d := c.owner.b.get("/v1/orders/" + real); d.str("invoice", "status") != "cancelled" {
			t.Errorf("order shows invoice %s", d.body)
		}
	})
}
