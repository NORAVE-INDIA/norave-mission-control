package people

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the people and list routes. Looking needs people.view; downloading a list, marking it as told
// and removing a person need people.manage, and the download and the removal also ask for a fresh code or password
// (stepUp). Signing an account out everywhere, blocking and unblocking its sign in (S8b-4) need people.manage too.
// A nil service registers nothing.
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	if s == nil {
		return
	}
	view := r.With(auth.Require(auth.PermPeopleView))
	manage := r.With(auth.Require(auth.PermPeopleManage))
	ctx10 := func(r *http.Request) (context.Context, context.CancelFunc) {
		return context.WithTimeout(r.Context(), 10*time.Second)
	}

	view.Get("/people", func(w http.ResponseWriter, r *http.Request) {
		page, size, ok := paging(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.List(ctx, Filter{List: q.Get("list"), Account: q.Get("account"), Q: q.Get("q"), From: q.Get("from"), To: q.Get("to"), Page: page, Size: size})
		reply(w, r, out, err)
	})
	// Before /people/{id}, so "accounts" is never read as a person's id.
	view.Get("/people/accounts", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.AccountCounts(ctx)
		reply(w, r, out, err)
	})
	view.Get("/people/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		// ?contact=0 keeps the contact masked even for a manager (connected apps never take it), and records no reveal.
		out, err := s.Get(ctx, actorOf(r), Sees{Contact: auth.Can(p.Role, auth.PermPeopleManage) && r.URL.Query().Get("contact") != "0", Money: auth.Can(p.Role, auth.PermMoneyView),
			Complaints: auth.Can(p.Role, auth.PermSupportView)}, chi.URLParam(r, "id"))
		reply(w, r, out, err)
	})
	view.Get("/people/{id}/photo", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		b, err := s.Photo(ctx, chi.URLParam(r, "id"))
		if err != nil {
			reply(w, r, nil, err)
			return
		}
		// The store re-encoded it as a plain JPEG when it was given; private, never kept by a shared cache.
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(b) //nolint:gosec // a JPEG the store re-encoded, sent as image/jpeg with nosniff
	})
	view.Get("/people/of-visit/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		id, err := s.PersonOfVisit(ctx, chi.URLParam(r, "id"))
		reply(w, r, map[string]any{"person_id": nilIfEmpty(id)}, err)
	})
	manage.With(stepUp).Delete("/people/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		if err := s.Remove(ctx, actorOf(r), chi.URLParam(r, "id")); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	manage.Post("/people/{id}/sign-out", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		n, err := s.SignOutEverywhere(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, map[string]int{"devices": n}, err)
	})
	manage.Post("/people/{id}/block", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		noContent(w, r, s.SetSignInBlocked(ctx, actorOf(r), chi.URLParam(r, "id"), true))
	})
	manage.Post("/people/{id}/unblock", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		noContent(w, r, s.SetSignInBlocked(ctx, actorOf(r), chi.URLParam(r, "id"), false))
	})
	// Phase 6b: merge this record (no account) into an account, with a fresh code or password.
	manage.With(stepUp).Post("/people/{id}/merge", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Into string `json:"into" validate:"required,max=40"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.Merge(ctx, actorOf(r), chi.URLParam(r, "id"), in.Into)
		reply(w, r, out, err)
	})
	view.Get("/lists", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		items, err := s.Lists(ctx)
		reply(w, r, map[string]any{"lists": items}, err)
	})
	view.Get("/lists/{kind}/{id}/days", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.Days(ctx, chi.URLParam(r, "kind"), chi.URLParam(r, "id"), q.Get("from"), q.Get("to"))
		reply(w, r, out, err)
	})
	// The list streams through Mission Control behind sign in, never as a public link.
	manage.With(stepUp).Get("/lists/{kind}/{id}/export", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		f, err := s.Export(ctx, actorOf(r), chi.URLParam(r, "kind"), chi.URLParam(r, "id"), r.URL.Query().Get("format"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", f.Type)
		w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(f.Name))
		w.Header().Set("Content-Length", strconv.Itoa(len(f.Bytes)))
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(f.Bytes)
	})
	manage.Post("/lists/{kind}/{id}/told", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		n, err := s.MarkTold(ctx, actorOf(r), chi.URLParam(r, "kind"), chi.URLParam(r, "id"))
		reply(w, r, map[string]int{"marked": n}, err)
	})
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName}
}

func noContent(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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
	bad := func(field, msg string) (int, int, bool) {
		httpapi.Fail(w, r, invalid(map[string]string{field: msg}))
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
