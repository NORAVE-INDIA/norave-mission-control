package catalog

import (
	"net/http"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func (h *handler) listProducts(w http.ResponseWriter, r *http.Request) {
	q, p := parseProductList(r)
	if p != nil {
		httpapi.Fail(w, r, p)
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.ListProducts(ctx, q)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}

type createProductBody struct {
	Name       string `json:"name"`
	SKUPrefix  string `json:"sku_prefix"`
	SubBrandID string `json:"sub_brand_id"`
}

func (h *handler) createProduct(w http.ResponseWriter, r *http.Request) {
	var req createProductBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	p, err := h.s.CreateProduct(ctx, actorOf(r), CreateProductInput(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/products/"+p.ID)
	httpapi.JSON(w, http.StatusCreated, p)
}

func (h *handler) getProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	p, err := h.s.GetProduct(ctx, id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, p)
}

func (h *handler) patchProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req ProductPatch
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	p, err := h.s.UpdateProduct(ctx, actorOf(r), id, req)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, p)
}

type imagesBody struct {
	AssetIDs *[]string `json:"asset_ids" validate:"required"`
}

type lookbookBody struct {
	Enabled bool         `json:"enabled"`
	Looks   *[]LookInput `json:"looks" validate:"required"`
}

func (h *handler) putLookbook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req lookbookBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	p, err := h.s.SetLookbook(ctx, actorOf(r), id, LookbookInput{Enabled: req.Enabled, Looks: *req.Looks})
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, p)
}

func (h *handler) putImages(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req imagesBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	p, err := h.s.SetImages(ctx, actorOf(r), id, *req.AssetIDs)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, p)
}

func (h *handler) deleteProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.DeleteProduct(ctx, actorOf(r), id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type restoreBody struct {
	Slug string `json:"slug"`
}

func (h *handler) restoreProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req restoreBody
	if !decodeOptional(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	p, err := h.s.RestoreProduct(ctx, actorOf(r), id, RestoreInput(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, p)
}

func (h *handler) duplicateProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	// ?for=women makes the women's own version of it; nothing sent is a plain copy.
	forSide := r.URL.Query().Get("for")
	if forSide != "" && forSide != SideMen && forSide != SideWomen {
		httpapi.Fail(w, r, fieldProblem("for", "Choose Men or Women."))
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	p, err := h.s.DuplicateProduct(ctx, actorOf(r), id, forSide)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/products/"+p.ID)
	httpapi.JSON(w, http.StatusCreated, p)
}
