package invoice

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the invoice routes. Seeing and downloading invoices needs invoices.view, drafting, issuing and
// emailing invoices.issue, cancelling invoices.cancel.
func Routes(r chi.Router, s *Service) {
	view := r.With(auth.Require(auth.PermInvoicesView))
	issue := r.With(auth.Require(auth.PermInvoicesIssue))
	cancel := r.With(auth.Require(auth.PermInvoicesCancel))

	view.Get("/finance/invoices", func(w http.ResponseWriter, r *http.Request) {
		f, ok := filterOf(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		items, total, err := s.List(ctx, f)
		reply(w, r, http.StatusOK, map[string]any{"items": items, "total": total, "page": f.Page, "size": f.Size}, err)
	})
	issue.Get("/finance/invoices/products", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		if len(q) > 100 {
			httpapi.Fail(w, r, problem(http.StatusBadRequest, "VALIDATION", "Please check the search.", map[string]string{"q": "Search with up to 100 characters."}))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		items, err := s.Products(ctx, q)
		reply(w, r, http.StatusOK, map[string]any{"items": items}, err)
	})
	issue.Post("/finance/invoices/preview", func(w http.ResponseWriter, r *http.Request) {
		var body Input
		if !httpapi.Decode(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Preview(ctx, body)
		reply(w, r, http.StatusOK, out, err)
	})
	issue.Post("/finance/invoices", func(w http.ResponseWriter, r *http.Request) {
		var body Input
		if !httpapi.Decode(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Create(ctx, actorOf(r), body)
		reply(w, r, http.StatusCreated, out, err)
	})
	view.Get("/finance/invoices/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx, chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	issue.Put("/finance/invoices/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body Input
		if !httpapi.Decode(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Update(ctx, actorOf(r), chi.URLParam(r, "id"), body)
		reply(w, r, http.StatusOK, out, err)
	})
	issue.Post("/finance/invoices/{id}/issue", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		out, err := s.Issue(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	issue.Post("/finance/invoices/{id}/discard", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if err := s.Discard(ctx, actorOf(r), chi.URLParam(r, "id")); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// The PDF streams through Mission Control behind sign in, never as a public link. ?view=1 opens it in the browser.
	view.Get("/finance/invoices/{id}/pdf", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		open := r.URL.Query().Get("view") == "1"
		p, err := s.Download(ctx, actorOf(r), chi.URLParam(r, "id"), open)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		how := "attachment"
		if open {
			how = "inline"
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", how, p.FileName))
		w.Header().Set("Content-Length", strconv.Itoa(len(p.Bytes)))
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(p.Bytes)
	})
	issue.Post("/finance/invoices/{id}/email", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			To string `json:"to"`
		}
		if !httpapi.Decode(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.Email(ctx, actorOf(r), chi.URLParam(r, "id"), body.To)
		reply(w, r, http.StatusOK, out, err)
	})
	cancel.Post("/finance/invoices/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Reason string `json:"reason"`
		}
		if !httpapi.Decode(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Cancel(ctx, actorOf(r), chi.URLParam(r, "id"), body.Reason)
		reply(w, r, http.StatusOK, out, err)
	})
}

var statuses = map[string]bool{"": true, "draft": true, "issued": true, "cancelled": true, "discarded": true}

// filterOf reads the list filters: q, status, from and to (YYYY-MM-DD), page (from 1) and size (10, 20, 50, 100).
func filterOf(w http.ResponseWriter, r *http.Request) (Filter, bool) {
	q := r.URL.Query()
	f := Filter{Q: q.Get("q"), Status: q.Get("status"), DateFrom: q.Get("from"), DateTo: q.Get("to"), Page: 1, Size: 20}
	bad := map[string]string{}
	if len(f.Q) > 100 {
		bad["q"] = "Search with up to 100 characters."
	}
	if !statuses[f.Status] {
		bad["status"] = "Choose drafts, issued, cancelled or discarded."
	}
	for key, v := range map[string]string{"from": f.DateFrom, "to": f.DateTo} {
		if _, err := time.Parse(time.DateOnly, v); v != "" && err != nil {
			bad[key] = "Pick a date."
		}
	}
	if v := q.Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100000 {
			bad["page"] = "Use a page number from 1."
		}
		f.Page = n
	}
	if v := q.Get("size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || (n != 10 && n != 20 && n != 50 && n != 100) {
			bad["size"] = "Use 10, 20, 50 or 100 a page."
		}
		f.Size = n
	}
	if len(bad) > 0 {
		httpapi.Fail(w, r, problem(http.StatusBadRequest, "VALIDATION", "Please check the filters.", bad))
		return Filter{}, false
	}
	return f, true
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName}
}

func reply(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, status, v)
}
