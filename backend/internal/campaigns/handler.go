package campaigns

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/aiwrite"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type writeBody struct {
	Version int    `json:"version" validate:"min=1"`
	Idea    string `json:"idea" validate:"max=2000"`
}

type promptBody struct {
	Version int    `json:"version" validate:"min=1"`
	Prompt  string `json:"prompt" validate:"max=20000"`
}

// Routes registers the campaigns: campaigns.view reads them, campaigns.edit changes them. The service checks the same
// again. Writing the image prompt waits on Groq, so it shares the AI routes' per person limit and long deadline.
func Routes(r chi.Router, s *Service) {
	view := r.With(auth.Require(auth.PermCampaignsView))
	edit := r.With(auth.Require(auth.PermCampaignsEdit))
	view.Get("/campaigns", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.List(ctx, actorOf(r), r.URL.Query().Get("q"))
		reply(w, r, http.StatusOK, out, err)
	})
	view.Get("/campaigns/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	edit.Post("/campaigns", func(w http.ResponseWriter, r *http.Request) {
		var in Input
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Create(ctx, actorOf(r), in)
		reply(w, r, http.StatusCreated, out, err)
	})
	edit.Put("/campaigns/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in Input
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Update(ctx, actorOf(r), chi.URLParam(r, "id"), in)
		reply(w, r, http.StatusOK, out, err)
	})
	edit.Delete("/campaigns/{id}", func(w http.ResponseWriter, r *http.Request) {
		version, err := strconv.Atoi(r.URL.Query().Get("version"))
		if err != nil || version < 1 {
			httpapi.Error(w, r, http.StatusBadRequest, "VALIDATION", "Open the campaign again, then delete it.", nil)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if err := s.Delete(ctx, actorOf(r), chi.URLParam(r, "id"), version); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	edit.With(aiwrite.Limit).Post("/campaigns/{id}/prompt", func(w http.ResponseWriter, r *http.Request) {
		var in writeBody
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 52*time.Second)
		defer cancel()
		out, err := s.WritePrompt(ctx, actorOf(r), chi.URLParam(r, "id"), in.Version, in.Idea)
		reply(w, r, http.StatusOK, out, err)
	})
	edit.Put("/campaigns/{id}/prompt", func(w http.ResponseWriter, r *http.Request) {
		var in promptBody
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.SetPrompt(ctx, actorOf(r), chi.URLParam(r, "id"), in.Version, in.Prompt)
		reply(w, r, http.StatusOK, out, err)
	})
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	if p == nil {
		return Actor{}
	}
	return Actor{ID: p.StaffID, Name: p.FullName, Role: p.Role}
}

func reply(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, status, v)
}
