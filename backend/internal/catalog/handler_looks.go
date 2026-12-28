package catalog

import (
	"net/http"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Look routes (S6h), registered in Routes.

type createLookBody struct {
	AssetID string `json:"asset_id" validate:"required"`
	Title   string `json:"title" validate:"max=200"`
	Side    string `json:"side"` // men, women or both; empty is men
	Kind    string `json:"kind"` // cut_out or scene; empty is cut_out
}

type shotsBody struct {
	Shots *[]ShotInput `json:"shots" validate:"required"`
}

type pinsBody struct {
	Pins *[]PinInput `json:"pins" validate:"required"`
}

func (h *handler) listLooks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	l, err := h.s.Looks(ctx)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, l)
}

func (h *handler) getLook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "look")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	l, err := h.s.Look(ctx, id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, l)
}

func (h *handler) createLook(w http.ResponseWriter, r *http.Request) {
	var req createLookBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	l, err := h.s.CreateLook(ctx, actorOf(r), LookCreate(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, l)
}

func (h *handler) patchLook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "look")
	if !ok {
		return
	}
	var req LookPatch
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	l, err := h.s.UpdateLook(ctx, actorOf(r), id, req)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, l)
}

func (h *handler) putLookPins(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "look")
	if !ok {
		return
	}
	var req pinsBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	l, err := h.s.SetLookPins(ctx, actorOf(r), id, *req.Pins)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, l)
}

func (h *handler) putLookShots(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "look")
	if !ok {
		return
	}
	var req shotsBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	l, err := h.s.SetLookShots(ctx, actorOf(r), id, *req.Shots)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, l)
}

func (h *handler) reorderLooks(w http.ResponseWriter, r *http.Request) {
	var req orderBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.ReorderLooks(ctx, actorOf(r), *req.IDs); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) deleteLook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "look")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.DeleteLook(ctx, actorOf(r), id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) productLooks(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	l, err := h.s.LooksWithProduct(ctx, id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"looks": l})
}
