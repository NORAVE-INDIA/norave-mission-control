package catalog

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Redeem code routes (Phase 7, step 7a). Who may call each is on its line in Routes.

func (h *handler) listDiscountCodes(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.ListDiscountCodes(ctx, actorOf(r).Role)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) getDiscountCode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "code")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	c, err := h.s.GetDiscountCode(ctx, actorOf(r).Role, id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, c)
}

func (h *handler) createDiscountCode(w http.ResponseWriter, r *http.Request) {
	h.saveDiscountCode(w, r, "")
}

func (h *handler) updateDiscountCode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "code")
	if !ok {
		return
	}
	h.saveDiscountCode(w, r, id)
}

func (h *handler) saveDiscountCode(w http.ResponseWriter, r *http.Request, id string) {
	var req DiscountInput
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	c, err := h.s.SaveDiscountCode(ctx, actorOf(r), id, req)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	httpapi.JSON(w, status, c)
}

func (h *handler) setDiscountCodeActive(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "code")
	if !ok {
		return
	}
	var req struct {
		Active bool `json:"active"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	c, err := h.s.SetDiscountCodeActive(ctx, actorOf(r), id, req.Active)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, c)
}

func (h *handler) discountPickable(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.DiscountPickable(ctx, r.URL.Query().Get("q"))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) discountShoppers(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.DiscountShoppers(ctx, actorOf(r), r.URL.Query().Get("q"))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

// CodeBatchRoutes registers the download of a batch's codes (7e2): owners and admins, with a fresh code, as every export.
func CodeBatchRoutes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	h := &handler{s: s}
	r.With(auth.Require(auth.PermPriceChange), stepUp).Get("/discounts/{id}/codes", h.downloadBatchCodes)
}

func (h *handler) downloadBatchCodes(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "code")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	f, err := h.s.BatchCodesFile(ctx, actorOf(r), id, r.URL.Query().Get("format"))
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
}
