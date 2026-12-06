package purchases

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type stateBody struct {
	Version int    `json:"version" validate:"min=0,max=1000000"`
	Reason  string `json:"reason" validate:"max=2000"`
	// BISOk confirms ordering footwear from a maker with no BIS licence in force (12d), after being asked.
	BISOk bool `json:"bis_ok"`
}

// Routes registers purchase orders: owners, admins, finance and operations see them; owners, admins and finance make,
// order and cancel. The service checks again.
func Routes(r chi.Router, s *Service) {
	view := r.With(auth.Require(auth.PermPurchasesView))
	manage := r.With(auth.Require(auth.PermPurchasesManage))

	view.Get("/purchase-orders", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("size"))
		out, err := s.List(ctx, actorOf(r), Filter{State: q.Get("state"), VendorID: q.Get("vendor"), Q: q.Get("q"), Page: page, Size: size})
		reply(w, r, http.StatusOK, out, err)
	})
	// The sizes running low (12c); a static path, matched before /purchase-orders/{id}.
	view.Get("/purchase-orders/running-low", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.RunningLow(ctx, actorOf(r))
		reply(w, r, http.StatusOK, out, err)
	})
	// What the sheet picks from; a static path, matched before /purchase-orders/{id}.
	manage.Get("/purchase-orders/form", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.FormFor(ctx, actorOf(r), r.URL.Query().Get("po"))
		reply(w, r, http.StatusOK, out, err)
	})
	view.Get("/purchase-orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	save := func(w http.ResponseWriter, r *http.Request, id string, status int) {
		var in Input
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Save(ctx, actorOf(r), id, in)
		reply(w, r, status, out, err)
	}
	manage.Post("/purchase-orders", func(w http.ResponseWriter, r *http.Request) { save(w, r, "", http.StatusCreated) })
	manage.Put("/purchase-orders/{id}", func(w http.ResponseWriter, r *http.Request) { save(w, r, chi.URLParam(r, "id"), http.StatusOK) })
	act := func(do func(ctx context.Context, a Actor, id string, in stateBody) (PO, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var in stateBody
			if !httpapi.Decode(w, r, &in) {
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			defer cancel()
			out, err := do(ctx, actorOf(r), chi.URLParam(r, "id"), in)
			reply(w, r, http.StatusOK, out, err)
		}
	}
	manage.Post("/purchase-orders/{id}/order", act(func(ctx context.Context, a Actor, id string, in stateBody) (PO, error) {
		return s.Order(ctx, a, id, in.Version, in.BISOk)
	}))
	manage.Post("/purchase-orders/{id}/cancel", act(func(ctx context.Context, a Actor, id string, in stateBody) (PO, error) {
		return s.Cancel(ctx, a, id, in.Version, in.Reason)
	}))
	manage.Post("/purchase-orders/{id}/close-short", act(func(ctx context.Context, a Actor, id string, in stateBody) (PO, error) {
		return s.CloseShort(ctx, a, id, in.Version, in.Reason)
	}))
	// Receiving (12b1): operations see orders and bring stock in, so the route asks for purchases.view and the service
	// for stock.adjust too.
	view.Post("/purchase-orders/{id}/receive", func(w http.ResponseWriter, r *http.Request) {
		var in ReceiveInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		out, err := s.Receive(ctx, actorOf(r), chi.URLParam(r, "id"), in)
		reply(w, r, http.StatusOK, out, err)
	})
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
