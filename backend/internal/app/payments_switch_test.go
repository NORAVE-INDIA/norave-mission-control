package app_test

import (
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// freeRazorpay skips when an earlier run left the test copy's rows behind, so a test never builds on them.
func freeRazorpay(e *env) {
	e.t.Helper()
	if e.queryInt(`SELECT (SELECT count(*) FROM vault.items WHERE integration_key LIKE 'test\_razorpay.%')
		+ (SELECT count(*) FROM vault.store_secrets WHERE name LIKE 'test\_razorpay\_%')`) != 0 {
		e.t.Skip("Leftover test Razorpay rows are on the dev database; remove them first")
	}
}

func engineOf(r *resp) any { return r.json["engine"] }

// The payments switch (S9a): owners and admins switch between the simulator and Razorpay test, only owners
// turn on real payments, every Razorpay position needs keys of its own kind, and a key of the other kind
// cannot be saved while the switch uses Razorpay. Viewers are refused on the route.
func TestPaymentsSwitch(t *testing.T) {
	e := newEnv(t)
	freeRazorpay(e)
	o, admin, viewer := e.join(auth.RoleOwner), e.join(auth.RoleAdmin), e.join(auth.RoleViewer)
	const path = "/v1/integrations/razorpay/payments"
	put := func(p *person, engine string) *resp {
		return p.b.call("PUT", path, map[string]any{"engine": engine})
	}

	if r := o.b.get(path); r.code != 200 || engineOf(r) != "simulator" || r.json["key_mode"] != "" {
		t.Fatalf("nothing saved reads as the simulator: %d %s", r.code, r.body)
	}
	if r := viewer.b.get(path); r.code != 403 {
		t.Fatalf("viewer reads the switch: %d", r.code)
	}
	if r := put(viewer, "simulator"); r.code != 403 {
		t.Fatalf("viewer switches: %d", r.code)
	}
	if r := put(o, "razorpay_test"); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("switch without a fresh code: %d %s", r.code, r.body)
	}
	e.stepUp(o, o.b)
	e.stepUp(admin, admin.b)
	if r := put(o, "razorpay_test"); r.code != 409 || r.errCode() != "RAZORPAY_KEYS_MISSING" {
		t.Fatalf("test without keys: %d %s", r.code, r.body)
	}
	if r := put(o, "made_up"); r.code != 400 {
		t.Fatalf("unknown position: %d %s", r.code, r.body)
	}

	save := func(fields map[string]string) *resp {
		return o.b.call("PUT", "/v1/integrations/"+testRazorpay, map[string]any{"fields": fields})
	}
	if r := save(map[string]string{"key_id": "abc" + e.run}); r.code != 400 {
		t.Fatalf("a key ID of the wrong shape is refused on the copy too: %d %s", r.code, r.body)
	}
	if r := save(map[string]string{"key_id": "rzp_test_" + e.run, "key_secret": "secret" + e.run}); r.code != 200 {
		t.Fatalf("save test keys: %d %s", r.code, r.body)
	}
	if r := put(o, "razorpay_live"); r.code != 409 || r.errCode() != "RAZORPAY_KEYS_MISMATCH" {
		t.Fatalf("live with test keys: %d %s", r.code, r.body)
	}
	if r := put(admin, "razorpay_test"); r.code != 200 || engineOf(r) != "razorpay_test" || r.json["key_mode"] != "test" {
		t.Fatalf("admin to test: %d %s", r.code, r.body)
	}
	// The store reads the position from its own row, encrypted for the store.
	if e.queryInt(`SELECT count(*) FROM vault.store_secrets WHERE name = 'test_razorpay_payments_engine' AND updated_by = $1::uuid`, admin.id) != 1 {
		t.Fatal("the switch row was not written for the store")
	}
	if e.queryInt(`SELECT count(*) FROM vault.store_secrets WHERE name = 'payments_engine' AND updated_by = ANY($1::uuid[])`, []string{o.id, admin.id}) != 0 {
		t.Fatal("a test moved the real switch")
	}
	if r := save(map[string]string{"key_id": "rzp_live_" + e.run}); r.code != 409 || r.errCode() != "PAYMENTS_SWITCH_IN_USE" {
		t.Fatalf("live key while test is on: %d %s", r.code, r.body)
	}
	if r := put(admin, "simulator"); r.code != 200 || engineOf(r) != "simulator" {
		t.Fatalf("admin back to the simulator: %d %s", r.code, r.body)
	}
	if r := save(map[string]string{"key_id": "rzp_live_" + e.run}); r.code != 200 {
		t.Fatalf("live key with the simulator on: %d %s", r.code, r.body)
	}
	if r := put(admin, "razorpay_live"); r.code != 403 || r.errCode() != "FORBIDDEN" {
		t.Fatalf("admin turns on real payments: %d %s", r.code, r.body)
	}
	if r := put(o, "razorpay_live"); r.code != 200 || engineOf(r) != "razorpay_live" || r.json["key_mode"] != "live" {
		t.Fatalf("owner to live: %d %s", r.code, r.body)
	}
	if r := put(admin, "simulator"); r.code != 403 {
		t.Fatalf("admin turns real payments off: %d %s", r.code, r.body)
	}
	if r := put(o, "razorpay_live"); r.code != 200 {
		t.Fatalf("same position again: %d %s", r.code, r.body)
	}
	if r := put(o, "simulator"); r.code != 200 || engineOf(r) != "simulator" {
		t.Fatalf("owner off live: %d %s", r.code, r.body)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'payments.switched' AND entity_id = $1 AND actor_id = ANY($2::uuid[])`, testRazorpay, []string{o.id, admin.id}); n != 4 {
		t.Fatalf("each real move is in the audit log once, got %d", n)
	}
}

// A switch saved by a Mission Control with another key (local and staging share the development database) reads as
// the simulator, never live, so the card loads and keys can be saved; setting it again writes it with this key.
func TestPaymentsSwitchSavedWithAnotherKey(t *testing.T) {
	e := newEnv(t)
	freeRazorpay(e)
	o := e.join(auth.RoleOwner)
	e.exec(`INSERT INTO vault.store_secrets (name, ciphertext, nonce, key_version, updated_by)
		VALUES ('test_razorpay_payments_engine', '\x00112233445566778899aabbccddeeff00'::bytea, '\x00112233445566778899aabb'::bytea, 1, $1::uuid)`, o.id)
	const path = "/v1/integrations/razorpay/payments"
	if r := o.b.get(path); r.code != 200 || engineOf(r) != "simulator" {
		t.Fatalf("an unreadable switch must read as the simulator: %d %s", r.code, r.body)
	}
	e.stepUp(o, o.b)
	if r := o.b.call("PUT", "/v1/integrations/"+testRazorpay, map[string]any{"fields": map[string]string{"key_id": "rzp_test_" + e.run, "key_secret": "secret" + e.run}}); r.code != 200 {
		t.Fatalf("keys save over an unreadable switch: %d %s", r.code, r.body)
	}
	if r := o.b.call("PUT", path, map[string]any{"engine": "simulator"}); r.code != 200 || engineOf(r) != "simulator" {
		t.Fatalf("setting the switch again: %d %s", r.code, r.body)
	}
	if r := o.b.get(path); r.code != 200 || engineOf(r) != "simulator" {
		t.Fatalf("the switch reads after it was set again: %d %s", r.code, r.body)
	}
}
