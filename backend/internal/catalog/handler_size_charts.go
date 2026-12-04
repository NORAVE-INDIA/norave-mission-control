package catalog

import (
	"net/http"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Size chart routes (Phase 4, step 4a). Who may call each is on its line in Routes.

func (h *handler) listSizeCharts(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.ListSizeCharts(ctx)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) sizeChartUsers(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "size chart")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.SizeChartUsers(ctx, id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) createSizeChart(w http.ResponseWriter, r *http.Request) {
	h.saveSizeChart(w, r, "")
}

func (h *handler) updateSizeChart(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "size chart")
	if !ok {
		return
	}
	h.saveSizeChart(w, r, id)
}

func (h *handler) saveSizeChart(w http.ResponseWriter, r *http.Request, id string) {
	var req SizeChartInput
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	c, err := h.s.SaveSizeChart(ctx, actorOf(r), id, req)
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

func (h *handler) deleteSizeChart(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "size chart")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.DeleteSizeChart(ctx, actorOf(r), id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
