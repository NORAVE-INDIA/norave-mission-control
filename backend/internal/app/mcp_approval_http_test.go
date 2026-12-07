package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Phase 18, F3a: a step the screens guard with a fresh code runs only after the same member approves it on the
// Approve page with their code: once, within its time, never for anyone else, and a no stops it.
func TestMCPApprovalsHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	owner := c.owner
	oa := newMCPApp(e)
	oa.connect(owner, true)

	product, sizes := c.readyProduct("appr")
	mustCode(t, "give the sizes NORAVÉ's own codes", owner.b.post("/v1/products/"+product+"/barcodes/inhouse", map[string]any{}), 200, "")
	size := sizes[0]
	current := func() string {
		t.Helper()
		for _, it := range owner.b.get("/v1/variants/" + size + "/barcodes").arr("items") {
			if m := it.(map[string]any); m["status"] == "active" {
				return m["code"].(string)
			}
		}
		return ""
	}
	before := current()
	if before == "" {
		t.Fatal("the size has no barcode")
	}
	args := func(key string) map[string]any {
		a := map[string]any{"variant_id": size, "reason": "printed_wrong", "last4": before[len(before)-4:], "inhouse": true}
		if key != "" {
			a["confirm_key"] = key
		}
		return a
	}
	page := func(path, key string) *resp {
		return owner.b.post("/v1/mcp/approvals/"+path, map[string]string{"key": key})
	}

	// The first call changes nothing and gives the page; trying again before approving still changes nothing.
	out, isErr := oa.call(oa.access, "change_barcode", args(""))
	if isErr || !strings.Contains(out, "/approve#") || !strings.Contains(out, "appr hat") || !strings.Contains(out, "Labels printed with the old code stop matching") {
		t.Fatalf("ask: %v %s", isErr, out)
	}
	key := between(out, `"confirm_key":"`, `"`)
	if out, isErr := oa.call(oa.access, "change_barcode", args(key)); isErr || !strings.Contains(out, "Not approved yet") || current() != before {
		t.Fatalf("before approving: %v %s", isErr, out)
	}

	// Nobody else opens it, not even another owner.
	other := e.join(auth.RoleOwner)
	mustCode(t, "another member's check", other.b.post("/v1/mcp/approvals/check", map[string]string{"key": key}), 404, "APPROVAL_NOT_OPEN")

	// The member sees the step; approving asks their fresh code.
	chk := page("check", key)
	mustCode(t, "check", chk, 200, "")
	if chk.str("state") != "waiting" || chk.str("app") == "" || !strings.Contains(chk.str("action"), "appr hat") {
		t.Fatalf("the page: %s", chk.body)
	}
	e.clk.Advance(auth.StepUpWindow + time.Second) // the code given on the Connect page is no longer fresh
	mustCode(t, "approve without a fresh code", page("approve", key), 403, "STEP_UP_REQUIRED")
	e.stepUp(owner, owner.b)
	mustCode(t, "approve", page("approve", key), 200, "")
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE actor_id = $1::uuid AND action = 'mcp.approval_approved'`, owner.id) != 1 {
		t.Fatal("the approval is not in the audit log")
	}
	if page("check", key).str("state") != "approved" {
		t.Fatal("the page does not show it approved")
	}

	// Now the call runs, once: a repeat answers the first result and changes nothing more.
	done, isErr := oa.call(oa.access, "change_barcode", args(key))
	after := current()
	if isErr || after == before || after == "" {
		t.Fatalf("approved change: %v %s", isErr, done)
	}
	if again, isErr := oa.call(oa.access, "change_barcode", args(key)); isErr || again != done || current() != after {
		t.Fatalf("a repeat acts twice: %v %s", isErr, again)
	}
	if page("check", key).str("state") != "done" {
		t.Fatal("the page does not show it done")
	}
	mustCode(t, "approve twice", page("approve", key), 404, "APPROVAL_NOT_OPEN")

	// Inputs other than the ones approved never run on its key.
	before = after
	out, _ = oa.call(oa.access, "change_barcode", args(""))
	key2 := between(out, `"confirm_key":"`, `"`)
	e.stepUp(owner, owner.b)
	mustCode(t, "approve the second", page("approve", key2), 200, "")
	swapped := args(key2)
	swapped["reason"] = "other"
	if _, isErr := oa.call(oa.access, "change_barcode", swapped); !isErr || current() != after {
		t.Fatal("changed inputs ran on an approval")
	}

	// An approval counts as a fresh code only as long as a fresh code lasts.
	e.clk.Advance(auth.StepUpWindow + time.Minute)
	if out, isErr := oa.call(oa.access, "change_barcode", args(key2)); !isErr || current() != after {
		t.Fatalf("an old approval still runs: %s", out)
	}
	if page("check", key2).str("state") != "expired" {
		t.Fatal("the page still shows an approval that no longer works as approved")
	}

	// A no on the page stops it at once.
	out, _ = oa.call(oa.access, "change_barcode", args(""))
	key3 := between(out, `"confirm_key":"`, `"`)
	mustCode(t, "cancel", page("cancel", key3), 200, "")
	if _, isErr := oa.call(oa.access, "change_barcode", args(key3)); !isErr || current() != after {
		t.Fatal("a cancelled approval ran")
	}
	if page("check", key3).str("state") != "expired" {
		t.Fatal("the page does not show a cancelled approval as closed")
	}

	// An app that opens pages itself gets the page as an "input required" answer; a decline there changes nothing.
	oa.caps = map[string]any{"elicitation": map[string]any{"url": map[string]any{}}}
	link := oa.rpc(oa.access, "tools/call", "change_barcode", map[string]any{"name": "change_barcode", "arguments": args("")})
	res, _ := link.json["result"].(map[string]any)
	state, _ := res["requestState"].(string)
	if res["resultType"] != "input_required" || state == "" || !strings.Contains(string(link.body), `"mode":"url"`) || !strings.Contains(string(link.body), "/approve#") {
		t.Fatalf("url elicitation: %s", link.body)
	}
	declined := oa.rpc(oa.access, "tools/call", "change_barcode", map[string]any{"name": "change_barcode", "arguments": args(""), "requestState": state,
		"inputResponses": map[string]any{"approve": map[string]any{"action": "decline"}}})
	oa.caps = nil
	if !strings.Contains(string(declined.body), "did not approve") || current() != after {
		t.Fatalf("a decline: %s", declined.body)
	}
	if page("check", state).str("state") != "expired" {
		t.Fatal("a no in the app leaves its page open to approve")
	}

	// A change with nothing to change to is refused before anything is stored.
	empty := args("")
	delete(empty, "inhouse")
	if out, isErr := oa.call(oa.access, "change_barcode", empty); !isErr || !strings.Contains(out, "Say what the size gets instead") {
		t.Fatalf("an empty change: %v %s", isErr, out)
	}

	// An editor may not change a barcode once set: their app does not even list the tool.
	ea := newMCPApp(e)
	ea.connect(c.editor, true)
	if strings.Contains(string(ea.rpc(ea.access, "tools/list", "", nil).body), `"name":"change_barcode"`) {
		t.Fatal("an editor's app lists change_barcode")
	}
}
