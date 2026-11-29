package httpapi

import (
	"crypto/subtle"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/cors"
	"github.com/go-chi/httprate"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

// OriginHeader is added by our Cloudflare Worker to every request it passes on.
const OriginHeader = "X-Norave-Origin"

// originLock refuses any request that did not come through our Cloudflare
// Worker, so the public run.app address cannot bypass Cloudflare. It is off
// when no secret is set (local development).
func originLock(secret string) func(http.Handler) http.Handler {
	want := []byte(secret)
	return func(next http.Handler) http.Handler {
		if secret == "" {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := []byte(r.Header.Get(OriginHeader))
			if subtle.ConstantTimeCompare(got, want) != 1 {
				Error(w, r, http.StatusForbidden, "DIRECT_ACCESS_REFUSED", "This address only answers through the NORAVÉ website.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// securityHeaders sets safe defaults for a JSON API. Handlers that serve
// cacheable public data override Cache-Control.
func securityHeaders(hsts bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			h.Set("Cross-Origin-Resource-Policy", "same-site")
			h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
			h.Set("Cache-Control", "no-store")
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
			}
			next.ServeHTTP(w, r)
		})
	}
}

func corsHandler(origins []string) func(http.Handler) http.Handler {
	return cors.Handler(cors.Options{
		AllowedOrigins:   origins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Content-Type", "X-Request-ID", "X-CSRF-Token", "Idempotency-Key"},
		ExposedHeaders:   []string{"X-Request-ID", "Retry-After"},
		AllowCredentials: true,
		MaxAge:           600,
	})
}

// bodyLimit caps every request body, even for handlers that read it without Decode.
func bodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > MaxBodyBytes {
			Error(w, r, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "The request is too large.", nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

// rateLimit is the general per IP limit. Login, codes and checkout get their
// own tighter limits on their routes (Redis backed from S5c on).
func rateLimit(perMin int) func(http.Handler) http.Handler {
	return httprate.LimitBy(perMin, time.Minute,
		func(r *http.Request) (string, error) { return logging.ClientKey(r), nil },
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			if w.Header().Get("Retry-After") == "" {
				w.Header().Set("Retry-After", strconv.Itoa(60))
			}
			Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests. Please wait a moment and try again.", nil)
		}),
	)
}
