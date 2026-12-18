package catalog

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func (h *handler) listCollections(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	trash := false
	switch s := v.Get("view"); s {
	case "", "live":
	case "trash":
		trash = true
	default:
		httpapi.Fail(w, r, fieldProblem("view", "Choose live or trash."))
		return
	}
	q := strings.TrimSpace(v.Get("q"))
	if utf8.RuneCountInString(q) > 100 {
		httpapi.Fail(w, r, fieldProblem("q", "Search for 100 characters or fewer."))
		return
	}
	page, size, p := pageParams(r, listSizes, 20)
	if p != nil {
		httpapi.Fail(w, r, p)
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.ListCollections(ctx, trash, q, page, size)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}

func (h *handler) createCollection(w http.ResponseWriter, r *http.Request) {
	var req nameBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	c, err := h.s.CreateCollection(ctx, actorOf(r), req.Name)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/collections/"+c.ID)
	httpapi.JSON(w, http.StatusCreated, c)
}

func (h *handler) getCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "collection")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	c, err := h.s.GetCollection(ctx, id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, c)
}

func (h *handler) patchCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "collection")
	if !ok {
		return
	}
	var req CollectionPatch
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	c, err := h.s.UpdateCollection(ctx, actorOf(r), id, req)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, c)
}

type collectionProductsBody struct {
	ProductIDs *[]string `json:"product_ids" validate:"required"`
}

func (h *handler) putCollectionProducts(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "collection")
	if !ok {
		return
	}
	var req collectionProductsBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	c, err := h.s.SetCollectionProducts(ctx, actorOf(r), id, *req.ProductIDs)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, c)
}

func (h *handler) reorderCollections(w http.ResponseWriter, r *http.Request) {
	var req orderBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.ReorderCollections(ctx, actorOf(r), *req.IDs); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) deleteCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "collection")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.DeleteCollection(ctx, actorOf(r), id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) restoreCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "collection")
	if !ok {
		return
	}
	var req restoreBody
	if !decodeOptional(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	c, err := h.s.RestoreCollection(ctx, actorOf(r), id, RestoreInput(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, c)
}

// productCategories answers GET /products/{id}/categories: every category with this product's place in it (E2b).
func (h *handler) productCategories(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	list, err := h.s.ProductCategories(ctx, id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": list})
}

// setProductCategory answers PUT (in) and DELETE (out) /products/{id}/categories/{collectionId}.
func (h *handler) setProductCategory(in bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "product")
		if !ok {
			return
		}
		ctx, cancel := deadline(r)
		defer cancel()
		list, err := h.s.SetProductCategory(ctx, actorOf(r), id, chi.URLParam(r, "collectionId"), in)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, map[string]any{"items": list})
	}
}
