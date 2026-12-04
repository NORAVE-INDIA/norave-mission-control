package expenses

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type deleteBody struct {
	Reason string `json:"reason" validate:"max=2000"`
}

// Routes registers expenses: owners, admins, finance and every partner (auth.Allowed through Require); the service
// checks again, and keeps a partner without money rights to the expenses they added or paid.
func Routes(r chi.Router, s *Service) {
	view := r.With(auth.Require(auth.PermExpensesView))
	manage := r.With(auth.Require(auth.PermExpensesManage))

	view.Get("/expenses", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("size"))
		out, err := s.List(ctx, actorOf(r), Filter{Month: q.Get("month"), CategoryID: q.Get("category"), PartnerID: q.Get("partner"),
			Q: q.Get("q"), Page: page, Size: size})
		reply(w, r, http.StatusOK, out, err)
	})
	view.Get("/expenses/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Post("/expenses", func(w http.ResponseWriter, r *http.Request) { save(w, r, s, "") })
	manage.Put("/expenses/{id}", func(w http.ResponseWriter, r *http.Request) { save(w, r, s, chi.URLParam(r, "id")) })
	manage.Post("/expenses/{id}/delete", func(w http.ResponseWriter, r *http.Request) {
		var in deleteBody
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if err := s.Delete(ctx, actorOf(r), chi.URLParam(r, "id"), in.Reason); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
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
