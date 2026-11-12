package amazon

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the Amazon check routes. A nil service registers nothing.
func Routes(r chi.Router, s *Service) {
	if s == nil {
		return
	}
	view := r.With(auth.Require(auth.PermAmazonView))
	check := r.With(auth.Require(auth.PermAmazonCheck))
	manage := r.With(auth.Require(auth.PermCatalogManage))

	view.Get("/amazon/summary", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Summary(ctx)
		reply(w, r, out, err)
	})
	view.Get("/amazon/products", func(w http.ResponseWriter, r *http.Request) {
		state := r.URL.Query().Get("state")
		switch state {
		case "", "differs", "match", "not_on_amazon":
		default:
			httpapi.Fail(w, r, badFilter("state", "Choose differs, match or not on Amazon."))
			return
		}
		page, size, ok := paging(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		items, total, err := s.Products(ctx, state, page, size)
		reply(w, r, map[string]any{"items": items, "total": total, "page": page, "size": size}, err)
	})
	view.Get("/amazon/products/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, checkID := chi.URLParam(r, "id"), r.URL.Query().Get("check")
		if !auth.IsUUID(id) || (checkID != "" && !auth.IsUUID(checkID)) {
			httpapi.Fail(w, r, notFound("product"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Product(ctx, id, checkID)
		reply(w, r, out, err)
	})
	view.Get("/amazon/checks", func(w http.ResponseWriter, r *http.Request) {
		page, size, ok := paging(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		items, total, err := s.Checks(ctx, page, size)
		reply(w, r, map[string]any{"items": items, "total": total, "page": page, "size": size}, err)
	})
	check.Post("/amazon/checks/report", func(w http.ResponseWriter, r *http.Request) {
		file, header, err := r.FormFile("file")
		if err != nil {
			var big *http.MaxBytesError
			if errors.As(err, &big) {
				httpapi.Fail(w, r, problem(http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "The file is larger than 1 MB."))
				return
			}
			httpapi.Fail(w, r, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Choose the listings report to upload.",
				Fields: map[string]string{"file": "Choose the listings report to upload."}})
			return
		}
		defer func() { _ = file.Close() }()
		name := filepath.Base(header.Filename)
		if len(name) > 200 {
			name = name[:200]
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.CheckReport(ctx, actorOf(r), name, file)
		replyStatus(w, r, http.StatusCreated, out, err)
	})
	check.Post("/amazon/checks/run", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
		defer cancel()
		out, err := s.CheckNow(ctx, actorOf(r))
		replyStatus(w, r, http.StatusCreated, out, err)
	})
	manage.Put("/amazon/sizes/{id}/sku", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			AmazonSKU string `json:"amazon_sku" validate:"max=40"`
		}
		if !httpapi.Decode(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		err := s.SetAmazonSKU(ctx, actorOf(r), chi.URLParam(r, "id"), body.AmazonSKU)
		reply(w, r, map[string]any{"saved": true}, err)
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

func badFilter(field, msg string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: map[string]string{field: msg}}
}

// paging reads page (from 1) and size (10, 20, 50 or 100; 20 when not given).
func paging(w http.ResponseWriter, r *http.Request) (page, size int, ok bool) {
	page, size = 1, 20
	if v := r.URL.Query().Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100000 {
			httpapi.Fail(w, r, badFilter("page", "Use a page number from 1."))
			return 0, 0, false
		}
		page = n
	}
	if v := r.URL.Query().Get("size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || (n != 10 && n != 20 && n != 50 && n != 100) {
			httpapi.Fail(w, r, badFilter("size", "Choose one of the offered page sizes."))
			return 0, 0, false
		}
		size = n
	}
	return page, size, true
}
