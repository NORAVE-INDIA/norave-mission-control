// Package app wires the domain packages into the router: who must be signed
// in, which routes are public, and which permission each protected route needs.
// cmd/api and the end to end tests both use it, so the tests exercise the
// real wiring.
package app

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/system"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/team"
)

// Params is what the wiring needs.
type Params struct {
	Config  config.Config
	Pool    *pgxpool.Pool
	Pinger  httpapi.Pinger
	Started time.Time
	Version string
	// Turnstile is the sign in bot check. Nil uses Cloudflare with the configured secret.
	Turnstile auth.Turnstile
	// Now is the clock. Nil is time.Now.
	Now func() time.Time
	// Media is the media library service. Nil means media storage is not set
	// up, and the media routes answer 503.
	Media *media.Service
}

// Wire connects sign in, the team, the audit log and the system card to deps.
// Everything under /v1 needs a session except sign in, the invite endpoints and
// the session probe.
func Wire(deps *httpapi.Deps, p Params) {
	cfg := p.Config
	ts := p.Turnstile
	if ts == nil {
		ts = auth.Cloudflare{Secret: cfg.TurnstileSecret}
	}
	authSvc := auth.NewService(p.Pool, auth.Settings{
		PublicBaseURL: cfg.PublicBaseURL, SessionSecret: cfg.SessionSecret, TOTPKey: cfg.TOTPKey, Dev: cfg.IsDev(),
	}, ts, p.Now)
	teamSvc := team.NewService(p.Pool, cfg.PublicBaseURL, cfg.IsDev(), p.Now)
	chain := auth.NewChain(authSvc, cfg.SessionSecret, cfg.PublicBaseURL)
	deps.LongTimeout, deps.LongRoute = media.LongTimeout, media.IsLongRoute

	deps.V1Chain = append([]func(http.Handler) http.Handler{audit.Middleware}, chain.Middlewares()...)
	deps.RequireAuth = auth.RequireAuth
	deps.MountPublic = func(r chi.Router) { auth.PublicRoutes(r, authSvc) }
	deps.Mount = func(r chi.Router) {
		auth.ProtectedRoutes(r, authSvc)
		team.Routes(r, teamSvc, auth.RequireStepUp(authSvc.Now))
		audit.Routes(r, dbq.New(p.Pool), auth.Require(auth.PermAuditView))
		media.Routes(r, p.Media)
		r.Group(func(r chi.Router) {
			r.Use(auth.Require(auth.PermSystemView))
			system.Routes(r, system.Info{Version: p.Version, Env: cfg.Env, Started: p.Started, DB: p.Pinger})
		})
	}
}
