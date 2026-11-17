package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/app"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// saveTurnstile saves the given Turnstile settings as the owner.
func (e *env) saveTurnstile(o *person, fields map[string]string) {
	e.t.Helper()
	e.stepUp(o, o.b)
	if r := o.b.call("PUT", "/v1/integrations/test_turnstile", map[string]any{"fields": fields}); r.code != 200 {
		e.t.Fatalf("save turnstile: %d %s", r.code, r.body)
	}
}

// sealTurnstileSecret writes a secret straight into the Vault row, the way a value
// that Cloudflare would have refused could get there without the API.
func (e *env) sealTurnstileSecret(value string) {
	e.t.Helper()
	var id, name string
	if err := e.mig.QueryRow(context.Background(), `SELECT id::text, name FROM vault.items WHERE integration_key = 'test_turnstile.secret_key'`).Scan(&id, &name); err != nil {
		e.t.Fatal(err)
	}
	sealed, err := crypto.SealItem(e.cfg.VaultMasterKey, id, name, []byte(value), nil)
	if err != nil {
		e.t.Fatal(err)
	}
	e.exec(`UPDATE vault.items SET value_ciphertext = $2, value_nonce = $3, wrapped_key = $4, wrapped_key_nonce = $5 WHERE id = $1::uuid`,
		id, sealed.ValueCiphertext, sealed.ValueNonce, sealed.WrappedKey, sealed.WrappedKeyNonce)
}

func TestTurnstileSecretFromTheVaultIsCachedSixtySeconds(t *testing.T) {
	e := newEnv(t)
	freeTurnstile(e)
	o := e.owner()
	site := "0x4AAA" + e.run + "SITEKEY"
	save := func(secret string) {
		t.Helper()
		e.saveTurnstile(o, map[string]string{"site_key": site, "secret_key": secret})
	}
	// A reader of its own, like the sign in of another instance, so saving does not refresh it.
	reader := integrations.NewTurnstileSecrets(e.pg, e.cfg.VaultMasterKey, e.clk.Now).UseIntegration(testTurnstile)
	ctx := context.Background()
	if got, err := reader.Secret(ctx); got != "" || err != nil {
		t.Fatalf("nothing saved: %q %v", got, err)
	}
	first := "0x4AAA" + e.run + "firstsecret"
	save(first)
	reader.Refresh()
	if got, err := reader.Secret(ctx); got != first || err != nil {
		t.Fatalf("Vault secret: %q %v", got, err)
	}
	second := "0x4AAA" + e.run + "secondsecret"
	save(second)
	if got, _ := reader.Secret(ctx); got != first {
		t.Fatalf("right after saving, this reader still has the cached secret, got %q", got)
	}
	reader.Refresh()
	if got, _ := reader.Secret(ctx); got != second {
		t.Fatalf("after Refresh the new secret is read, got %q", got)
	}
	// Change the row behind the reader's back, with the test clock standing still.
	changed := "0x4AAA" + e.run + "changedsecret"
	e.sealTurnstileSecret(changed)
	e.clk.Advance(59 * time.Second)
	if got, _ := reader.Secret(ctx); got != second {
		t.Fatalf("at 59 seconds the cached secret is still used, got %q", got)
	}
	e.clk.Advance(2 * time.Second)
	if got, _ := reader.Secret(ctx); got != changed {
		t.Fatalf("after 60 seconds the Vault is read again, got %q", got)
	}
	third := "0x4AAA" + e.run + "thirdsecret"
	save(third)
	reader.Refresh()
	if got, _ := reader.Secret(ctx); got != third {
		t.Fatalf("Refresh reads again at once, got %q", got)
	}
}

func TestTurnstileVaultPairNeedsBothKeys(t *testing.T) {
	e := newEnv(t)
	freeTurnstile(e)
	o := e.owner()
	reader := integrations.NewTurnstileSecrets(e.pg, e.cfg.VaultMasterKey, e.clk.Now).UseIntegration(testTurnstile)
	ctx := context.Background()

	e.saveTurnstile(o, map[string]string{"secret_key": "0x4AAA" + e.run + "onlysecret"})
	reader.Refresh()
	if got, err := reader.Secret(ctx); got != "" || err != nil {
		t.Fatalf("a secret without a site key must not be used, got %q %v", got, err)
	}
	if got := reader.SiteKey(ctx); got != "" {
		t.Fatalf("no site key saved: %q", got)
	}
	e.saveTurnstile(o, map[string]string{"site_key": "0x4AAA" + e.run + "SITE"})
	reader.Refresh()
	if got, err := reader.Secret(ctx); got == "" || err != nil {
		t.Fatalf("with both saved the Vault pair is used: %q %v", got, err)
	}
}

func TestSignInFailsClosedWhenASavedTurnstileKeyCannotBeRead(t *testing.T) {
	e := newEnv(t)
	freeTurnstile(e)
	o := e.owner()
	e.saveTurnstile(o, map[string]string{"site_key": "0x4AAA" + e.run + "SITE", "secret_key": "0x4AAA" + e.run + "SECRETabcd"})
	// A different master key makes the saved row unreadable. This router is its own
	// instance, so it has nothing cached.
	cfg := e.cfg
	cfg.VaultMasterKey = append([]byte(nil), e.cfg.VaultMasterKey...)
	cfg.VaultMasterKey[0] ^= 0xff
	deps := httpapi.Deps{
		Env: cfg.Env, Version: "test", RateLimitPerMin: 100000, RequestTimeout: 20 * time.Second, DB: e.pg, Started: time.Now(),
	}
	app.Wire(&deps, app.Params{Config: cfg, Pool: e.pg, Pinger: e.pg, Started: time.Now(), Version: "test", Now: e.clk.Now, TestTurnstileKey: testTurnstile})
	b := e.newBrowser()
	b.h = httpapi.NewRouter(deps)
	// The real Cloudflare check runs here, but it stops before any outside call.
	r := b.post("/v1/auth/login", map[string]string{"email": o.email, "password": testPassword, "turnstile_token": "token"})
	if r.code != 503 || r.errCode() != "TURNSTILE_UNAVAILABLE" {
		t.Fatalf("an unreadable saved secret must refuse sign in: %d %s", r.code, r.body)
	}
	if r.str("error", "message") == "" {
		t.Fatalf("plain message expected: %s", r.body)
	}
}
