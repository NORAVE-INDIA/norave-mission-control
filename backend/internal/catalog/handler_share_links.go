package catalog

import (
	"net/http"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Share link routes (Phase 17, step 17a). Who may call each is on its line in Routes.

func (h *handler) listShareLinks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.ListShareLinks(ctx)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) createShareLink(w http.ResponseWriter, r *http.Request) { h.saveShareLink(w, r, "") }

func (h *handler) updateShareLink(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "link")
	if !ok {
		return
	}
	h.saveShareLink(w, r, id)
}

func (h *handler) saveShareLink(w http.ResponseWriter, r *http.Request, id string) {
	var req ShareInput
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	l, err := h.s.SaveShareLink(ctx, actorOf(r), id, req)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	httpapi.JSON(w, status, l)
}

func (h *handler) setShareLinkActive(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "link")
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
	l, err := h.s.SetShareLinkActive(ctx, actorOf(r), id, req.Active)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, l)
}

func (h *handler) shareLinkOpenings(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "link")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.ShareLinkOpenings(ctx, actorOf(r), id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}
