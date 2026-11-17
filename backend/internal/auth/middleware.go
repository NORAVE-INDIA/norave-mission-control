package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

// CSRFHeader carries the per session CSRF token on every state changing request.
const CSRFHeader = "X-CSRF-Token"

// Sessions finds the person behind a raw session token. It returns nil, nil
// for a token that is unknown, revoked, expired or idle.
type Sessions interface {
	Lookup(ctx context.Context, token string) (*Principal, error)
}

// Chain is the middleware every /v1 request passes: origin check, session,
// then CSRF. It is separate from the permission checks, which each route declares.
type Chain struct {
	sessions   Sessions
	csrfSecret string
	baseURL    string
}

// NewChain builds the chain. baseURL is PUBLIC_BASE_URL, the only Origin a
// state changing request may carry.
func NewChain(s Sessions, csrfSecret, baseURL string) *Chain {
	return &Chain{sessions: s, csrfSecret: csrfSecret, baseURL: baseURL}
}

// Middlewares lists the chain in the order it must run.
func (c *Chain) Middlewares() []func(http.Handler) http.Handler {
	return []func(http.Handler) http.Handler{c.OriginCheck, c.Session, c.CSRF}
}

func stateChanging(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// OriginCheck refuses a state changing request whose Origin is not the
// Mission Control website. A missing Origin is refused too.
func (c *Chain) OriginCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if stateChanging(r.Method) && r.Header.Get("Origin") != c.baseURL {
			httpapi.Error(w, r, http.StatusForbidden, "BAD_ORIGIN", "This request did not come from the Mission Control website.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Session turns the session cookie into a Principal on the context. A request
// without a valid session carries on as anonymous, and RequireAuth decides.
func (c *Chain) Session(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(SessionCookie)
		if err != nil || cookie.Value == "" || len(cookie.Value) > 128 {
			next.ServeHTTP(w, r)
			return
		}
		p, err := c.sessions.Lookup(r.Context(), cookie.Value)
		if err != nil {
			httpapi.Internal(w, r, err)
			return
		}
		if p == nil {
			next.ServeHTTP(w, r)
			return
		}
		ctx := WithPrincipal(r.Context(), p)
		logging.SetUser(ctx, p.StaffID)
		logging.AddField(ctx, "user_name", p.FullName)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// CSRF demands the per session token on state changing requests that carry a session.
func (c *Chain) CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := FromContext(r.Context()); ok && stateChanging(r.Method) {
			if !CheckCSRF(c.csrfSecret, p.SessionID, r.Header.Get(CSRFHeader)) {
				httpapi.Error(w, r, http.StatusForbidden, "CSRF_FAILED", "Your session check failed. Please reload the page and try again.", nil)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAuth answers 401 unless the request has a valid session. It is also
// the fail closed default for everything mounted under /v1.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := FromContext(r.Context()); !ok {
			Unauthenticated(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Unauthenticated writes the 401 every signed out request gets.
func Unauthenticated(w http.ResponseWriter, r *http.Request) {
	httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in.", nil)
}

// Require checks the signed in person's role may do p. Default deny.
func Require(p Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			who, ok := FromContext(r.Context())
			if !ok {
				Unauthenticated(w, r)
				return
			}
			if !Can(who.Role, p) {
				httpapi.Error(w, r, http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// stepUpMessage asks for what confirms this person: a fresh code when their login code is on, else their password.
func stepUpMessage(twoFactorOn bool) string {
	if twoFactorOn {
		return "Please enter a fresh code from your authenticator app."
	}
	return "Please confirm with your password."
}

// RequireStepUp demands a 2FA code entered within the last five minutes.
func RequireStepUp(now func() time.Time) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			who, ok := FromContext(r.Context())
			if !ok {
				Unauthenticated(w, r)
				return
			}
			if who.StepUpUntil(now()) == nil {
				httpapi.Error(w, r, http.StatusForbidden, "STEP_UP_REQUIRED", stepUpMessage(who.TwoFactorOn), nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
