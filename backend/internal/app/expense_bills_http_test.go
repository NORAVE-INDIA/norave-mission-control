package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/expenses"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Phase 9c: bills on expenses. A partner who is an editor uploads a photo; it is checked and waits for the expense,
// which is saved with it; it streams back only through Mission Control, with safe headers, to whoever may see
// expenses; the same file again is pointed out; someone else's waiting bill cannot be taken; a bill taken off stays
// readable and in the database (which refuses deleting it); a viewer who is not a partner is refused; HEIC is refused
// in words; a bill never attached is removed by the cleanup job.
func TestExpenseBillsHTTP(t *testing.T) {
	e := newEnv(t)
	owner, editor, finance, viewer := e.join(auth.RoleOwner), e.join(auth.RoleEditor), e.join(auth.RoleFinance), e.join(auth.RoleViewer)
	vendor := "Testvendor " + strings.ToUpper(randHex(3))
	t.Cleanup(func() {
		// Attached bills are kept by a trigger; the test's own rows go with it switched off, in one transaction.
		bg := context.Background()
		tx, err := e.mig.Begin(bg)
		if err != nil {
			t.Errorf("cleanup: %v", err)
			return
		}
		defer func() { _ = tx.Rollback(bg) }()
		for _, sql := range []string{
			`ALTER TABLE finance.expense_bills DISABLE TRIGGER expense_bills_keep`,
			`DELETE FROM finance.expense_bills WHERE uploaded_by = ANY($1::uuid[])`,
			`ALTER TABLE finance.expense_bills ENABLE TRIGGER expense_bills_keep`,
		} {
			args := []any{}
			if strings.Contains(sql, "$1") {
				args = append(args, []string{owner.id, editor.id, finance.id})
			}
			if _, err := tx.Exec(bg, sql, args...); err != nil {
				t.Errorf("cleanup: %v", err)
				return
			}
		}
		if _, err := tx.Exec(bg, `WITH s AS (DELETE FROM finance.expense_shares WHERE expense_id IN (SELECT id FROM finance.expenses WHERE vendor_name LIKE $1))
			DELETE FROM finance.expenses WHERE vendor_name LIKE $1`, vendor+"%"); err != nil {
			t.Errorf("cleanup: %v", err)
			return
		}
		if _, err := tx.Exec(bg, `DELETE FROM finance.partners WHERE staff_user_id = ANY($1::uuid[])`, []string{owner.id, editor.id}); err != nil {
			t.Errorf("cleanup: %v", err)
			return
		}
		_ = tx.Commit(bg)
	})

	rev := int(owner.b.get("/v1/partners").json["revision"].(float64))
	e.stepUp(owner, owner.b)
	if r := owner.b.call("PUT", "/v1/partners", map[string]any{"revision": rev, "equal": true,
		"partners": []map[string]any{{"staff_id": owner.id}, {"staff_id": editor.id}}}); r.code != 200 {
		t.Fatalf("set partners: %d %s", r.code, r.body)
	}
	list := editor.b.get("/v1/expenses")
	rev = int(list.json["revision"].(float64))
	cat := list.json["categories"].([]any)[0].(map[string]any)["id"].(string)
	today := time.Now().In(time.FixedZone("IST", 19800)).Format(time.DateOnly)
	body := func(over map[string]any) map[string]any {
		b := map[string]any{"version": 0, "partner_revision": rev, "expense_date": today, "bill_date": "", "vendor_name": vendor,
			"vendor_gstin": "", "bill_number": "", "category_id": cat, "description": "", "payment_mode": "upi", "paid_by": "company",
			"paid_by_partner": "", "taxable_paise": 0, "cgst_paise": 0, "sgst_paise": 0, "igst_paise": 0, "cess_paise": 0, "total_paise": 50000,
			"place_of_supply": "", "reverse_charge": false, "input_credit": "", "split_mode": "shares", "split": []any{}, "notes": "",
			"confirm_duplicate": false}
		for k, v := range over {
			b[k] = v
		}
		return b
	}
	// upload announces, sends and confirms one bill, answering the confirm.
	upload := func(who *person, contentType string, data []byte, name string) *resp {
		t.Helper()
		ticket := who.b.post("/v1/expenses/bills", map[string]any{"content_type": contentType, "size_bytes": len(data)})
		if ticket.code != 201 {
			t.Fatalf("announce a bill: %d %s", ticket.code, ticket.body)
		}
		res := e.send(ticket, data)
		_ = res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("send a bill: %d", res.StatusCode)
		}
		return who.b.post("/v1/expenses/bills/"+ticket.str("id")+"/confirm", map[string]any{"file_name": name})
	}

	if r := viewer.b.post("/v1/expenses/bills", map[string]any{"content_type": "image/png", "size_bytes": 10}); r.code != 403 {
		t.Errorf("a viewer who is not a partner announced a bill: %d", r.code)
	}
	if r := editor.b.post("/v1/expenses/bills", map[string]any{"content_type": "image/heic", "size_bytes": 10}); r.code != 415 || !strings.Contains(r.str("error", "message"), "JPEG or PDF") {
		t.Errorf("HEIC: %d %s", r.code, r.body)
	}
	if r := editor.b.post("/v1/expenses/bills", map[string]any{"content_type": "image/png", "size_bytes": expenses.MaxBillBytes + 1}); r.code != 413 {
		t.Errorf("too large: %d", r.code)
	}

	photo := upload(editor, "image/png", pngBytes(t, 7, 60, 40), "../../Hosting bill.png")
	if photo.code != 200 || photo.str("kind") != "photo" || photo.str("file_name") != "Hosting bill.png" {
		t.Fatalf("confirm a photo: %d %s", photo.code, photo.body)
	}
	billID := photo.str("id")

	// One upload confirmed twice makes one bill: the second finds nothing to confirm.
	twice := editor.b.post("/v1/expenses/bills", map[string]any{"content_type": "image/png", "size_bytes": 10})
	if res := e.send(twice, pngBytes(t, 9, 30, 30)); res.StatusCode == 200 {
		_ = res.Body.Close()
		first := editor.b.post("/v1/expenses/bills/"+twice.str("id")+"/confirm", map[string]any{"file_name": "a.png"})
		if second := editor.b.post("/v1/expenses/bills/"+twice.str("id")+"/confirm", map[string]any{"file_name": "a.png"}); first.code != 200 || second.code != 404 {
			t.Errorf("one upload confirmed twice: %d then %d", first.code, second.code)
		}
	}

	// The owner cannot take the editor's waiting bill.
	if r := owner.b.post("/v1/expenses", body(map[string]any{"add_bills": []string{billID}})); r.code != 422 || r.str("error", "fields", "bills") == "" {
		t.Errorf("someone else's waiting bill: %d %s", r.code, r.body)
	}
	// A save refused (the partners changed under it) keeps the bill waiting; the next save attaches it.
	if r := editor.b.post("/v1/expenses", body(map[string]any{"add_bills": []string{billID}, "partner_revision": rev - 1})); r.code != 409 {
		t.Errorf("a save from before the partners changed: %d %s", r.code, r.body)
	}
	saved := editor.b.post("/v1/expenses", body(map[string]any{"add_bills": []string{billID}}))
	if saved.code != 201 {
		t.Fatalf("save with a bill: %d %s", saved.code, saved.body)
	}
	id := saved.str("id")
	if bills := saved.json["bills"].([]any); len(bills) != 1 || bills[0].(map[string]any)["id"] != billID {
		t.Errorf("bills on the saved expense: %s", saved.body)
	}

	// It streams back for finance with safe headers; a viewer is refused.
	got := finance.b.get("/v1/expenses/" + id + "/bills/" + billID)
	if got.code != 200 || got.header.Get("Content-Type") != "image/jpeg" || got.header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(got.header.Get("Content-Security-Policy"), "sandbox") || !strings.Contains(got.header.Get("Cache-Control"), "no-store") ||
		!strings.Contains(got.header.Get("Content-Disposition"), `filename="bill.jpg"`) || len(got.body) < 100 {
		t.Errorf("stream a bill: %d %v", got.code, got.header)
	}
	if r := viewer.b.get("/v1/expenses/" + id + "/bills/" + billID); r.code != 403 {
		t.Errorf("a viewer opened a bill: %d", r.code)
	}

	// The same file again is pointed out, and a PDF goes in as it is.
	again := upload(finance, "image/png", pngBytes(t, 7, 60, 40), "copy.png")
	if again.code != 200 || again.str("same_as", "expense_id") != id {
		t.Errorf("the same file again: %d %s", again.code, again.body)
	}
	pdf := upload(editor, "application/pdf", []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n"), "invoice.pdf")
	if pdf.code != 200 || pdf.str("kind") != "pdf" {
		t.Fatalf("a PDF: %d %s", pdf.code, pdf.body)
	}
	// A PDF is not sandboxed (Chrome's viewer shows nothing then) but may not be framed, and is never sniffed.
	pdfBill := editor.b.call("PUT", "/v1/expenses/"+id, body(map[string]any{"version": 1, "add_bills": []string{pdf.str("id")}}))
	if pdfBill.code != 200 {
		t.Fatalf("attach the PDF: %d %s", pdfBill.code, pdfBill.body)
	}
	if r := owner.b.get("/v1/expenses/" + id + "/bills/" + pdf.str("id")); r.code != 200 || r.header.Get("Content-Type") != "application/pdf" ||
		r.header.Get("Content-Security-Policy") != "frame-ancestors 'none'" || r.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("open a PDF: %d %v", r.code, r.header)
	}

	// The editor (who added it) swaps the photo for the PDF in one save; the photo stays readable and in the database.
	swap := editor.b.call("PUT", "/v1/expenses/"+id, body(map[string]any{"version": 2, "remove_bills": []string{billID}}))
	if swap.code != 200 || len(swap.json["bills"].([]any)) != 1 || swap.json["bills"].([]any)[0].(map[string]any)["kind"] != "pdf" {
		t.Errorf("swap bills: %d %s", swap.code, swap.body)
	}
	if r := owner.b.get("/v1/expenses/" + id + "/bills/" + billID); r.code != 200 {
		t.Errorf("a bill taken off is no longer readable: %d", r.code)
	}
	if _, err := e.mig.Exec(context.Background(), `DELETE FROM finance.expense_bills WHERE id = $1::uuid`, billID); err == nil {
		t.Error("an attached bill was deleted")
	}
	if n := e.queryInt(`SELECT count(*)::int FROM admin.audit_log WHERE entity = 'expense' AND entity_id = $1 AND after::text LIKE '%invoice.pdf%'`, id); n < 1 {
		t.Errorf("no audit row names the attached bill: %d", n)
	}

	// A bill never attached (finance's copy) is removed by the cleanup job a day later; attached ones stay.
	store, bucket := e.media.Private()
	removed, failed, err := expenses.CleanupBills(context.Background(), dbq.New(e.mig), store, bucket, time.Now().Add(25*time.Hour))
	if err != nil || failed != 0 || removed < 1 {
		t.Errorf("cleanup: removed %d failed %d %v", removed, failed, err)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM finance.expense_bills WHERE id = $1::uuid`, again.str("id")); n != 0 {
		t.Error("a bill never attached survived the cleanup")
	}
	if n := e.queryInt(`SELECT count(*)::int FROM finance.expense_bills WHERE expense_id = $1::uuid`, id); n != 2 {
		t.Errorf("attached bills after the cleanup: %d, want 2", n)
	}
}
