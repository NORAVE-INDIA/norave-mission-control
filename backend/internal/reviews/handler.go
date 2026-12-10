package reviews

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the Reviews page: every role reads the reviews and their photos (catalog.view); owners, admins and
// editors answer them (reviews.manage). A nil service registers nothing.
func Routes(r chi.Router, s *Service) {
	if s == nil {
		return
	}
	view := r.With(auth.Require(auth.PermCatalogView))
	ctx10 := func(r *http.Request) (context.Context, context.CancelFunc) {
		return context.WithTimeout(r.Context(), 10*time.Second)
	}
	view.Get("/reviews", func(w http.ResponseWriter, r *http.Request) {
		page, size, ok := paging(w, r)
		if !ok {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		q := r.URL.Query()
		out, err := s.List(ctx, Filter{Tab: q.Get("tab"), ProductID: q.Get("product"), OrderID: q.Get("order"), CustomerID: q.Get("person"),
			Page: page, Size: size})
		reply(w, r, out, err)
	})
	view.Get("/reviews/{id}/photos/{n}", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(chi.URLParam(r, "n"))
		ctx, cancel := ctx10(r)
		defer cancel()
		img, err := s.Photo(ctx, chi.URLParam(r, "id"), n)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		// A buyer's photo: private to the team, never kept by a shared cache.
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(img) //nolint:gosec // a JPEG the store saved again from its pixels, sent as image/jpeg with nosniff
	})
	r.With(auth.Require(auth.PermReviewsManage)).Post("/reviews/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in Decision
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.Decide(ctx, Actor{ID: p.StaffID, Name: p.FullName}, chi.URLParam(r, "id"), in)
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

// paging reads page (from 1) and size (10, 20, 50 or 100; 20 when not given).
func paging(w http.ResponseWriter, r *http.Request) (page, size int, ok bool) {
	page, size = 1, 20
	if v := r.URL.Query().Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100000 {
			httpapi.Fail(w, r, invalid("page", "Use a page number from 1."))
			return 0, 0, false
		}
		page = n
	}
	if v := r.URL.Query().Get("size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || (n != 10 && n != 20 && n != 50 && n != 100) {
			httpapi.Fail(w, r, invalid("size", "Use 10, 20, 50 or 100 a page."))
			return 0, 0, false
		}
		size = n
	}
	return page, size, true
}
