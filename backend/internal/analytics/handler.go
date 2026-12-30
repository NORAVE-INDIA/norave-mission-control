package analytics

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the visit routes. A nil service registers nothing. Everyone with a role may look (view); only
// owners and admins make team device links (manage); changing the key is for owners, after a fresh code (stepUp).
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	if s == nil {
		return
	}
	view := r.With(auth.Require(auth.PermAnalyticsView))
	manage := r.With(auth.Require(auth.PermAnalyticsManage))

	view.Get("/analytics/live", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.Live(ctx, auth.Can(p.Role, auth.PermMoneyView))
		reply(w, r, out, err)
	})
	view.Get("/analytics/visits", func(w http.ResponseWriter, r *http.Request) {
		page, size, ok := paging(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.List(ctx, Filter{From: q.Get("from"), To: q.Get("to"), Source: q.Get("source"), Device: q.Get("device"), Did: q.Get("did"), Side: q.Get("side"), Page: page, Size: size})
		reply(w, r, out, err)
	})
	view.Get("/analytics/visits/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx, chi.URLParam(r, "id"))
		reply(w, r, out, err)
	})
	view.Get("/analytics/funnel", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Funnel(ctx, q.Get("from"), q.Get("to"), q.Get("side"))
		reply(w, r, out, err)
	})
	view.Get("/analytics/demand", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Demand(ctx, q.Get("from"), q.Get("to"))
		reply(w, r, out, err)
	})
	// The Shop search log: how the store read the searches shoppers sent (Shop search bot page, MCP analytics).
	view.Get("/analytics/searches", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Searches(ctx, q.Get("from"), q.Get("to"), q.Get("show"))
		reply(w, r, out, err)
	})
	view.Get("/analytics/demand/audience", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		by := q.Get("by")
		if by == "" {
			by = "source"
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Audience(ctx, q.Get("from"), q.Get("to"), by)
		reply(w, r, out, err)
	})
	view.Get("/analytics/live/minutes", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Minutes(ctx)
		reply(w, r, out, err)
	})
	view.Get("/analytics/days", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Days(ctx, q.Get("from"), q.Get("to"))
		reply(w, r, out, err)
	})
	view.Get("/analytics/heat", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Heat(ctx, q.Get("from"), q.Get("to"))
		reply(w, r, out, err)
	})
	// What the season did (W6): each look's days beside the days before it.
	view.Get("/analytics/season", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Season(ctx)
		reply(w, r, out, err)
	})
	// What people typed into Google before they saw the store (R8b), from Mission Control's own copy.
	view.Get("/analytics/google-search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.GoogleSearch(ctx, q.Get("from"), q.Get("to"))
		reply(w, r, out, err)
	})
	view.Get("/analytics/bags-left", func(w http.ResponseWriter, r *http.Request) {
		page, size, ok := paging(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		// The person behind an account's bag is named only for roles that may see People (checked here, on the server).
		p, _ := auth.FromContext(r.Context())
		out, err := s.BagsLeft(ctx, auth.Can(p.Role, auth.PermPeopleView), page, size)
		reply(w, r, out, err)
	})
	view.Get("/analytics/today", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Today(ctx)
		reply(w, r, out, err)
	})
	manage.Post("/analytics/team-link", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Label string `json:"label" validate:"required,max=200"`
		}
		if !httpapi.Decode(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		link, err := s.TeamLink(ctx, actorOf(r), body.Label)
		reply(w, r, map[string]string{"url": link}, err)
	})
	manage.With(ownerOnly, stepUp).Post("/analytics/team-key/rotate", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if err := s.RotateTeamKey(ctx, actorOf(r)); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// ownerOnly refuses everyone but the owner, before they are asked for a code.
func ownerOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := auth.FromContext(r.Context()); !ok || p.Role != auth.RoleOwner {
			httpapi.Error(w, r, http.StatusForbidden, "FORBIDDEN", "Only the owner can change the key.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName}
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
