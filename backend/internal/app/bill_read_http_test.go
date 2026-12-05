package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/billread"
)

// fakeBillReader stands in for Groq in every test app (harness_test.go); this file's test sets what it answers.
type fakeBillReader struct {
	ready bool
	raw   billread.Raw
	err   error
	calls int
}

func (f *fakeBillReader) Ready(context.Context) bool { return f.ready }

func (f *fakeBillReader) Read(_ context.Context, jpeg []byte, categories []string) (billread.Raw, error) {
	f.calls++
	if len(jpeg) < 2 || jpeg[0] != 0xff || jpeg[1] != 0xd8 || len(categories) == 0 {
		return billread.Raw{}, billread.ErrUnreadable
	}
	return f.raw, f.err
}

var billFake = &fakeBillReader{}

// Phase 9e2: Scan a bill. A partner reads their own waiting photo and gets checked fields (a wrong GSTIN dropped, the
// category matched to its id); someone else's bill is not theirs to read; a viewer is refused; a PDF is kept but not
// read; a busy Groq says so; Scan a bill is offered only with a key.
func TestBillReadHTTP(t *testing.T) {
	e := newEnv(t)
	owner, editor, finance, viewer := e.join(auth.RoleOwner), e.join(auth.RoleEditor), e.join(auth.RoleFinance), e.join(auth.RoleViewer)
	bg := context.Background()
	t.Cleanup(func() {
		*billFake = fakeBillReader{}
		if _, err := e.mig.Exec(bg, `DELETE FROM finance.expense_bills WHERE uploaded_by = ANY($1::uuid[]) AND expense_id IS NULL`, []string{owner.id, editor.id, finance.id}); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		if _, err := e.mig.Exec(bg, `DELETE FROM finance.partners WHERE staff_user_id = ANY($1::uuid[])`, []string{owner.id, editor.id}); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	rev := int(owner.b.get("/v1/partners").json["revision"].(float64))
	e.stepUp(owner, owner.b)
	if r := owner.b.call("PUT", "/v1/partners", map[string]any{"revision": rev, "equal": true,
		"partners": []map[string]any{{"staff_id": owner.id}, {"staff_id": editor.id}}}); r.code != 200 {
		t.Fatalf("set partners: %d %s", r.code, r.body)
	}
	upload := func(who *person, contentType string, data []byte, name string) string {
		t.Helper()
		ticket := who.b.post("/v1/expenses/bills", map[string]any{"content_type": contentType, "size_bytes": len(data)})
		if ticket.code != 201 {
			t.Fatalf("announce a bill: %d %s", ticket.code, ticket.body)
		}
		res := e.send(ticket, data)
		_ = res.Body.Close()
		c := who.b.post("/v1/expenses/bills/"+ticket.str("id")+"/confirm", map[string]any{"file_name": name})
		if c.code != 200 {
			t.Fatalf("confirm a bill: %d %s", c.code, c.body)
		}
		return c.str("id")
	}

	billFake.ready = false
	if editor.b.get("/v1/expenses").json["scan_ready"] != false {
		t.Errorf("Scan a bill offered without a key")
	}
	billFake.ready = true
	list := editor.b.get("/v1/expenses")
	if list.json["scan_ready"] != true {
		t.Errorf("Scan a bill not offered with a key")
	}
	soft := ""
	for _, c := range list.json["categories"].([]any) {
		if m := c.(map[string]any); m["name"] == "Software and tools" {
			soft = m["id"].(string)
		}
	}
	day := time.Now().In(time.FixedZone("IST", 19800))
	billFake.raw = billread.Raw{VendorName: " Amazon Web Services ", VendorGSTIN: "27AAPFU0939F1ZX", Total: "2,950.00", BillDate: day.Format("02/01/2006"),
		Category: "Software and tools"}

	photo := upload(editor, "image/png", pngBytes(t, 3, 80, 60), "aws.png")
	r := editor.b.post("/v1/expenses/bills/"+photo+"/read", map[string]any{})
	if r.code != 200 || r.str("vendor_name") != "Amazon Web Services" || r.json["total_paise"] != float64(295000) || r.str("vendor_gstin") != "" ||
		r.str("category_id") != soft || r.str("bill_date") != day.Format(time.DateOnly) {
		t.Fatalf("read a photo: %d %s", r.code, r.body)
	}
	if r := finance.b.post("/v1/expenses/bills/"+photo+"/read", map[string]any{}); r.code != 404 {
		t.Errorf("someone else's waiting bill was read: %d %s", r.code, r.body)
	}
	if r := viewer.b.post("/v1/expenses/bills/"+photo+"/read", map[string]any{}); r.code != 403 {
		t.Errorf("a viewer read a bill: %d", r.code)
	}
	pdf := upload(editor, "application/pdf", []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n"), "invoice.pdf")
	if r := editor.b.post("/v1/expenses/bills/"+pdf+"/read", map[string]any{}); r.code != 422 || !strings.Contains(r.str("error", "message"), "photo or screenshot") {
		t.Errorf("a PDF: %d %s", r.code, r.body)
	}
	billFake.err = billread.ErrBusy
	if r := editor.b.post("/v1/expenses/bills/"+photo+"/read", map[string]any{}); r.code != 503 || !strings.Contains(r.str("error", "message"), "Try again in a minute") {
		t.Errorf("Groq busy: %d %s", r.code, r.body)
	}
}
