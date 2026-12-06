package tools

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the Tools screen's makers (Phase 17d). Every role may use them (catalog.view); they read and keep
// nothing, so nothing is written to the audit log. store is the store's public address (STORE_PUBLIC_URL).
func Routes(r chi.Router, store string) {
	view := r.With(auth.Require(auth.PermCatalogView))
	//   GET /tools/qr?address=/collections/hats&format=svg|png
	view.Get("/tools/qr", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f, err := QRFile(store, q.Get("address"), q.Get("format"))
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
	})
}
