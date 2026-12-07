package leads

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the leads routes. The download of every lead asks for a fresh code or password first (stepUp),
// like every export. A nil service registers nothing.
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	if s == nil {
		return
	}
	view := r.With(auth.Require(auth.PermLeadsView))
	manage := r.With(auth.Require(auth.PermLeadsManage))

	view.Get("/leads", func(w http.ResponseWriter, r *http.Request) {
		page, size, ok := paging(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		items, total, err := s.List(ctx, q.Get("q"), q.Get("status"), q.Get("kind"), page, size)
		reply(w, r, map[string]any{"items": items, "total": total, "page": page, "size": size}, err)
	})
	view.Get("/leads/summary", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Summary(ctx)
		reply(w, r, out, err)
	})
	view.With(stepUp).Get("/leads/export", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		f, err := s.Export(ctx, actorOf(r), r.URL.Query().Get("format"))
		if err != nil {
			httpapi.Fail(w, r, err) // a plain error, never a half file saved as the download
			return
		}
		w.Header().Set("Content-Type", f.Type)
		w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(f.Name))
		w.Header().Set("Content-Length", strconv.Itoa(len(f.Bytes)))
		w.Header().Set("Cache-Control", "private, no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(f.Bytes)
	})
	view.Get("/leads/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx, chi.URLParam(r, "id"))
		reply(w, r, out, err)
	})
	view.Get("/leads/scrape", func(w http.ResponseWriter, r *http.Request) {
		job := ScrapeJob{Queries: []string{}, Places: []Place{}}
		if s.Scraper != nil {
			job = s.Scraper.Job()
		}
		httpapi.JSON(w, http.StatusOK, job)
	})
	manage.Post("/leads/scrape", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Queries []string `json:"queries" validate:"required,max=20"`
			Depth   int      `json:"depth"`
		}
		if !httpapi.Decode(w, r, &body) {
			return
		}
		job, err := s.StartScrape(actorOf(r), body.Queries, body.Depth)
		replyStatus(w, r, http.StatusAccepted, job, err)
	})
	manage.Delete("/leads/scrape", func(w http.ResponseWriter, r *http.Request) {
		if s.Scraper != nil {
			s.Scraper.Stop()
		}
		w.WriteHeader(http.StatusNoContent)
	})
	manage.Post("/leads/search", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query     string `json:"query" validate:"required,max=200"`
			PageToken string `json:"page_token" validate:"max=2000"`
		}
		if !httpapi.Decode(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		out, err := s.Search(ctx, body.Query, body.PageToken)
		reply(w, r, out, err)
	})
	manage.Post("/leads", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Kind   string  `json:"kind" validate:"required"`
			Places []Place `json:"places" validate:"required,max=2000"`
		}
		if !httpapi.Decode(w, r, &body) {
			return
		}
		// From Google when the places carry a Maps id or link (search and scraper results); typed rows, one or many from
		// an app, are by hand.
		source := "manual"
		if slices.ContainsFunc(body.Places, func(p Place) bool { return p.PlaceID != "" || p.MapsURL != "" }) {
			source = "places"
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.Save(ctx, actorOf(r), body.Kind, source, body.Places)
		replyStatus(w, r, http.StatusCreated, out, err)
	})
	manage.Post("/leads/import", func(w http.ResponseWriter, r *http.Request) {
		file, _, err := r.FormFile("file")
		if err != nil {
			var big *http.MaxBytesError
			if errors.As(err, &big) {
				httpapi.Fail(w, r, problem(http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "The file is larger than allowed."))
				return
			}
			httpapi.Fail(w, r, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Choose the CSV to import.", Fields: map[string]string{"file": "Choose the CSV to import."}})
			return
		}
		defer func() { _ = file.Close() }()
		kind := r.FormValue("kind")
		if kind == "" {
			kind = "supplier"
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		out, err := s.Import(ctx, actorOf(r), kind, file)
		replyStatus(w, r, http.StatusCreated, out, err)
	})
	manage.Put("/leads/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body Patch
		if !httpapi.Decode(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Update(ctx, actorOf(r), chi.URLParam(r, "id"), body)
		reply(w, r, out, err)
	})
	manage.Delete("/leads/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if err := s.Delete(ctx, actorOf(r), chi.URLParam(r, "id")); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName}
}

func reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	replyStatus(w, r, http.StatusOK, v, err)
}

func replyStatus(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, status, v)
}

// paging reads page (from 1) and size (10, 20, 50 or 100; 20 when not given).
func paging(w http.ResponseWriter, r *http.Request) (page, size int, ok bool) {
	page, size = 1, 20
	bad := func(field, msg string) (int, int, bool) {
		httpapi.Fail(w, r, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: map[string]string{field: msg}})
		return 0, 0, false
	}
	if v := r.URL.Query().Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100000 {
			return bad("page", "Use a page number from 1.")
		}
		page = n
	}
	if v := r.URL.Query().Get("size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || (n != 10 && n != 20 && n != 50 && n != 100) {
			return bad("size", "Use 10, 20, 50 or 100 a page.")
		}
		size = n
	}
	return page, size, true
}
