package news

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// marksPerMin is how many seen or looked marks one person may send a minute: far above a person tapping through,
// low enough that a stuck screen cannot flood the table.
const marksPerMin = 120

// Routes registers Blinking Dot for every signed in person: GET /news answers their own news, filtered by their role;
// the marks change only their own seen and looked rows. Each kind's permission is checked inside the service. dev
// adds POST /news/forget (Show my dots again), which clears the person's own marks, on development only.
func Routes(r chi.Router, s *Service, dev bool) {
	if s == nil {
		return
	}
	r.Get("/news", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		f, err := s.Feed(ctx, person(r))
		reply(w, r, f, err)
	})
	marks := r.With(limitMarks())
	marks.Post("/news/seen", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Kind string   `json:"kind" validate:"required,max=40"`
			Keys []string `json:"keys" validate:"required,max=200"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		reply(w, r, map[string]bool{"ok": true}, s.Seen(ctx, person(r), in.Kind, in.Keys))
	})
	marks.Post("/news/looked", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Tab string `json:"tab" validate:"required,max=60"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		reply(w, r, map[string]bool{"ok": true}, s.Looked(ctx, person(r), in.Tab))
	})
	if dev {
		marks.Post("/news/forget", func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			defer cancel()
			reply(w, r, map[string]bool{"ok": true}, s.Forget(ctx, person(r)))
		})
	}
	marks.Post("/news/seen-all", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Tab string `json:"tab" validate:"required,max=60"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		n, err := s.SeenAll(ctx, person(r), in.Tab)
		reply(w, r, map[string]int{"seen": n}, err)
	})
}

func person(r *http.Request) Person {
	p, _ := auth.FromContext(r.Context())
	if p == nil {
		return Person{}
	}
	return Person{StaffID: p.StaffID, Role: p.Role, Partner: p.Partner}
}

func reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}

func limitMarks() func(http.Handler) http.Handler {
	return httprate.LimitBy(marksPerMin, time.Minute,
		func(r *http.Request) (string, error) {
			if p, ok := auth.FromContext(r.Context()); ok {
				return p.StaffID, nil
			}
			return "", nil
		},
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", strconv.Itoa(60))
			httpapi.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Too many at once. Please wait a moment.", nil)
		}),
	)
}
