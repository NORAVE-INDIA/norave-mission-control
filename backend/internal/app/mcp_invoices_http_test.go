package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// Phase 18, F6b1: invoices from the chat. Finance drafts, fixes, issues and emails a test invoice; the buyer's details
// stay out unless asked for (and that is recorded); what cannot happen is refused before asking; the seller details
// change only for the owner, through the Approve page, and keep the signature; an editor sees no invoice tool.
func TestMCPInvoicesHTTP(t *testing.T) {
	e := newEnv(t)
	prefix := e.sellerPrefix()
	fy := gst.FinancialYear(time.Now())
	e.invoiceCleanup(e.snapCounter(prefix, fy))
	owner, finance, editor := e.join(auth.RoleOwner), e.join(auth.RoleFinance), e.join(auth.RoleEditor)
	oa, fa, ea := newMCPApp(e), newMCPApp(e), newMCPApp(e)
	oa.connect(owner, true)
	fa.connect(finance, true)
	ea.connect(editor, true)
	call := func(a *mcpApp, tool string, args map[string]any) string {
		t.Helper()
		out, isErr := a.call(a.access, tool, args)
		if isErr {
			t.Fatalf("%s: %s", tool, out)
		}
		return out
	}
	refused := func(a *mcpApp, tool string, args map[string]any, want string) {
		t.Helper()
		if out, isErr := a.call(a.access, tool, args); !isErr || !strings.Contains(out, want) {
			t.Fatalf("%s should be refused with %q: %v %s", tool, want, isErr, out)
		}
	}
	yes := func(a *mcpApp, tool string, args map[string]any, want string) string {
		t.Helper()
		prev := call(a, tool, args)
		if !strings.Contains(prev, want) || !strings.Contains(prev, "confirm_key") {
			t.Fatalf("%s preview, want %q: %s", tool, want, prev)
		}
		args["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
		return call(a, tool, args)
	}
	tools := func(a *mcpApp) string { return string(a.rpc(a.access, "tools/list", "", nil).body) }

	if l := tools(ea); strings.Contains(l, `"name":"get_invoices"`) || strings.Contains(l, `"name":"get_seller"`) {
		t.Fatal("an editor's app lists invoice tools")
	}
	if l := tools(fa); !strings.Contains(l, `"name":"issue_invoice"`) || strings.Contains(l, `"name":"change_seller_details"`) {
		t.Fatal("finance's tools: issue_invoice yes, change_seller_details no")
	}

	// A draft with its address missing: saved, refused for issue, then fixed with only the address.
	form := e.invoiceForm("Mcp Buyer", "07")
	buyer, email := form["buyer_name"].(string), form["buyer_email"].(string)
	if out := call(fa, "preview_invoice", map[string]any{"fields": form}); !strings.Contains(out, `"total_paise":249900`) {
		t.Fatalf("preview_invoice: %s", out)
	}
	delete(form, "bill_line1")
	draft := call(fa, "save_invoice_draft", map[string]any{"fields": form})
	if strings.Contains(draft, buyer) || strings.Contains(draft, "example.invalid") || !strings.Contains(draft, `"missing"`) {
		t.Fatalf("save_invoice_draft shows the buyer or no missing: %s", draft)
	}
	id := between(draft, `"id":"`, `"`)
	refused(fa, "issue_invoice", map[string]any{"id": id}, "Add the billing address.")
	refused(fa, "save_invoice_draft", map[string]any{"id": id, "fields": map[string]any{"buyer_nickname": "x"}}, "does not have")
	call(fa, "save_invoice_draft", map[string]any{"id": id, "fields": map[string]any{"bill_line1": "12 Test Road"}})
	if e.queryStr(`SELECT buyer_name || ' ' || buyer_email || ' ' || bill_line1 FROM finance.invoices WHERE id = $1`, id) != buyer+" "+email+" 12 Test Road" {
		t.Fatal("a change lost the buyer's details")
	}

	// Read without and with the buyer's details; asking for them is recorded once.
	if out := call(fa, "get_invoices", map[string]any{"id": id}); strings.Contains(out, buyer) || !strings.Contains(out, `"paper_link":"`) || !strings.Contains(out, "/v1/finance/invoices/"+id+"/pdf?view=1") {
		t.Fatalf("get_invoices shows the buyer unasked, or has no paper link: %s", out)
	}
	if out := call(fa, "get_invoices", map[string]any{"id": id, "contact": true}); !strings.Contains(out, `"buyer_name":{"outside_words":"`+buyer+`"}`) {
		t.Fatalf("get_invoices contact: %s", out)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'mcp.contact_shown' AND entity = 'invoice' AND entity_id = $1`, id); n != 1 {
		t.Fatalf("contact shown recorded %d times", n)
	}
	refused(fa, "get_invoices", map[string]any{"q": buyer}, "needs contact true")
	if list := call(fa, "get_invoices", map[string]any{"q": buyer, "contact": true}); !strings.Contains(list, id) {
		t.Fatalf("get_invoices search: %s", list)
	}
	if list := call(fa, "get_invoices", map[string]any{"status": "draft", "size": 100}); strings.Contains(list, buyer) || strings.Contains(list, `"bill_city":"`) {
		t.Fatalf("get_invoices list shows the buyer or an unquoted city: %s", list)
	}

	// Issue, asked first with its number and money; issuing again is refused; then emailed to the buyer, asked first.
	issued := yes(fa, "issue_invoice", map[string]any{"id": id}, "as the next invoice of the series ("+prefix)
	if !strings.Contains(issued, `"status":"issued"`) || strings.Contains(issued, buyer) {
		t.Fatalf("issue_invoice: %s", issued)
	}
	refused(fa, "issue_invoice", map[string]any{"id": id}, "Only a draft is issued")
	refused(fa, "discard_invoice_draft", map[string]any{"id": id}, "cancelled on its page")
	e.mailer.set(true, nil)
	sent := e.mailer.count()
	yes(fa, "email_invoice", map[string]any{"id": id}, "to t•••@example.invalid")
	if e.mailer.count() != sent+1 || e.mailer.sent[sent].To != email {
		t.Fatalf("email_invoice sent %d, to %q", e.mailer.count()-sent, e.mailer.sent[len(e.mailer.sent)-1].To)
	}

	// A second draft discarded, asked first.
	other := between(call(fa, "save_invoice_draft", map[string]any{"fields": e.invoiceForm("Mcp Spare", "07")}), `"id":"`, `"`)
	yes(fa, "discard_invoice_draft", map[string]any{"id": other}, "Discard the draft invoice (₹2,499)")
	if e.queryStr(`SELECT status FROM finance.invoices WHERE id = $1`, other) != "discarded" {
		t.Fatal("the draft was not discarded")
	}

	if out := call(fa, "gst_returns", map[string]any{"month": time.Now().In(istZone).Format("2006-01")}); !strings.Contains(out, `"gstr3b"`) {
		t.Fatalf("gst_returns: %s", out)
	}
	if out := call(fa, "get_seller", nil); !strings.Contains(out, `"next_number"`) || !strings.Contains(out, `"eway"`) {
		t.Fatalf("get_seller: %s", out)
	}

	// The seller details: the owner only, through the Approve page; the signature stays.
	sig := e.queryStr(`SELECT signature_id::text FROM finance.seller_profiles ORDER BY version DESC LIMIT 1`)
	e.resetSellerFooter(owner)
	refused(oa, "change_seller_details", map[string]any{"changes": map[string]any{"signature_id": sig}}, "is not changed here")
	refused(oa, "change_seller_details", map[string]any{"changes": map[string]any{"pincode": "1411"}}, "would not save")
	footer := "test-" + e.run + " made by hand"
	args := map[string]any{"changes": map[string]any{"footer": footer}}
	ask := call(oa, "change_seller_details", args)
	key := between(ask, `"confirm_key":"`, `"`)
	if !strings.Contains(ask, "/approve#") || !strings.Contains(owner.b.post("/v1/mcp/approvals/check", map[string]string{"key": key}).str("action"), `footer from`) {
		t.Fatalf("change_seller_details asks: %s", ask)
	}
	args["confirm_key"] = key
	e.stepUp(owner, owner.b)
	mustCode(t, "approve", owner.b.post("/v1/mcp/approvals/approve", map[string]string{"key": key}), 200, "")
	call(oa, "change_seller_details", args)
	if got := e.queryStr(`SELECT footer || ' ' || signature_id::text FROM finance.seller_profiles ORDER BY version DESC LIMIT 1`); got != footer+" "+sig {
		t.Fatalf("seller after the change: %q", got)
	}
}
