package tools

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// Routes registers the Tools screen's makers (Phase 17d). Every role may use them (catalog.view); they keep nothing,
// so nothing is written to the audit log. store is the store's public address (STORE_PUBLIC_URL); q reads the
// published site for the brand.
func Routes(r chi.Router, store string, q *dbq.Queries) {
	view := r.With(auth.Require(auth.PermCatalogView))
	//   GET /tools/qr?address=/collections/hats&format=svg|png
	view.Get("/tools/qr", func(w http.ResponseWriter, r *http.Request) {
		ask := r.URL.Query()
		f, err := QRFile(store, ask.Get("address"), ask.Get("format"))
		send(w, r, f, err)
	})
	facts := func(ctx context.Context) (site.CardFacts, error) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		s, err := q.GetPublishedSite(ctx)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return site.CardFacts{}, fmt.Errorf("read the brand: %w", err)
		}
		return site.ReadCardFacts(s.Payload), nil
	}
	//   GET /tools/card: where the card form starts, and the brand it prints.
	view.Get("/tools/card", func(w http.ResponseWriter, r *http.Request) {
		f, err := facts(r.Context())
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		p, _ := auth.FromContext(r.Context())
		httpapi.JSON(w, http.StatusOK, map[string]any{"brand": f.Brand, "card": CardDefaults(f, p.FullName, store)})
	})
	//   POST /tools/card?format=pdf|front|back with the card's lines.
	view.Post("/tools/card", func(w http.ResponseWriter, r *http.Request) {
		var in CardInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		f, err := facts(r.Context())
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
