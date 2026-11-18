package app_test

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// freeTurnstile skips the test when the test only Turnstile copy has leftover rows
// on the dev database. The tests use the integration key test_turnstile, so they
// never touch the real Turnstile settings that sign in reads.
func freeTurnstile(e *env) {
	e.t.Helper()
	n := e.queryInt(`SELECT (SELECT count(*) FROM vault.items WHERE integration_key LIKE 'test_turnstile.%')
		+ (SELECT count(*) FROM vault.store_secrets WHERE name LIKE 'test\_turnstile\_%')
		+ (SELECT count(*) FROM vault.integration_tests WHERE integration_key = 'test_turnstile')`)
	if n != 0 {
		e.t.Skip("Turnstile settings are saved on the dev database, these tests would overwrite them")
	}
}

func fieldOf(r *resp, integration, field string) map[string]any {
	for _, it := range r.json["items"].([]any) {
		m := it.(map[string]any)
		if m["key"] != integration {
			continue
		}
		for _, f := range m["fields"].([]any) {
			if fm := f.(map[string]any); fm["key"] == field {
				return fm
			}
		}
	}
	return nil
}

func integrationOf(r *resp, key string) map[string]any {
	for _, it := range r.json["items"].([]any) {
		if m := it.(map[string]any); m["key"] == key {
			return m
		}
	}
	return nil
}

func TestIntegrationsAdminViewsButOnlyOwnersSave(t *testing.T) {
	e := newEnv(t)
	freeTurnstile(e)
	admin := e.join(auth.RoleAdmin)
	e.stepUp(admin, admin.b)

	list := admin.b.get("/v1/integrations")
	if list.code != 200 {
		t.Fatalf("admin list: %d %s", list.code, list.body)
	}
	keys := []string{}
	for _, it := range list.json["items"].([]any) {
		keys = append(keys, it.(map[string]any)["key"].(string))
	}
	if strings.Join(keys, ",") != "turnstile,google_signin,razorpay,shiprocket,resend,gmail,amazon,google_places,test_turnstile,test_razorpay" {
		t.Fatalf("integrations: %v", keys)
	}
	if tr := integrationOf(list, "test_turnstile"); tr["status"] != "live" || tr["store_uses"] != true || tr["last_tested_at"] != nil {
		t.Fatalf("turnstile: %v", tr)
	}
	if rz := integrationOf(list, "razorpay"); rz["status"] != "live" || rz["available_in_step"] != nil {
		t.Fatalf("razorpay: %v", rz)
	}
	if f := fieldOf(list, "test_turnstile", "secret_key"); f["secret"] != true || f["set"] != false {
		t.Fatalf("secret field: %v", f)
	}

	if r := admin.b.call("PUT", "/v1/integrations/test_turnstile", map[string]any{"fields": map[string]string{"site_key": "x"}}); r.code != 403 || r.errCode() != "FORBIDDEN" {
		t.Fatalf("admin save: %d %s", r.code, r.body)
	}
	if r := admin.b.post("/v1/integrations/test_turnstile/test", nil); r.code != 403 || r.errCode() != "FORBIDDEN" {
		t.Fatalf("admin test: %d %s", r.code, r.body)
	}
	viewer := e.join(auth.RoleViewer)
	if r := viewer.b.get("/v1/integrations"); r.code != 403 {
		t.Fatalf("viewer list: %d", r.code)
	}
	if e.queryInt(`SELECT count(*) FROM vault.items WHERE integration_key LIKE 'test_turnstile.%'`) != 0 {
		t.Fatal("a refused save must not write")
	}
}

func TestIntegrationsSaveTestAndStoreSecrets(t *testing.T) {
	e := newEnv(t)
	freeTurnstile(e)
	o := e.join(auth.RoleOwner)
	site, secret := "0x4AAA"+e.run+"SITE", "0x4AAA"+e.run+"SECRETabcd"

	save := func(fields map[string]string) *resp {
		return o.b.call("PUT", "/v1/integrations/test_turnstile", map[string]any{"fields": fields})
	}
	if r := save(map[string]string{"site_key": site, "secret_key": secret}); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("save without step up: %d %s", r.code, r.body)
	}
	e.stepUp(o, o.b)
	r := save(map[string]string{"site_key": site, "secret_key": secret})
	if r.code != 200 {
		t.Fatalf("save: %d %s", r.code, r.body)
	}
	noValue(t, "save", r, secret)
	var secretField, siteField map[string]any
	for _, f := range r.json["fields"].([]any) {
		switch f.(map[string]any)["key"] {
		case "secret_key":
			secretField = f.(map[string]any)
		case "site_key":
			siteField = f.(map[string]any)
		}
	}
	if secretField["set"] != true || secretField["hint"] != "abcd" || secretField["value"] != nil {
		t.Fatalf("secret field after save: %v", secretField)
	}
	if siteField["set"] != true || siteField["value"] != site {
		t.Fatalf("public field after save: %v", siteField)
	}

	// Vault rows exist, are encrypted and are not records.
	if e.queryInt(`SELECT count(*) FROM vault.items WHERE kind = 'integration' AND integration_key IN ('test_turnstile.site_key','test_turnstile.secret_key') AND created_by = $1::uuid`, o.id) != 2 {
		t.Fatal("two integration rows expected")
	}
	var ct []byte
	if err := e.mig.QueryRow(context.Background(), `SELECT value_ciphertext FROM vault.items WHERE integration_key = 'test_turnstile.secret_key'`).Scan(&ct); err != nil || bytes.Contains(ct, []byte(secret)) {
		t.Fatalf("secret must be encrypted at rest: %v", err)
	}
	vl := o.b.get("/v1/vault")
	if bytes.Contains(vl.body, []byte("Cloudflare Turnstile")) {
		t.Fatalf("integration rows must not show in the Vault list: %s", vl.body)
	}
	var itemID string
	if err := e.mig.QueryRow(context.Background(), `SELECT id::text FROM vault.items WHERE integration_key = 'test_turnstile.secret_key'`).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	e.stepUp(o, o.b)
	for name, rr := range map[string]*resp{
		"reveal": o.b.post("/v1/vault/"+itemID+"/reveal", nil),
		"patch":  o.b.patch("/v1/vault/"+itemID, map[string]string{"name": "renamed"}),
		"delete": o.b.del("/v1/vault/" + itemID),
	} {
		if rr.code != 404 {
			t.Errorf("%s of an integration row through /vault: %d %s", name, rr.code, rr.body)
		}
	}

	// The store secrets are written and the store's key opens them.
	for name, want := range map[string]string{"test_turnstile_site_key": site, "test_turnstile_secret_key": secret} {
		var sc, nonce []byte
		if err := e.mig.QueryRow(context.Background(), `SELECT ciphertext, nonce FROM vault.store_secrets WHERE name = $1`, name).Scan(&sc, &nonce); err != nil {
			t.Fatalf("store secret %s: %v", name, err)
		}
		got, err := crypto.OpenStoreSecret(e.cfg.StoreSecretsKey, name, sc, nonce)
		if err != nil || string(got) != want {
			t.Fatalf("store secret %s: %q %v", name, got, err)
		}
	}

	// An empty value keeps what is saved.
	site2 := site + "2"
	if r := save(map[string]string{"site_key": site2, "secret_key": ""}); r.code != 200 {
		t.Fatalf("partial save: %d %s", r.code, r.body)
	}
	var sc, nonce []byte
	_ = e.mig.QueryRow(context.Background(), `SELECT ciphertext, nonce FROM vault.store_secrets WHERE name = 'test_turnstile_secret_key'`).Scan(&sc, &nonce)
	if got, err := crypto.OpenStoreSecret(e.cfg.StoreSecretsKey, "test_turnstile_secret_key", sc, nonce); err != nil || string(got) != secret {
		t.Fatalf("the secret must be kept: %q %v", got, err)
	}

	// Validation.
	if r := save(map[string]string{"secret_key": "has space"}); r.code != 400 || r.errCode() != "VALIDATION" || r.str("error", "fields", "secret_key") == "" {
		t.Fatalf("spaces: %d %s", r.code, r.body)
	}
	if r := save(map[string]string{"nope": "x"}); r.code != 400 {
		t.Fatalf("unknown field: %d", r.code)
	}
	if r := save(map[string]string{"secret_key": strings.Repeat("a", 9000)}); r.code != 413 || r.errCode() != "VALUE_TOO_LARGE" {
		t.Fatalf("too large: %d", r.code)
	}

	// Testing records the result and shows in the list.
	tr := o.b.post("/v1/integrations/test_turnstile/test", nil)
	if tr.code != 200 || tr.json["ok"] != true || tr.str("message") != "Cloudflare accepted the secret key." {
		t.Fatalf("test: %d %s", tr.code, tr.body)
	}
	list := o.b.get("/v1/integrations")
	if it := integrationOf(list, "test_turnstile"); it["last_test_ok"] != true || it["last_tested_at"] == nil {
		t.Fatalf("last test not recorded: %v", it)
	}
	// Cloudflare refuses a wrong secret at save time: nothing is written, the last test stays.
	e.stepUp(o, o.b)
	wrongKey := "0x4AAA" + e.run + "wrong-key"
	rej := save(map[string]string{"secret_key": wrongKey})
	if rej.code != 422 || rej.errCode() != "TURNSTILE_SECRET_REJECTED" || rej.str("error", "message") != "Cloudflare says this secret key is wrong, so it was not saved." {
		t.Fatalf("save wrong key: %d %s", rej.code, rej.body)
	}
	_ = e.mig.QueryRow(context.Background(), `SELECT ciphertext, nonce FROM vault.store_secrets WHERE name = 'test_turnstile_secret_key'`).Scan(&sc, &nonce)
	if got, err := crypto.OpenStoreSecret(e.cfg.StoreSecretsKey, "test_turnstile_secret_key", sc, nonce); err != nil || string(got) != secret {
		t.Fatalf("a refused secret must leave the saved one alone: %q %v", got, err)
	}
	if it := integrationOf(o.b.get("/v1/integrations"), "test_turnstile"); it["last_test_ok"] != true {
		t.Fatalf("a refused save must not clear the last test: %v", it)
	}
	// A wrong key that got in some other way still tests as failed and is recorded.
	e.sealTurnstileSecret(wrongKey)
	bad := o.b.post("/v1/integrations/test_turnstile/test", nil)
	if bad.code != 200 || bad.json["ok"] != false || bad.str("message") != "Cloudflare says the secret key is wrong." {
		t.Fatalf("wrong key test: %d %s", bad.code, bad.body)
	}
	if it := integrationOf(o.b.get("/v1/integrations"), "test_turnstile"); it["last_test_ok"] != false {
		t.Fatalf("failed test not recorded: %v", it)
	}
	e.stepUp(o, o.b)
	if r := save(map[string]string{"secret_key": "0x4AAA" + e.run + "down-key"}); r.code != 200 {
		t.Fatalf("no answer from Cloudflare must still save: %d %s", r.code, r.body)
	}
	if d := o.b.post("/v1/integrations/test_turnstile/test", nil); d.code != 200 || d.json["ok"] != false {
		t.Fatalf("inconclusive test: %d %s", d.code, d.body)
	}
	if it := integrationOf(o.b.get("/v1/integrations"), "test_turnstile"); it["last_tested_at"] != nil {
		t.Fatalf("an unreachable Cloudflare records nothing: %v", it)
	}

	// Audited, without the keys.
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'integration.saved' AND entity_id = 'test_turnstile' AND actor_id = $1::uuid`, o.id) < 3 {
		t.Fatal("saves must be audited")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE actor_id = $1::uuid AND ("after"::text LIKE '%' || $2 || '%' OR "after"::text LIKE '%' || $3 || '%')`, o.id, secret, site) != 0 {
		t.Fatal("no audit row may hold a key")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'integration.tested' AND actor_id = $1::uuid`, o.id) != 2 {
		t.Fatal("conclusive tests must be audited")
	}
}

func TestIntegrationsNotYetAvailableAndUnknown(t *testing.T) {
	e := newEnv(t)
	o := e.owner()
	// Razorpay is live since S9a: a key ID of the wrong shape is refused before anything is written. Tests
	// never save a good Razorpay key, so the real rows stay the owner's.
	if r := o.b.call("PUT", "/v1/integrations/razorpay", map[string]any{"fields": map[string]string{"key_id": "abc123"}}); r.code != 400 || !strings.Contains(string(r.body), "rzp_test_") {
		t.Errorf("save razorpay with a bad key ID: %d %s", r.code, r.body)
	}
	for _, key := range []string{"shiprocket"} {
		r := o.b.call("PUT", "/v1/integrations/"+key, map[string]any{"fields": map[string]string{"api_key": "x"}})
		if r.code != 409 || r.errCode() != "NOT_YET_AVAILABLE" {
			t.Errorf("save %s: %d %s", key, r.code, r.body)
		}
		if r := o.b.post("/v1/integrations/"+key+"/test", nil); r.code != 409 || r.errCode() != "NOT_YET_AVAILABLE" {
			t.Errorf("test %s: %d %s", key, r.code, r.body)
		}
	}
	if r := o.b.call("PUT", "/v1/integrations/nope", map[string]any{"fields": map[string]string{"a": "b"}}); r.code != 404 {
		t.Fatalf("unknown integration: %d", r.code)
	}
	if e.queryInt(`SELECT count(*) FROM vault.items WHERE integration_key LIKE 'razorpay.%' OR integration_key LIKE 'shiprocket.%'`) != 0 {
		t.Fatal("later integrations must not write")
	}
}

func TestAuthConfigIsPublicAndUsesTheVaultSiteKey(t *testing.T) {
	e := newEnv(t)
	freeTurnstile(e)
	anon := e.newBrowser()
	r := anon.get("/v1/auth/config")
	if r.code != 200 || r.str("turnstile_site_key") != e.cfg.TurnstileSiteKey || e.cfg.TurnstileSiteKey == "" {
		t.Fatalf("config without Vault key: %d %s (want %q)", r.code, r.body, e.cfg.TurnstileSiteKey)
	}
	if !strings.Contains(r.header.Get("Cache-Control"), "no-store") {
		t.Fatalf("Cache-Control = %q", r.header.Get("Cache-Control"))
	}
	if len(r.json) != 1 {
		t.Fatalf("only the site key may be public: %s", r.body)
	}
	o := e.owner()
	site := "0x4AAA" + e.run + "VAULTSITE"
	if s := o.b.call("PUT", "/v1/integrations/test_turnstile", map[string]any{"fields": map[string]string{"site_key": site}}); s.code != 200 {
		t.Fatalf("save: %d %s", s.code, s.body)
	}
	if r := anon.get("/v1/auth/config"); r.str("turnstile_site_key") != e.cfg.TurnstileSiteKey {
		t.Fatalf("a site key alone must not be used, the pair needs both: %s", r.body)
	}
	e.stepUp(o, o.b)
	if s := o.b.call("PUT", "/v1/integrations/test_turnstile", map[string]any{"fields": map[string]string{"secret_key": "0x4AAA" + e.run + "SECRETabcd"}}); s.code != 200 {
		t.Fatalf("save secret: %d %s", s.code, s.body)
	}
	if r := anon.get("/v1/auth/config"); r.str("turnstile_site_key") != site {
		t.Fatalf("the saved site key must be returned at once: %s", r.body)
	}
}

// realTurnstileState is a fingerprint of the real Turnstile rows (the ones sign in reads).
func realTurnstileState(e *env) string {
	e.t.Helper()
	var state string
	err := e.mig.QueryRow(context.Background(), `SELECT
		(SELECT count(*) || '/' || coalesce(max(updated_at)::text, '') FROM vault.items WHERE integration_key IN ('turnstile.site_key', 'turnstile.secret_key'))
		|| ' ' || (SELECT count(*) || '/' || coalesce(max(updated_at)::text, '') FROM vault.store_secrets WHERE name IN ('turnstile_site_key', 'turnstile_secret_key'))
		|| ' ' || (SELECT count(*) FROM vault.integration_tests WHERE integration_key = 'turnstile')`).Scan(&state)
	if err != nil {
		e.t.Fatal(err)
	}
	return state
}

// A test that saved a fake pair under the real key would break sign in for everyone
// while it ran (seen once: sign in answered 503). Saving and testing through the
// test only integration must leave the real rows exactly as they were.
func TestIntegrationTestsNeverWriteTheRealTurnstileRows(t *testing.T) {
	e := newEnv(t)
	freeTurnstile(e)
	before := realTurnstileState(e)
	o := e.owner()
	e.saveTurnstile(o, map[string]string{"site_key": "0x4AAA" + e.run + "SITEKEY", "secret_key": "0x4AAA" + e.run + "SECRETabcd"})
	if r := o.b.post("/v1/integrations/test_turnstile/test", nil); r.code != 200 {
		t.Fatalf("test: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM vault.items WHERE integration_key LIKE 'test\_turnstile.%'`) != 2 {
		t.Fatal("the save must have gone to the test only rows")
	}
	if after := realTurnstileState(e); after != before {
		t.Fatalf("the real Turnstile rows changed during a test: %q became %q", before, after)
	}
}

// TestPurgeLeftoverRealTurnstileRows removes the real Turnstile rows that earlier test runs
// left on the dev database with fake values. No real Turnstile key has ever been saved, so
// both Vault rows and both store secrets are deleted. It runs only on request:
// NORAVE_PURGE_TURNSTILE=1 together with NORAVE_DB_TESTS=1.
func TestPurgeLeftoverRealTurnstileRows(t *testing.T) {
	if os.Getenv("NORAVE_PURGE_TURNSTILE") != "1" {
		t.Skip("set NORAVE_PURGE_TURNSTILE=1 (with NORAVE_DB_TESTS=1) to delete the leftover fake Turnstile rows once")
	}
	e := newEnv(t)
	e.exec(`DELETE FROM vault.items WHERE integration_key IN ('turnstile.site_key', 'turnstile.secret_key')`)
	e.exec(`DELETE FROM vault.store_secrets WHERE name IN ('turnstile_site_key', 'turnstile_secret_key')`)
	e.exec(`DELETE FROM vault.integration_tests WHERE integration_key = 'turnstile'`)
	if n := e.queryInt(`SELECT (SELECT count(*) FROM vault.items WHERE integration_key IN ('turnstile.site_key', 'turnstile.secret_key'))
		+ (SELECT count(*) FROM vault.store_secrets WHERE name IN ('turnstile_site_key', 'turnstile_secret_key'))`); n != 0 {
		t.Fatalf("%d real Turnstile rows are still there", n)
	}
}
