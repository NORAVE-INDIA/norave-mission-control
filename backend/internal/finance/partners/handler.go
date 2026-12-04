package partners

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the partners: everyone who may see expenses reads them (partners included, whatever their role);
// only the owner changes them, with a fresh 2FA code. The service checks the same again.
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	r.With(auth.Require(auth.PermExpensesView)).Get("/partners", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.List(ctx, actorOf(r))
		reply(w, r, out, err)
	})
	r.With(auth.Require(auth.PermPartnersManage), stepUp).Put("/partners", func(w http.ResponseWriter, r *http.Request) {
		var in Input
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Save(ctx, actorOf(r), in)
		reply(w, r, out, err)
	})
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName, Role: p.Role, Partner: p.Partner}
}

func reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}
