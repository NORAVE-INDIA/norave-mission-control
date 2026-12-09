package app_test

import (
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestCampaignDiscountHTTP (15h): a campaign names a redeem code from Discounts. A code that is off, unknown or badly
// formed is refused; a working one rides on the email button (?code=) in the preview; switched off since, it stays
// named on the campaign as off, a save keeps it, and the button goes without it. The audit log names the code.
func TestCampaignDiscountHTTP(t *testing.T) {
	p := newPeopleEnv(t)
	e := p.e
	owner, editor := e.join(auth.RoleOwner), e.join(auth.RoleEditor)
	seed := func(code string, active bool) string {
		t.Helper()
		var id string
		if err := e.mig.QueryRow(ctxBackground(), `INSERT INTO catalog.discount_codes (code, kind, value, active, created_by_name, updated_by_name)
			VALUES ($1, 'percent', 1000, $2, 'Test', 'Test') RETURNING id::text`, code, active).Scan(&id); err != nil {
			t.Fatalf("seed a code: %v", err)
		}
		return id
	}
	run := strings.ToUpper(randHex(4))
	on, off := seed("TEST-ON-"+run, true), seed("TEST-OFF-"+run, false)
	t.Cleanup(func() { e.exec(`DELETE FROM catalog.discount_codes WHERE id = ANY($1::uuid[])`, []string{on, off}) })
	t.Cleanup(func() { e.exec(`DELETE FROM content.campaigns WHERE title LIKE $1::text || '%'`, e.prefix) })

	title := e.prefix + "Coded"
	r := editor.b.post("/v1/campaigns", map[string]any{"title": title, "discount_id": off})
	if r.code != 422 || r.field("discount_id") == "" {
		t.Errorf("a switched off code: %d %s", r.code, r.body)
	}
	mustCode(t, "unknown code", editor.b.post("/v1/campaigns", map[string]any{"title": title, "discount_id": "0193b6e0-0000-7000-8000-00000000dead"}), 422, "VALIDATION")
	e.exec(`UPDATE catalog.discount_codes SET batch_size = 5 WHERE id = $1::uuid`, off)
	e.exec(`UPDATE catalog.discount_codes SET active = true WHERE id = $1::uuid`, off)
	mustCode(t, "a batch offer", editor.b.post("/v1/campaigns", map[string]any{"title": title, "discount_id": off}), 422, "VALIDATION")
	mustCode(t, "not an id", editor.b.post("/v1/campaigns", map[string]any{"title": title, "discount_id": "TEST-ON"}), 422, "VALIDATION")

	r = editor.b.post("/v1/campaigns", map[string]any{"title": title, "discount_id": on})
	mustCode(t, "make with a code", r, 201, "")
	id := r.str("id")
	if r.str("discount", "code") != "TEST-ON-"+run || r.str("discount", "state") != "on" || !boolAt(r, "discount", "works") {
		t.Fatalf("campaign discount: %s", r.body)
	}
	if got := e.queryStr(`SELECT after->>'discount_code' FROM admin.audit_log WHERE entity_id = $1 AND action = 'campaign.created'`, id); got != "TEST-ON-"+run {
		t.Errorf("audit discount_code = %q", got)
	}

	preview := func(want string) {
		t.Helper()
		before := len(e.fake.messageCalls())
		mustCode(t, "preview", owner.b.post("/v1/campaigns/"+id+"/emails/preview", map[string]any{"subject": "Hi", "body": "Hello", "button_label": "See", "button_path": "/shop"}), 200, "")
		calls := e.fake.messageCalls()
		if len(calls) != before+1 || !strings.Contains(calls[before], `"button_path":"`+want+`"`) {
			t.Errorf("the preview's button went as %v, want %s", calls[before:], want)
		}
	}
	preview("/shop?code=TEST-ON-" + run)

	// An email whose button would pass the store's limit once the code is added is turned down on its address.
	r = editor.b.post("/v1/campaigns/"+id+"/emails", map[string]any{"subject": "Hi", "body": "Hello", "button_label": "See", "button_path": "/" + strings.Repeat("a", 290)})
	mustCode(t, "too long with the code", r, 422, "VALIDATION")
	if !strings.Contains(string(r.body), "too long") {
		t.Errorf("the address was not named: %s", r.body)
	}

	// Switched off in Discounts: the campaign still names it, as off, and a save keeps it; the button goes without.
	e.exec(`UPDATE catalog.discount_codes SET active = false WHERE id = $1::uuid`, on)
	r = editor.b.get("/v1/campaigns/" + id)
	if r.str("discount", "state") != "off" || boolAt(r, "discount", "works") {
		t.Errorf("switched off code: %s", r.body)
	}
	r = editor.b.put("/v1/campaigns/"+id, map[string]any{"version": 1, "title": title + " again", "discount_id": on})
	mustCode(t, "save keeps an old code", r, 200, "")
	if r.str("discount", "id") != on {
		t.Errorf("the code was dropped: %s", r.body)
	}
	preview("/shop")

	// Cleared: no discount.
	r = editor.b.put("/v1/campaigns/"+id, map[string]any{"version": 2, "title": title + " again"})
	mustCode(t, "clear the code", r, 200, "")
	if !strings.Contains(string(r.body), `"discount":null`) {
		t.Errorf("cleared discount: %s", r.body)
	}
}
