package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

// Pinger is what the readiness check needs from the database pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps is everything the router needs. A nil DB means no DATABASE_URL is set.
type Deps struct {
	Env             string
	Version         string
	CORSOrigins     []string
	RateLimitPerMin int
	RequestTimeout  time.Duration
	// LongTimeout and LongRoute give the few routes that do heavy work (image
	// processing) more time than RequestTimeout. Both must be set to take effect.
	LongTimeout time.Duration
	LongRoute   func(*http.Request) bool
	DB          Pinger
	Started     time.Time
	// OriginSecret switches on the origin lock (see originLock). Empty in development.
	OriginSecret string
	// V1Chain runs on every /v1 request, in order: origin check, session, CSRF.
	V1Chain []func(http.Handler) http.Handler
	// RequireAuth guards everything in Mount. Left nil it refuses every
	// request, so a route can never be reached without a session by mistake.
	RequireAuth func(http.Handler) http.Handler
	// MountPublic adds the few /v1 routes that need no session (sign in, invites).
	MountPublic func(r chi.Router)
	// Mount adds the domain routes under /v1. All of them need a session.
	Mount func(r chi.Router)
	// MountRoot adds the few routes outside /v1 that carry their own credentials instead of the session cookie: MCP
	// (a bearer token) and its OAuth token endpoint and metadata (Phase 18).
	MountRoot func(r chi.Router)
}

// NewRouter builds the chain in the order from CLAUDE.md: request ID, logger
// and recover (one middleware), origin lock, security headers, CORS, body
// limit, timeout, rate limit. Health checks sit before the rate limit so the
// keep warm ping is never refused.
func NewRouter(d Deps) http.Handler {
	logging.PanicBody = func(w http.ResponseWriter, requestID string) {
		JSON(w, http.StatusInternalServerError, ErrorBody{Error: ErrorDetail{
			Code: "INTERNAL", Message: "Something went wrong on our side. Please try again.", RequestID: requestID,
		}})
	}
	r := chi.NewRouter()
	r.Use(logging.Middleware)
	r.Use(originLock(d.OriginSecret))
	r.Use(securityHeaders(d.Env != "development"))
	r.Use(corsHandler(d.CORSOrigins))
	r.Use(bodyLimit)
	r.Use(requestTimeout(d.RequestTimeout, d.LongTimeout, d.LongRoute))

	h := health{db: d.DB, version: d.Version, started: d.Started, cache: &readyCache{}}
	// Not /healthz: Google's front end in front of Cloud Run answers that path
	// itself with a 404, so it never reaches us.
	r.Get("/health", h.live)
	r.Head("/health", h.live)
	r.Get("/ready", h.ready)

	r.Group(func(r chi.Router) {
		r.Use(rateLimit(d.RateLimitPerMin))
		if d.MountRoot != nil {
			d.MountRoot(r)
		}
		r.Route("/v1", func(r chi.Router) {
			for _, mw := range d.V1Chain {
				r.Use(mw)
			}
			if d.MountPublic != nil {
				d.MountPublic(r)
			}
			r.Group(func(r chi.Router) {
				r.Use(requireAuth(d.RequireAuth))
				if d.Mount != nil {
					d.Mount(r)
				}
			})
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		Error(w, r, http.StatusNotFound, "NOT_FOUND", "This address does not exist.", nil)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		Error(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "This method is not allowed here.", nil)
	})
	return r
}

// requireAuth returns guard, or a guard that refuses everything when none was given.
func requireAuth(guard func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	if guard != nil {
		return guard
	}
	return func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			Error(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in.", nil)
		})
	}
}

// requestTimeout applies the deadline: short for most requests, long for the
// routes isLong picks out.
func requestTimeout(short, long time.Duration, isLong func(*http.Request) bool) func(http.Handler) http.Handler {
	if long <= 0 || isLong == nil {
		return middleware.Timeout(short)
	}
	return func(next http.Handler) http.Handler {
		quick, slow := middleware.Timeout(short)(next), middleware.Timeout(long)(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isLong(r) {
				slow.ServeHTTP(w, r)
				return
			}
			quick.ServeHTTP(w, r)
		})
	}
}
