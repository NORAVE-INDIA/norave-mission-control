package search

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// perMinute is generous for a person typing (each pause sends one search) and low enough that a stuck screen cannot
// load the database.
const perMinute = 120

// timeout keeps the search bar quick; a list that takes longer is dropped from this answer.
const timeout = 3 * time.Second

// Routes registers GET /search?q= for every signed in person. Each kind checks its own permission inside Find.
func Routes(r chi.Router, s *Service) {
	limit := httprate.LimitBy(perMinute, time.Minute,
		func(r *http.Request) (string, error) {
			if p, ok := auth.FromContext(r.Context()); ok {
				return p.StaffID, nil
			}
			return "", nil
		},
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", strconv.Itoa(60))
			httpapi.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Too many searches at once. Please wait a moment.", nil)
		}),
	)
	r.With(limit).Get("/search", func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.FromContext(r.Context())
		if !ok {
			httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in again.", nil)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		httpapi.JSON(w, http.StatusOK, map[string]any{"groups": s.Find(ctx, p.Role, r.URL.Query().Get("q"))})
	})
}
