package tools

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Routes registers the makers and the audited shared card defaults. QR links use this environment's store;
// printed cards start from the permanent production address.
func Routes(r chi.Router, store, production string, pool CardDB) {
	view := r.With(auth.Require(auth.PermCatalogView))
	cards := &cardService{db: pool, productionURL: production}
	q := dbq.New(pool)
	//   GET /tools/qr?address=/collections/hats&format=svg|png
	view.Get("/tools/qr", func(w http.ResponseWriter, r *http.Request) {
		ask := r.URL.Query()
		f, err := QRFile(store, ask.Get("address"), ask.Get("format"))
		send(w, r, f, err)
	})
	//   GET /tools/card: where the card form starts, and the brand it prints.
	view.Get("/tools/card", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(ctx)
		state, err := cards.read(ctx, p)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, state)
	})
	view.With(auth.Require(auth.PermContentEdit)).Put("/tools/card/defaults", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Defaults *CardTemplate `json:"defaults" validate:"required"`
			Version  *int32        `json:"version" validate:"required,gte=0"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(ctx)
		state, err := cards.save(ctx, p, *in.Defaults, *in.Version)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, state)
	})
	//   POST /tools/card?format=pdf|front|back with the card's lines.
	view.Post("/tools/card", func(w http.ResponseWriter, r *http.Request) {
		var in CardInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		f, err := cardFacts(ctx, q)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		file, err := CardFile(f.Brand, in, r.URL.Query().Get("format"))
		send(w, r, file, err)
	})
}

// send answers a made file as a download, or the error envelope, never half a file.
func send(w http.ResponseWriter, r *http.Request, f File, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", f.Type)
	w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(f.Name))
	w.Header().Set("Content-Length", strconv.Itoa(len(f.Bytes)))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(f.Bytes)
}
