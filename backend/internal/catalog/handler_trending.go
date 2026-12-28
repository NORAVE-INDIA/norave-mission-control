package catalog

import (
	"context"
	"net/http"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
)

// Trending rail routes (S6b), registered in Routes.

func (h *handler) getTrending(w http.ResponseWriter, r *http.Request) {
	side, ok := sideParam(w, r)
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	t, err := h.s.Trending(ctx, side)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, t)
}

func (h *handler) starProduct(w http.ResponseWriter, r *http.Request) {
	side, ok := sideParam(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.Star(ctx, actorOf(r), side, id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) unstarProduct(w http.ResponseWriter, r *http.Request) {
	side, ok := sideParam(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.Unstar(ctx, actorOf(r), side, id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) reorderTrending(w http.ResponseWriter, r *http.Request) {
	side, ok := sideParam(w, r)
	if !ok {
		return
	}
	var req orderBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.ReorderTrending(ctx, actorOf(r), side, *req.IDs); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) saveTrendingRail(w http.ResponseWriter, r *http.Request) {
	side, ok := sideParam(w, r)
	if !ok {
		return
	}
	var req RailInput
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	rail, err := h.s.SaveRail(ctx, actorOf(r), side, req)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, rail)
}

func (h *handler) setRailPictures(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req RailPicturesInput
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	out, err := h.s.SetRailPictures(ctx, actorOf(r), id, req)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, out)
}

func (h *handler) startRailModel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req struct {
		SizeBytes int64 `json:"size_bytes" validate:"min=0"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	out, err := h.s.StartRailModel(ctx, actorOf(r), id, req.SizeBytes)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, out)
}

func (h *handler) setRailModel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req struct {
		UploadID string `json:"upload_id" validate:"required,max=40"`
		Filename string `json:"filename" validate:"max=255"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	// The file is read, checked and copied, so this gets the media processing time (see media.IsLongRoute).
	ctx, cancel := context.WithTimeout(r.Context(), media.ProcessTimeout)
	defer cancel()
	out, err := h.s.SetRailModel(ctx, actorOf(r), id, req.UploadID, req.Filename)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, out)
}

func (h *handler) removeRailModel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if _, err := h.s.SetRailModel(ctx, actorOf(r), id, "", ""); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) setRailShow(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req struct {
		Show string `json:"show" validate:"max=20"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	show, err := h.s.SetRailShow(ctx, actorOf(r), id, req.Show)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]string{"show": show})
}

func (h *handler) setRailStyle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Style string `json:"style" validate:"max=20"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	rail, err := h.s.SetRailStyle(ctx, actorOf(r), req.Style)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, rail)
}

func (h *handler) starProducts(w http.ResponseWriter, r *http.Request) {
	side, ok := sideParam(w, r)
	if !ok {
		return
	}
	var req orderBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.StarMany(ctx, actorOf(r), side, *req.IDs); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) addToClothingRail(w http.ResponseWriter, r *http.Request) {
	var req orderBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.AddToClothingRail(ctx, actorOf(r), *req.IDs); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) removeFromClothingRail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.RemoveFromClothingRail(ctx, actorOf(r), id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) reorderClothingRail(w http.ResponseWriter, r *http.Request) {
	var req orderBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.ReorderClothingRail(ctx, actorOf(r), *req.IDs); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
