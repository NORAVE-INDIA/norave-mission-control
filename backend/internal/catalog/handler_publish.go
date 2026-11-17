package catalog

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// publishRoutes registers the publish, status, history and restore routes of products and collections. The
// permission each needs is on its line.
func publishRoutes(r chi.Router, h *handler) {
	view := r.With(auth.Require(auth.PermCatalogView))
	run := r.With(auth.Require(auth.PermPublishRun))
	restore := r.With(auth.Require(auth.PermPublishRestore))

	run.Post("/products/{id}/publish", h.publishProduct)
	run.Post("/products/{id}/unpublish", h.moveProduct(publish.ActUnpublish))
	run.Post("/products/{id}/archive", h.moveProduct(publish.ActArchive))
	run.Post("/products/{id}/unarchive", h.moveProduct(publish.ActUnarchive))
	run.Post("/products/{id}/discard-changes", h.discardProduct)
	view.Get("/products/{id}/versions", h.listVersions(entityProduct))
	view.Get("/products/{id}/versions/{n}", h.getVersion(entityProduct))
	view.Get("/products/{id}/diff", h.diff(entityProduct))
	restore.Post("/products/{id}/versions/{n}/restore", h.restoreProduct2)

	run.Post("/collections/{id}/publish", h.publishCollection)
	run.Post("/collections/{id}/unpublish", h.moveCollection(publish.ActUnpublish))
	run.Post("/collections/{id}/archive", h.moveCollection(publish.ActArchive))
	run.Post("/collections/{id}/unarchive", h.moveCollection(publish.ActUnarchive))
	run.Post("/collections/{id}/discard-changes", h.discardCollection)
	view.Get("/collections/{id}/versions", h.listVersions(entityCollection))
	view.Get("/collections/{id}/versions/{n}", h.getVersion(entityCollection))
	view.Get("/collections/{id}/diff", h.diff(entityCollection))
	restore.Post("/collections/{id}/versions/{n}/restore", h.restoreCollection2)
}

type publishBody struct {
	Version int    `json:"version" validate:"required,min=1"`
	Note    string `json:"note"`
}

// versionBody is the body of the status moves and restores: the lock number of the page the person looked at.
type versionBody struct {
	Version int `json:"version"`
}

func publishInput(r *http.Request, b publishBody) PublishInput {
	return PublishInput{Version: b.Version, Note: b.Note, RequestKey: strings.TrimSpace(r.Header.Get("Idempotency-Key"))}
}

func (h *handler) publishProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req publishBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	p, err := h.s.PublishProduct(ctx, actorOf(r), id, publishInput(r, req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, p)
}

func (h *handler) moveProduct(act string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "product")
		if !ok {
			return
		}
		var req versionBody
		if !decodeOptional(w, r, &req) {
			return
		}
		ctx, cancel := deadline(r)
		defer cancel()
		p, err := h.s.MoveProduct(ctx, actorOf(r), id, act, req.Version)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, p)
	}
}

func (h *handler) discardProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	p, err := h.s.DiscardProductChanges(ctx, actorOf(r), id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, p)
}

func (h *handler) publishCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "collection")
	if !ok {
		return
	}
	var req publishBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	c, err := h.s.PublishCollection(ctx, actorOf(r), id, publishInput(r, req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, c)
}

func (h *handler) moveCollection(act string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "collection")
		if !ok {
			return
		}
		var req versionBody
		if !decodeOptional(w, r, &req) {
			return
		}
		ctx, cancel := deadline(r)
		defer cancel()
		c, err := h.s.MoveCollection(ctx, actorOf(r), id, act, req.Version)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, c)
	}
}

func (h *handler) discardCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "collection")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	c, err := h.s.DiscardCollectionChanges(ctx, actorOf(r), id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, c)
}

// versionNumber reads {n}, or answers 404 VERSION_NOT_FOUND.
func versionNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(chi.URLParam(r, "n"))
	if err != nil || n < 1 || n > 1000000 {
		httpapi.Fail(w, r, versionNotFound())
		return 0, false
	}
	return n, true
}

func (h *handler) listVersions(entity string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, entity)
		if !ok {
			return
		}
		page, size, p := pageParams(r, smallSizes, 10)
		if p != nil {
			httpapi.Fail(w, r, p)
			return
		}
		ctx, cancel := deadline(r)
		defer cancel()
		res, err := h.s.ListVersions(ctx, entity, id, page, size)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, res)
	}
}

func (h *handler) getVersion(entity string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, entity)
		if !ok {
			return
		}
		n, ok := versionNumber(w, r)
		if !ok {
			return
		}
		ctx, cancel := deadline(r)
		defer cancel()
		res, err := h.s.GetVersion(ctx, entity, id, n)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, res)
	}
}

func (h *handler) diff(entity string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, entity)
		if !ok {
			return
		}
		ctx, cancel := deadline(r)
		defer cancel()
		res, err := h.s.Diff(ctx, entity, id, r.URL.Query().Get("from"), r.URL.Query().Get("to"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, res)
	}
}

func (h *handler) restoreProduct2(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	n, ok := versionNumber(w, r)
	if !ok {
		return
	}
	var req publishBodyVersion
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.RestoreProductVersion(ctx, actorOf(r), id, n, req.Version)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}

func (h *handler) restoreCollection2(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "collection")
	if !ok {
		return
	}
	n, ok := versionNumber(w, r)
	if !ok {
		return
	}
	var req publishBodyVersion
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.RestoreCollectionVersion(ctx, actorOf(r), id, n, req.Version)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}

type publishBodyVersion struct {
	Version int `json:"version" validate:"required,min=1"`
}
