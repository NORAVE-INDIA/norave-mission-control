package integrations

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type handler struct{ s *Service }

// dbTimeout bounds a request. The connection test calls Cloudflare, which has its own 10 second limit.
const dbTimeout = 15 * time.Second

// Routes registers the /integrations routes. A nil service means the Vault keys
// are not set up: every route then answers 503 VAULT_NOT_CONFIGURED after the
// permission check, and the rest of the app keeps working.
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	h := &handler{s: s}
	r.With(auth.Require(auth.PermIntegrationsView), h.configured).Get("/integrations", h.list)
	manage := r.With(auth.Require(auth.PermIntegrationsManage), h.configured)
	manage.With(stepUp).Put("/integrations/{key}", h.save)
	manage.Post("/integrations/{key}/test", h.test)
	// The payments switch sits on the Razorpay card. Admins see it and may switch between the simulator and
	// Razorpay test; only owners turn on real payments (checked again in the service).
	r.With(auth.Require(auth.PermIntegrationsView), h.configured).Get("/integrations/razorpay/payments", h.payments)
	r.With(auth.Require(auth.PermPaymentsSwitch), h.configured, stepUp).Put("/integrations/razorpay/payments", h.switchPayments)
}

func (h *handler) payments(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	v, err := h.s.PaymentsEngine(ctx)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}

type switchRequest struct {
	Engine string `json:"engine" validate:"required,oneof=simulator razorpay_test razorpay_live"`
}

func (h *handler) switchPayments(w http.ResponseWriter, r *http.Request) {
	var req switchRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	p, _ := auth.FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	v, err := h.s.SetPaymentsEngine(ctx, actorOf(r), p.Role, req.Engine)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}

func (h *handler) configured(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.s == nil {
			httpapi.Error(w, r, http.StatusServiceUnavailable, "VAULT_NOT_CONFIGURED", "The Vault is not set up yet.", nil)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName}
}

func deadline(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), dbTimeout)
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.List(ctx)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

type saveRequest struct {
	Fields map[string]string `json:"fields" validate:"required,max=20"`
}

func (h *handler) save(w http.ResponseWriter, r *http.Request) {
	var req saveRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	v, err := h.s.Save(ctx, actorOf(r), chi.URLParam(r, "key"), req.Fields)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}

func (h *handler) test(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	out, err := h.s.Test(ctx, actorOf(r), chi.URLParam(r, "key"))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"ok": out.OK, "message": out.Message})
}

// PublicRoutes registers GET /auth/config, the one public route of this
// package: the Turnstile site key the sign in page needs before anyone is
// signed in. The Vault value wins, then fallback (the API's environment, or
// Cloudflare's test key in development).
func PublicRoutes(r chi.Router, secrets *TurnstileSecrets, fallback string) {
	r.Get("/auth/config", func(w http.ResponseWriter, r *http.Request) {
		site := ""
		if secrets != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
			defer cancel()
			site = secrets.SiteKey(ctx)
		}
		if site == "" {
			site = fallback
		}
		w.Header().Set("Cache-Control", "no-store")
		if site == "" {
			httpapi.Error(w, r, http.StatusServiceUnavailable, "NOT_CONFIGURED", "The sign in check is not set up yet.", nil)
			return
		}
		httpapi.JSON(w, http.StatusOK, map[string]string{"turnstile_site_key": site})
	})
}
