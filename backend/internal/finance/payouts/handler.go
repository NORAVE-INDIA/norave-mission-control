package payouts

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the payouts routes for whoever may see money (owners, admins, finance).
func Routes(r chi.Router, s *Service) {
	money := r.With(auth.Require(auth.PermMoneyView))
	// Check now: read this month and last month from Razorpay at once.
	money.Post("/payouts/check", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.Check(ctx, p.Role)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, out)
	})
	money.Get("/payouts", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.Read(ctx, p.Role, r.URL.Query().Get("month"))
		reply(w, r, out, err)
	})
	money.Get("/payouts/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.OnePayout(ctx, p.Role, chi.URLParam(r, "id"))
		reply(w, r, out, err)
	})
	// A row that needs a look (an adjustment, a payment or refund), looked at and marked reviewed for everyone.
	money.Post("/payouts/rows/{type}/{id}/reviewed", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		if err := s.MarkReviewed(ctx, p.Role, p.StaffID, p.FullName, chi.URLParam(r, "type"), chi.URLParam(r, "id")); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}
