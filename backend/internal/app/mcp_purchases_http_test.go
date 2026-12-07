package app_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Phase 18, F6b3b: vendors, BIS licences and purchase orders from the chat. An editor sees none of it; operations
// read and bring pieces in but change nothing else; finance adds and changes vendors, licences and orders, each change
// at the version read; making a vendor from a lead needs Leads rights too. Ordering footwear from a maker with no BIS
// licence is refused until the person says to order anyway; more pieces than ordered likewise.
func TestMCPPurchasesHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	hat := c.newProduct("mcp po hat", c.skuPrefix("MPH"))
	e.exec(`UPDATE catalog.products SET hsn_code = '6505' WHERE id = $1::uuid`, hat) // not footwear
	c.generate(hat, []string{"M", "L"}, nil)
	ids, _ := c.variantIDs(hat)
	boot := c.newProduct("mcp po boot", c.skuPrefix("MPB")) // no HSN, so footwear: BIS is asked
	c.generate(boot, []string{"8"}, nil)
	bootIDs, _ := c.variantIDs(boot)
	t.Cleanup(func() {
		bg := context.Background()
		for _, q := range []string{
			`DELETE FROM finance.purchase_order_receipts WHERE po_id IN (SELECT p.id FROM finance.purchase_orders p JOIN finance.vendors v ON v.id = p.vendor_id WHERE v.name LIKE $1)`,
			`UPDATE finance.purchase_orders SET state = 'draft', end_reason = NULL, ended_at = NULL WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.purchase_order_lines WHERE po_id IN (SELECT p.id FROM finance.purchase_orders p JOIN finance.vendors v ON v.id = p.vendor_id WHERE v.name LIKE $1)`,
			`DELETE FROM finance.purchase_orders WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.variant_costs WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.vendor_licences WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.vendors WHERE name LIKE $1`,
			`DELETE FROM ops.leads WHERE name LIKE $1`,
		} {
			if _, err := e.mig.Exec(bg, q, e.prefix+"%"); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})

	oa, fa, opa, ea := newMCPApp(e), newMCPApp(e), newMCPApp(e), newMCPApp(e)
	oa.connect(c.owner, true)
	fa.connect(c.finance, true)
	opa.connect(c.ops, true)
	ea.connect(c.editor, true)
	tools := func(a *mcpApp) string { return string(a.rpc(a.access, "tools/list", "", nil).body) }
	if l := tools(ea); strings.Contains(l, `"name":"get_vendors"`) || strings.Contains(l, `"name":"get_purchase_orders"`) {
		t.Fatal("an editor who is not a partner lists vendor or purchase order tools")
	}
	if l := tools(opa); !strings.Contains(l, `"name":"receive_purchase_order"`) || strings.Contains(l, `"name":"save_vendor"`) || strings.Contains(l, `"name":"save_purchase_order"`) {
		t.Fatal("operations read and receive, and change no vendor or order")
	}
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
	confirmed := func(a *mcpApp, tool string, args map[string]any, want string) (string, bool) {
		t.Helper()
		prev := call(a, tool, args)
		if !strings.Contains(prev, want) || !strings.Contains(prev, "confirm_key") {
			t.Fatalf("%s preview, want %q: %s", tool, want, prev)
		}
		args["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
		return a.call(a.access, tool, args)
	}
	yes := func(a *mcpApp, tool string, args map[string]any, want string) string {
		t.Helper()
		out, isErr := confirmed(a, tool, args, want)
		if isErr {
			t.Fatalf("%s: %s", tool, out)
		}
		return out
	}
	ver := func(table, id string) int {
		return e.queryInt(`SELECT version FROM finance.`+table+` WHERE id = $1::uuid`, id)
	}

	// A vendor, then a change at the version read.
	tannery := c.name("MCP Tannery")
	refused(fa, "save_vendor", map[string]any{"fields": map[string]any{"name": tannery, "mood": "x"}}, "does not have")
	made := yes(fa, "save_vendor", map[string]any{"fields": map[string]any{"name": tannery, "makes": "Hats"}}, "Add the vendor "+tannery)
	vid := between(made, `"id":"`, `"`)
	refused(fa, "save_vendor", map[string]any{"id": vid, "version": ver("vendors", vid) + 1, "fields": map[string]any{"notes": "x"}}, "Someone saved this since")
	yes(fa, "save_vendor", map[string]any{"id": vid, "version": ver("vendors", vid), "fields": map[string]any{"notes": "Answers on WhatsApp"}}, "Change the vendor "+tannery+": notes")
	if e.queryStr(`SELECT makes FROM finance.vendors WHERE id = $1::uuid`, vid) != "Hats" {
		t.Fatal("a change keeps what was not sent")
	}
	if out := call(opa, "get_vendors", map[string]any{"q": tannery}); !strings.Contains(out, tannery) {
		t.Fatalf("operations read vendors: %s", out)
	}

	// From a lead: owners, with Leads rights; finance is refused.
	maker := c.name("MCP Lead Cobbler")
	call(oa, "save_lead", map[string]any{"name": maker, "kind": "supplier", "phone": fmt.Sprintf("+91 9%09d", time.Now().UnixNano()%1_000_000_000)})
	leadID := e.queryStr(`SELECT id::text FROM ops.leads WHERE name = $1`, maker)
	if _, isErr := fa.call(fa.access, "vendor_from_lead", map[string]any{"lead_id": leadID}); !isErr {
		t.Fatal("finance makes no vendor from a lead")
	}
	cobbler := between(yes(oa, "vendor_from_lead", map[string]any{"lead_id": leadID}, maker+`\", with its name`), `"id":"`, `"`)

	// A BIS licence with its file inline, changed, then a mistaken one removed.
	file := call(fa, "upload_licence_file", map[string]any{"content_type": "image/jpeg", "data_base64": base64.StdEncoding.EncodeToString(jpegBytes(t, 5, 60, 40))})
	token := between(file, `"file_token":"`, `"`)
	refused(fa, "save_licence", map[string]any{"vendor_id": vid, "fields": map[string]any{"number": "x", "file_token": "../etc"}}, "file_token is the id")
	number := fmt.Sprintf("CM/L %07d", time.Now().UnixNano()%10_000_000)
	yes(fa, "save_licence", map[string]any{"vendor_id": vid, "fields": map[string]any{"number": number, "standard": "IS 17043", "covers": "Leather boots",
		"valid_from": c.day(-30), "valid_until": c.day(200), "file_token": token, "file_name": "licence.jpg"}}, "Add the BIS licence")
	lic := e.queryStr(`SELECT id::text FROM finance.vendor_licences WHERE vendor_id = $1::uuid`, vid)
	if one := call(fa, "get_vendors", map[string]any{"view": "one", "id": vid}); !strings.Contains(one, "/licences/"+lic+"/file") {
		t.Fatalf("a licence file comes with its link: %s", one)
	}
	yes(fa, "save_licence", map[string]any{"vendor_id": vid, "id": lic, "version": ver("vendor_licences", lic), "fields": map[string]any{"valid_until": c.day(300)}}, "Change the BIS licence")
	refused(fa, "remove_licence", map[string]any{"vendor_id": vid, "id": lic, "version": ver("vendor_licences", lic) - 1}, "Someone saved this since")

	// A draft order, changed, sent, part received, more than ordered only when said, then closed short.
	line := func(v string, n, paise int) map[string]any {
		return map[string]any{"variant_id": v, "quantity": n, "price_paise": paise}
	}
	draft := yes(fa, "save_purchase_order", map[string]any{"fields": map[string]any{"vendor_id": vid, "expected_on": c.day(10),
		"lines": []any{line(ids[0], 10, 40000), line(ids[1], 5, 40000)}}}, "2 sizes, 15 pieces, ₹6,000 before GST")
	po := between(draft, `"id":"`, `"`)
	yes(fa, "save_purchase_order", map[string]any{"id": po, "version": ver("purchase_orders", po), "fields": map[string]any{"note": "First run"}}, "Change the draft PO-")
	if n := e.queryInt(`SELECT count(*) FROM finance.purchase_order_lines WHERE po_id = $1::uuid`, po); n != 2 {
		t.Fatalf("a note change keeps the lines: %d", n)
	}
	refused(fa, "set_purchase_order_state", map[string]any{"id": po, "action": "order"}, "Send version")
	yes(fa, "set_purchase_order_state", map[string]any{"id": po, "version": ver("purchase_orders", po), "action": "order"}, "to the maker: 15 pieces")
	refused(fa, "set_purchase_order_state", map[string]any{"id": po, "version": ver("purchase_orders", po), "action": "order"}, "already sent")
	refused(fa, "save_purchase_order", map[string]any{"id": po, "version": ver("purchase_orders", po), "fields": map[string]any{"note": "x"}}, "no longer changes")
	refused(fa, "receive_purchase_order", map[string]any{"id": po, "lines": []any{map[string]any{"variant_id": ids[0], "quantity": 4}}}, "Only owners, admins and operations")
	stock := func(v string) int {
		return e.queryInt(`SELECT stock_on_hand FROM catalog.variants WHERE id = $1::uuid`, v)
	}
	before := stock(ids[0])
	yes(opa, "receive_purchase_order", map[string]any{"id": po, "lines": []any{map[string]any{"variant_id": ids[0], "quantity": 4}}}, "Bring into stock on PO-")
	if stock(ids[0]) != before+4 {
		t.Fatalf("4 pieces in: %d, was %d", stock(ids[0]), before)
	}
	refused(opa, "receive_purchase_order", map[string]any{"id": po, "lines": []any{map[string]any{"variant_id": ids[1], "quantity": 7}}}, "Only 5 more")
	yes(opa, "receive_purchase_order", map[string]any{"id": po, "over": true, "lines": []any{map[string]any{"variant_id": ids[1], "quantity": 7}}}, "7 of ")
	refused(fa, "set_purchase_order_state", map[string]any{"id": po, "version": ver("purchase_orders", po), "action": "cancel", "reason": "x"}, "close it short instead")
	refused(fa, "set_purchase_order_state", map[string]any{"id": po, "version": ver("purchase_orders", po), "action": "close_short"}, "Send reason")
	yes(fa, "set_purchase_order_state", map[string]any{"id": po, "version": ver("purchase_orders", po), "action": "close_short", "reason": "The maker ran out"}, "short with 11 of 15 pieces in")
	if st := e.queryStr(`SELECT state FROM finance.purchase_orders WHERE id = $1::uuid`, po); st != "closed_short" {
		t.Fatalf("closed short: %s", st)
	}

	// Footwear from the maker made from a lead, with no licence: refused until the person says to order anyway.
	bootPO := between(yes(fa, "save_purchase_order", map[string]any{"fields": map[string]any{"vendor_id": cobbler, "expected_on": c.day(20),
		"lines": []any{line(bootIDs[0], 6, 90000)}}}, "1 size, 6 pieces"), `"id":"`, `"`)
	if out, isErr := confirmed(fa, "set_purchase_order_state", map[string]any{"id": bootPO, "version": ver("purchase_orders", bootPO), "action": "order"}, "no BIS licence in force"); !isErr || !strings.Contains(out, "Order anyway") {
		t.Fatalf("footwear with no licence asks first: %v %s", isErr, out)
	}
	yes(fa, "set_purchase_order_state", map[string]any{"id": bootPO, "version": ver("purchase_orders", bootPO), "action": "order", "bis_ok": true}, "to the maker: 6 pieces")

	// A draft cancelled with its reason; the licence typed by mistake removed.
	spare := between(yes(fa, "save_purchase_order", map[string]any{"fields": map[string]any{"vendor_id": vid, "lines": []any{line(ids[0], 1, 40000)}}}, "1 size"), `"id":"`, `"`)
	refused(fa, "set_purchase_order_state", map[string]any{"id": spare, "version": ver("purchase_orders", spare), "action": "order"}, "Give the day the maker said")
	yes(fa, "set_purchase_order_state", map[string]any{"id": spare, "version": ver("purchase_orders", spare), "action": "cancel", "reason": "Made by mistake"}, "Cancel PO-")
	yes(fa, "remove_licence", map[string]any{"vendor_id": vid, "id": lic, "version": ver("vendor_licences", lic)}, "Remove the BIS licence "+number)
	if out := call(opa, "get_purchase_orders", map[string]any{"vendor": vid}); !strings.Contains(out, "closed_short") || strings.Contains(out, "price_paise\":4") {
		t.Fatalf("operations list orders without prices: %s", out)
	}
}
