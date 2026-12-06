package board

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type moveBody struct {
	Version int    `json:"version" validate:"min=0,max=1000000"`
	Lane    string `json:"lane" validate:"max=10"`
}

type removeBody struct {
	Version int `json:"version" validate:"min=0,max=1000000"`
}

// Routes registers the board: read by every role, changed by every role but viewer. The service checks again, and
// whose card it is.
func Routes(r chi.Router, s *Service) {
	view := r.With(auth.Require(auth.PermBoardView))
	use := r.With(auth.Require(auth.PermBoardUse))
	view.Get("/board", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx, actorOf(r))
		reply(w, r, http.StatusOK, out, err)
	})
	use.Post("/board/cards", func(w http.ResponseWriter, r *http.Request) { save(w, r, s, "") })
	use.Put("/board/cards/{id}", func(w http.ResponseWriter, r *http.Request) { save(w, r, s, chi.URLParam(r, "id")) })
	use.Post("/board/cards/{id}/move", func(w http.ResponseWriter, r *http.Request) {
		var in moveBody
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Move(ctx, actorOf(r), chi.URLParam(r, "id"), in.Version, in.Lane)
		reply(w, r, http.StatusOK, out, err)
	})
	use.Post("/board/cards/{id}/remove", func(w http.ResponseWriter, r *http.Request) {
		var in removeBody
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Remove(ctx, actorOf(r), chi.URLParam(r, "id"), in.Version)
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
	return Actor{ID: p.StaffID, Name: p.FullName, Role: p.Role}
}

func reply(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, status, v)
}
