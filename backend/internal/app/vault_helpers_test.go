package app_test

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/app"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
)

// fakeTester stands in for Cloudflare's siteverify: a secret containing
// "wrong" is rejected, one containing "down" is inconclusive, anything else is accepted.
type fakeTester struct{}

func (fakeTester) Test(_ context.Context, values map[string]string) (integrations.Outcome, error) {
	secret := values["secret_key"]
	switch {
	case strings.Contains(secret, "down"):
		return integrations.Outcome{Message: "We could not get an answer from Cloudflare. Please try again in a moment."}, nil
	case strings.Contains(secret, "wrong"):
		return integrations.Outcome{Message: "Cloudflare says the secret key is wrong.", Conclusive: true}, nil
	}
	return integrations.Outcome{OK: true, Message: "Cloudflare accepted the secret key.", Conclusive: true}, nil
}

// offEnv is the same app wired without the Vault keys.
type offEnv struct {
	e *env
	h http.Handler
}

// withoutVaultKeys wires a second router from the same settings with both Vault keys removed.
func (e *env) withoutVaultKeys() *offEnv {
	cfg := e.cfg
	cfg.VaultMasterKey, cfg.StoreSecretsKey = nil, nil
	deps := httpapi.Deps{
		Env: cfg.Env, Version: "test", RateLimitPerMin: 100000, RequestTimeout: 20 * time.Second, DB: e.pg, Started: time.Now(),
	}
	app.Wire(&deps, app.Params{Config: cfg, Pool: e.pg, Pinger: e.pg, Started: time.Now(), Version: "test", Turnstile: fakeTurnstile{}, Now: e.clk.Now, TestTurnstileKey: testTurnstile})
	return &offEnv{e: e, h: httpapi.NewRouter(deps)}
}

// as returns a browser for the same person that talks to the router without keys.
func (o *offEnv) as(p *person) *browser {
	p.b.mu.Lock()
	defer p.b.mu.Unlock()
	cookies := map[string]string{}
	for k, v := range p.b.cookies {
		cookies[k] = v
	}
	return &browser{e: o.e, cookies: cookies, csrf: p.b.csrf, ip: p.b.ip, h: o.h}
}
