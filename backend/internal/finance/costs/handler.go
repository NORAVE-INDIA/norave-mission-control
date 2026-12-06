package costs

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers purchase costs: seen and set by owners, admins and finance. The service checks again.
func Routes(r chi.Router, s *Service) {
	r.With(auth.Require(auth.PermCostsView)).Get("/products/{id}/costs", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Product(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, out, err)
	})
	r.With(auth.Require(auth.PermCostsManage)).Post("/products/{id}/costs", func(w http.ResponseWriter, r *http.Request) {
		var in Input
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Set(ctx, actorOf(r), chi.URLParam(r, "id"), in)
		reply(w, r, out, err)
	})
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName, Role: p.Role, Partner: p.Partner}
}

func reply(w http.ResponseWriter, r *http.Request, v Costs, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}
