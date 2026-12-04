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
}
