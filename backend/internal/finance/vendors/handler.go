package vendors

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers vendors: seen by money roles, operations and every partner (auth.Allowed through Require), changed by
// owners, admins and finance. Making one from a lead also needs the Leads rights. The service checks again.
func Routes(r chi.Router, s *Service) {
	view := r.With(auth.Require(auth.PermVendorsView))
	manage := r.With(auth.Require(auth.PermVendorsManage))

	view.Get("/vendors", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("size"))
		out, err := s.List(ctx, actorOf(r), q.Get("q"), q.Get("active"), page, size)
		reply(w, r, http.StatusOK, out, err)
	})
	view.Get("/vendors/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Post("/vendors", func(w http.ResponseWriter, r *http.Request) { save(w, r, s, "") })
	manage.Put("/vendors/{id}", func(w http.ResponseWriter, r *http.Request) { save(w, r, s, chi.URLParam(r, "id")) })
	manage.With(auth.Require(auth.PermLeadsView)).Post("/vendors/from-lead/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.FromLead(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
}

func save(w http.ResponseWriter, r *http.Request, s *Service, id string) {
	var in Input
	if !httpapi.Decode(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	out, err := s.Save(ctx, actorOf(r), id, in)
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	reply(w, r, status, out, err)
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName, Role: p.Role, Partner: p.Partner}
}

func reply(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, status, v)
}
