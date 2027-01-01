package app_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// Phase 18, F3b: operations gives barcodes and receives, adjusts and counts stock from the chat, each change asked
// first, and the stock the screens show matches every step.
func TestMCPStockHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	oa := newMCPApp(e)
	oa.connect(c.ops, true)

	product := c.newProduct("stk hat", c.skuPrefix("STK"))
	c.generate(product, []string{"M", "L"}, nil)
	sizes, _ := c.variantIDs(product)
	m, l := sizes[0], sizes[1]
	stock := func(id string) int {
		t.Helper()
		for _, v := range c.product(product).arr("variants") {
			if row := v.(map[string]any); row["id"] == id {
				return int(row["stock_on_hand"].(float64))
			}
		}
		t.Fatalf("size %s is gone", id)
		return 0
	}

	call := func(tool string, args map[string]any) string {
		t.Helper()
		out, isErr := oa.call(oa.access, tool, args)
		if isErr {
			t.Fatalf("%s: %s", tool, out)
		}
		return out
	}
	yes := func(tool string, args map[string]any, want string) string {
		t.Helper()
		prev := call(tool, args)
		if !strings.Contains(prev, want) || !strings.Contains(prev, "confirm_key") {
			t.Fatalf("%s preview, want %q: %s", tool, want, prev)
		}
		args["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
		return call(tool, args)
	}
	refused := func(tool string, args map[string]any, want string) {
		t.Helper()
		if out, isErr := oa.call(oa.access, tool, args); !isErr || !strings.Contains(out, want) {
			t.Fatalf("%s should be refused with %q: %v %s", tool, want, isErr, out)
		}
	}

	// Barcodes: M gets the code printed on it, L NORAVÉ's own; a size with a code is never changed here.
	first := fmt.Sprintf("890%09d", time.Now().UnixNano()%1_000_000_000)
	gs1 := first + string(catalog.CheckDigit(first))
	yes("assign_barcode", map[string]any{"product_id": product, "codes": []any{map[string]any{"variant_id": m, "code": gs1}}}, "M gets "+gs1)
	yes("assign_barcode", map[string]any{"product_id": product, "inhouse": true}, "stk hat, L NORAVÉ's own code")
	refused("assign_barcode", map[string]any{"product_id": product, "inhouse": true}, "has a barcode already")
	if found := call("find_barcode", map[string]any{"code": gs1}); !strings.Contains(found, `"size":"M"`) || !strings.Contains(found, "stk hat") {
		t.Fatalf("find_barcode: %s", found)
	}
	if hist := call("get_barcodes", map[string]any{"variant_id": l}); !strings.Contains(hist, `"kind":"inhouse"`) {
		t.Fatalf("L did not get NORAVÉ's own code: %s", hist)
	}
	if page := call("get_barcodes", map[string]any{"tab": "gs1", "q": gs1}); !strings.Contains(page, gs1) {
		t.Fatalf("get_barcodes gs1: %s", page)
	}
	again := map[string]any{"product_id": product, "inhouse": true, "variant_id": m}
	prev := call("assign_barcode", again)
	again["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
	refused("assign_barcode", again, "")
	refused("assign_barcode", map[string]any{"product_id": product}, "Send codes")
	other := c.newProduct("stk other", c.skuPrefix("STO"))
	refused("assign_barcode", map[string]any{"product_id": other, "inhouse": true, "variant_id": l}, "not a size of this product")

	// Pieces arrive, some are damaged, then a stock take: the product page shows each result.
	yes("receive_stock", map[string]any{"product_id": product, "items": []any{
		map[string]any{"variant_id": m, "quantity": 5}, map[string]any{"variant_id": l, "quantity": 3},
	}}, "Add 8 pieces")
	if stock(m) != 5 || stock(l) != 3 {
		t.Fatalf("received: M %d, L %d", stock(m), stock(l))
	}
	yes("adjust_stock", map[string]any{"product_id": product, "variant_id": m, "mode": "remove", "quantity": 2, "reason": "adjustment", "note": "two damaged in the box"}, "from 5 to 3")
	if stock(m) != 3 {
		t.Fatalf("adjusted: M %d", stock(m))
	}
	refused("adjust_stock", map[string]any{"product_id": product, "variant_id": m, "mode": "remove", "quantity": 10, "reason": "adjustment", "note": "too many"}, "Stock now is 3")
	refused("adjust_stock", map[string]any{"product_id": product, "variant_id": m, "mode": "add", "quantity": 1, "reason": "lost"}, "reason must be")
	refused("adjust_stock", map[string]any{"product_id": product, "variant_id": m, "mode": "subtract", "quantity": 1, "reason": "adjustment", "note": "odd mode"}, "mode must be")
	refused("adjust_stock", map[string]any{"product_id": product, "variant_id": m, "mode": "set", "quantity": 1, "reason": "restock"}, "Restock can only add")
	refused("adjust_stock", map[string]any{"product_id": product, "variant_id": m, "mode": "remove", "quantity": 1, "reason": "adjustment"}, "Send a note")

	yes("count_stock", map[string]any{"items": []any{
		map[string]any{"variant_id": m, "counted": 4, "on_hand": 3}, map[string]any{"variant_id": l, "counted": 3},
	}}, "from 3 to 4")
	if stock(m) != 4 || stock(l) != 3 {
		t.Fatalf("counted: M %d, L %d", stock(m), stock(l))
	}
	refused("count_stock", map[string]any{"items": []any{map[string]any{"variant_id": l, "counted": 3}}}, "nothing to change")
	stale := map[string]any{"items": []any{map[string]any{"variant_id": l, "counted": 1, "on_hand": 99}}}
	prev = call("count_stock", stale)
	stale["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
	refused("count_stock", stale, "")
	if stock(l) != 3 {
		t.Fatalf("a count on old stock changed it: L %d", stock(l))
	}

	// In an owner's app with asking off the change is made at once, with the preview's checks, and a call sent again
	// never adds twice.
	oa = newMCPApp(e)
	oa.connect(c.owner, true)
	conn := c.owner.b.get("/v1/mcp/connections").json["items"].([]any)[0].(map[string]any)["id"].(string)
	e.stepUp(c.owner, c.owner.b)
	mustCode(t, "asking off", c.owner.b.put("/v1/mcp/connections/"+conn+"/ask-first", map[string]any{"ask_first": false}), 200, "")
	came := map[string]any{"product_id": product, "items": []any{map[string]any{"variant_id": l, "quantity": 2}}}
	if out := call("receive_stock", came); strings.Contains(out, "confirm_key") || stock(l) != 5 {
		t.Fatalf("received at once: L %d, %s", stock(l), out)
	}
	if out := call("receive_stock", came); !strings.Contains(out, "already_made") || stock(l) != 5 {
		t.Fatalf("the same call again adds nothing: L %d, %s", stock(l), out)
	}
	came["items"] = []any{map[string]any{"variant_id": l, "quantity": 1}}
	if call("receive_stock", came); stock(l) != 6 {
		t.Fatalf("another delivery is added: L %d", stock(l))
	}
	wrong := map[string]any{"product_id": other, "variant_id": l, "mode": "add", "quantity": 1, "reason": "restock"}
	refused("adjust_stock", wrong, "not a size of this product")
	refused("adjust_stock", wrong, "not a size of this product") // a refusal never holds its claim
	if stock(l) != 6 {
		t.Fatalf("a wrong pairing changed the stock: L %d", stock(l))
	}

	// Who sees what: an editor gives barcodes but never touches stock; a viewer's app has neither.
	ea := newMCPApp(e)
	ea.connect(c.editor, true)
	list := string(ea.rpc(ea.access, "tools/list", "", nil).body)
	if !strings.Contains(list, `"name":"assign_barcode"`) || strings.Contains(list, `"name":"adjust_stock"`) {
		t.Fatal("an editor's tools: assign_barcode yes, adjust_stock no")
	}
	va := newMCPApp(e)
	va.connect(c.viewer, true)
	list = string(va.rpc(va.access, "tools/list", "", nil).body)
	if !strings.Contains(list, `"name":"find_barcode"`) || strings.Contains(list, `"name":"assign_barcode"`) || strings.Contains(list, `"name":"receive_stock"`) {
		t.Fatal("a viewer's tools: find_barcode yes, assign_barcode and receive_stock no")
	}
}
