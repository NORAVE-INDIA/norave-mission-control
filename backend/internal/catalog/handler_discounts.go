package catalog

import (
	"net/http"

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
	c, err := h.s.GetDiscountCode(ctx, id)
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
