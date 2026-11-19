package delivery

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the delivery settings routes: everyone who sees orders sees them, only owners and admins
// change them (delivery.manage). A nil service registers nothing.
func Routes(r chi.Router, s *Service) {
	if s == nil {
		return
	}
	r.With(auth.Require(auth.PermOrdersView)).Get("/delivery", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx)
		reply(w, r, out, err)
	})
	r.With(auth.Require(auth.PermDeliveryManage)).Put("/delivery", func(w http.ResponseWriter, r *http.Request) {
		var body Input
		if !httpapi.Decode(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.Save(ctx, Actor{ID: p.StaffID, Name: p.FullName}, body)
		reply(w, r, out, err)
	})
}

func reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}
