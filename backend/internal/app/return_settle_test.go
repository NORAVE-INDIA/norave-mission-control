package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// TestSettleReturnCredits is 5b5: a packed order of two pieces on one line, returned one piece at a time. Each
// refund gets its own credit note for just that piece, numbered once however often it is asked; the two notes add up
// to the invoice line to the paisa. Only owners and admins refund (operations and viewers are refused on both
// routes), and a fine piece is never sent back.
func TestSettleReturnCredits(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make paid orders")
	}
	ctx := context.Background()
	prefix := e.sellerPrefix()
	e.invoiceCleanup(e.snapCounter(prefix, gst.FinancialYear(time.Now())), e.snapCounter(invoice.CreditPrefix, gst.FinancialYear(time.Now())))

	product := c.newProduct("Settle Hat", c.skuPrefix("SET"))
	c.generate(product, []string{"M"}, nil)
	variants, _ := c.variantIDs(product)
	e.exec(`UPDATE catalog.products SET hsn_code = '6505', gst_rate_bp = 1800 WHERE id = $1`, product)

	var orderID, number, line string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
	  VALUES ($1, 'paid', 699800, 699800, false, now(), 'simulator', 'test', $2, '+919876543210', '1 Test Road', 'Test City', '07', '110001')
	  RETURNING id::text, number`, e.testEmail(), e.prefix+"Shopper").Scan(&orderID, &number); err != nil {
		t.Fatalf("make a paid order: %v", err)
	}
	// Taken as already alerted, so no Mission Control sharing this database emails the team about a test's order.
	e.exec(`INSERT INTO ops.order_alerts (order_id, sent_to) VALUES ($1::uuid, 0)`, orderID)
	var requests []string
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = e.mig.Exec(bg, `DELETE FROM ops.return_checks WHERE order_id = $1::uuid`, orderID)
		_, _ = store.Exec(bg, `DELETE FROM commerce.return_lines WHERE request_id = ANY($1::uuid[])`, requests)
		_, _ = store.Exec(bg, `DELETE FROM commerce.return_requests WHERE id = ANY($1::uuid[])`, requests)
		_, _ = store.Exec(bg, `UPDATE commerce.orders SET is_test = true WHERE id = $1::uuid`, orderID)
	})
	if err := store.QueryRow(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
	  VALUES ($1::uuid, $2::uuid, $3, 'TEST-SET-M', 'M', 349900, 2, 699800, current_date + 3) RETURNING id::text`, orderID, variants[0], c.name("Settle Hat")).Scan(&line); err != nil {
		t.Fatalf("its line: %v", err)
	}
	if _, err := store.Exec(ctx, `INSERT INTO commerce.payments (order_id, engine, mode, provider_order_id, amount_paise, status, captured_at)
	  VALUES ($1::uuid, 'simulator', 'test', $2, 699800, 'captured', now())`, orderID, "test_"+randHex(8)); err != nil {
		t.Fatalf("its payment: %v", err)
	}
	version := int(c.owner.b.get("/v1/orders/" + orderID).num("version"))
	mustCode(t, "pack", c.ops.b.post("/v1/orders/"+orderID+"/pack", map[string]any{"version": version, "box": testBox}), 200, "")

	// back is a request for one piece of the line, with us and checked in fine.
	back := func() (request, returnNumber, returnLine string) {
		t.Helper()
		if err := store.QueryRow(ctx, `INSERT INTO commerce.return_requests (order_id, state) VALUES ($1::uuid, 'arrived') RETURNING id::text, number`,
			orderID).Scan(&request, &returnNumber); err != nil {
			t.Fatalf("a request with us: %v", err)
		}
		requests = append(requests, request)
		if err := store.QueryRow(ctx, `INSERT INTO commerce.return_lines (request_id, order_line_id, quantity, reason) VALUES ($1::uuid, $2::uuid, 1, 'damaged')
		  RETURNING id::text`, request, line).Scan(&returnLine); err != nil {
			t.Fatalf("its piece: %v", err)
		}
		e.exec(`INSERT INTO ops.return_checks (order_id, request_id, return_line_id, variant_id, quantity, fine, request_key, checked_by_name)
		  VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 1, true, gen_random_uuid(), 'Test')`, orderID, request, returnLine, variants[0])
		return request, returnNumber, returnLine
	}
	// The store settles as asked and answers with what it recorded.
	calls := 0
	fake := func(_ context.Context, _ string, body []byte) (int, []byte, error) {
		calls++
		var in struct {
			Lines []orders.SettlePiece `json:"lines"`
		}
		_ = json.Unmarshal(body, &in)
		out, _ := json.Marshal(map[string]any{"state": "refunded", "refund_paise": 349900, "refund": "processed", "lines": in.Lines})
		return http.StatusOK, out, nil
	}
	s := orders.NewService(e.pg).WithInvoices(invoice.NewService(e.pg, nil)).WithStore(fake)
	owner := orders.Actor{ID: c.owner.id, Name: c.owner.name}
	notes := func() (n, total int) {
		return e.queryInt(`SELECT count(*) FROM finance.credit_notes cn JOIN finance.invoices i ON i.id = cn.invoice_id WHERE i.reference = $1`, number),
			e.queryInt(`SELECT COALESCE(sum(cn.total_paise), 0)::int FROM finance.credit_notes cn JOIN finance.invoices i ON i.id = cn.invoice_id WHERE i.reference = $1`, number)
	}
	invoiced := e.queryInt(`SELECT il.total_paise::int FROM finance.invoice_lines il JOIN finance.invoices i ON i.id = il.invoice_id WHERE i.reference = $1`, number)

	first, firstNumber, firstLine := back()
	refund := orders.SettleInput{Lines: []orders.SettlePiece{{Line: firstLine, Outcome: "refund"}}}
	path := "/v1/orders/" + orderID + "/returns/" + firstNumber
	mustCode(t, "operations settle with a refund", c.ops.b.post(path+"/settle", refund), 403, "REFUND_NOT_ALLOWED")
	mustCode(t, "operations on the refund route", c.ops.b.post(path+"/refund", refund), 403, "")
	mustCode(t, "a viewer settles", c.viewer.b.post(path+"/settle", refund), 403, "")
	var p *httpapi.Problem
	sendBack := orders.SettleInput{Lines: []orders.SettlePiece{{Line: firstLine, Outcome: "send_back"}}, SendBackReason: "It was worn"}
	if _, err := s.SettleReturn(ctx, owner, orderID, firstNumber, sendBack, true); !errors.As(err, &p) || p.Fields[firstLine] == "" {
		t.Errorf("a fine piece sent back: %v", err)
	}
	if calls != 0 {
		t.Fatalf("a refused settle reached the store %d times", calls)
	}

	out, err := s.SettleReturn(ctx, owner, orderID, firstNumber, refund, true)
	if err != nil || out.CreditNote == "" {
		t.Fatalf("settle the first piece: %+v %v", out, err)
	}
	if n, total := notes(); n != 1 || total*2-invoiced > 1 || invoiced-total*2 > 1 {
		t.Errorf("first note: %d notes for %d paise, want one for half of %d", n, total, invoiced)
	}
	if n := e.queryInt(`SELECT count(*) FROM finance.credit_notes WHERE return_number = $1`, firstNumber); n != 1 {
		t.Errorf("notes naming the return: %d, want 1", n)
	}
	again, err := s.SettleReturn(ctx, owner, orderID, firstNumber, refund, true)
	if err != nil || again.CreditNote != out.CreditNote {
		t.Errorf("asked again: %+v %v, want the same note %s", again, err, out.CreditNote)
	}
	if n, _ := notes(); n != 1 {
		t.Errorf("asked again made %d notes", n)
	}

	if _, err := store.Exec(ctx, `UPDATE commerce.return_requests SET state = 'refunded', closed_at = now() WHERE id = $1::uuid`, first); err != nil {
		t.Fatalf("close the first request: %v", err)
	}
	_, secondNumber, secondLine := back()
	if _, err := s.SettleReturn(ctx, owner, orderID, secondNumber, orders.SettleInput{Lines: []orders.SettlePiece{{Line: secondLine, Outcome: "refund"}}}, true); err != nil {
		t.Fatalf("settle the second piece: %v", err)
	}
	if n, total := notes(); n != 2 || total != invoiced {
		t.Errorf("both notes: %d for %d paise, want 2 adding up to the invoice line's %d", n, total, invoiced)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'order.return_settled' AND entity_id = $1`, orderID); n != 3 {
		t.Errorf("settle audit rows %d, want 3", n)
	}
}
