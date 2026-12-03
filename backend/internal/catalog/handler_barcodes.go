package catalog

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// BarcodeRoutes registers the Barcodes page (Phase 1). Reading is for anyone who sees products; filling in codes is
// barcodes.assign; changing or retiring one is barcodes.replace behind a fresh confirmation (stepUp).
func BarcodeRoutes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	h := &handler{s: s}
	view := r.With(auth.Require(auth.PermCatalogView))
	assign := r.With(auth.Require(auth.PermBarcodesAssign))
	change := r.With(auth.Require(auth.PermBarcodesReplace), stepUp)

	view.Get("/barcodes", h.listBarcodes)
	view.Get("/variants/{id}/barcodes", h.barcodeHistory)
	assign.Post("/barcodes/inhouse", h.giveInHouseToAll)
	assign.Post("/barcodes/import", h.importBarcodes)
	change.Post("/variants/{id}/barcode/change", h.changeBarcode)
}

func (h *handler) listBarcodes(w http.ResponseWriter, r *http.Request) {
	page, size, p := pageParams(r, listSizes, 20)
	if p != nil {
		httpapi.Fail(w, r, p)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > 100 {
		httpapi.Fail(w, r, fieldProblem("q", "Search for 100 characters or fewer."))
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	out, err := h.s.ListBarcodes(ctx, BarcodeFilter{Tab: r.URL.Query().Get("tab"), Q: q, Page: page, Size: size})
	reply(w, r, out, err)
}

func (h *handler) barcodeHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "variant")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	out, err := h.s.BarcodeHistory(ctx, id)
	reply(w, r, map[string]any{"items": out}, err)
}

// bulkTimeout is for the two bulk barcode writes, which make a few queries per size: a whole catalogue or a 500 line
// sheet needs longer than one edit.
const bulkTimeout = time.Minute

func (h *handler) giveInHouseToAll(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), bulkTimeout)
	defer cancel()
	out, err := h.s.GiveInHouseToAll(ctx, actorOf(r))
	reply(w, r, out, err)
}

type importBody struct {
	Lines []ImportLine `json:"lines" validate:"required,min=1,max=500,dive"`
	Save  bool         `json:"save"`
}

func (h *handler) importBarcodes(w http.ResponseWriter, r *http.Request) {
	var in importBody
	if !decodeBody(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), bulkTimeout)
	defer cancel()
	out, err := h.s.ImportBarcodes(ctx, actorOf(r), in.Lines, in.Save)
	reply(w, r, out, err)
}

func (h *handler) changeBarcode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "variant")
	if !ok {
		return
	}
	var in BarcodeChange
	if !decodeBody(w, r, &in) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	out, err := h.s.ChangeBarcode(ctx, actorOf(r), id, in)
	reply(w, r, out, err)
}

// reply answers v as JSON, or the problem when err is set.
func reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}
