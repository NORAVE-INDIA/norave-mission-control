package catalog

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// BatchRoutes registers the pre-order batch routes. Everyone sees batches; owners and admins change them, and
// opening, extending, calling off and receiving a batch also ask for a fresh password or code.
func BatchRoutes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	h := &handler{s: s}
	view := r.With(auth.Require(auth.PermBatchesView))
	manage := r.With(auth.Require(auth.PermBatchesManage))
	fresh := manage.With(stepUp)

	view.Get("/batches", h.listBatches)
	view.Get("/batches/{id}", h.getBatch)
	manage.Post("/products/{id}/batches", h.createBatch)
	manage.Patch("/batches/{id}", h.updateBatch)
	fresh.Post("/batches/{id}/open", h.openBatch)
	manage.Post("/batches/{id}/close", h.closeBatch)
	manage.Post("/batches/{id}/go-ahead", h.goAhead)
	fresh.Post("/batches/{id}/extend", h.extendBatch)
	fresh.Post("/batches/{id}/call-off", h.callOffBatch)
	fresh.Post("/batches/{id}/arrive", h.arriveBatch)
	manage.Post("/batches/{id}/dispatch", h.dispatchBatch)
}

type batchVersion struct {
	Version int `json:"version"`
}

type batchUpdateBody struct {
	Version int `json:"version"`
	BatchInput
}

type goAheadBody struct {
	Version int `json:"version"`
	GoAheadInput
}

type extendBody struct {
	Version    int    `json:"version"`
	DispatchBy string `json:"dispatch_by"`
}

type callOffBody struct {
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}

type arriveBody struct {
	Version int           `json:"version"`
	Sizes   []ArrivalSize `json:"sizes"`
}

func (h *handler) listBatches(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	page, size, p := pageParams(r, listSizes, 20)
	if p != nil {
		httpapi.Fail(w, r, p)
		return
	}
	show := r.URL.Query().Get("show")
	if !BatchShows[show] {
		httpapi.Fail(w, r, fieldProblem("show", "Choose open, moving or due."))
		return
	}
	items, total, err := h.s.ListBatches(ctx, r.URL.Query().Get("product"), show, page, size)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	totals, err := h.s.BatchTotalsNow(ctx)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "size": size, "show": show, "totals": totals})
}

func (h *handler) getBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "batch")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	b, err := h.s.GetBatch(ctx, id)
	answerBatch(w, r, http.StatusOK, b, err)
}

func (h *handler) createBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req BatchInput
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	b, err := h.s.CreateBatch(ctx, actorOf(r), id, req)
	answerBatch(w, r, http.StatusCreated, b, err)
}

func (h *handler) updateBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "batch")
	if !ok {
		return
	}
	var req batchUpdateBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	b, err := h.s.UpdateBatch(ctx, actorOf(r), id, req.Version, req.BatchInput)
	answerBatch(w, r, http.StatusOK, b, err)
}

// simpleBatchAction answers an action that needs only the version.
func (h *handler) simpleBatchAction(w http.ResponseWriter, r *http.Request,
	run func(s *Service, r *http.Request, id string, version int) (BatchDetail, error),
) {
	id, ok := pathID(w, r, "batch")
	if !ok {
		return
	}
	var req batchVersion
	if !decodeBody(w, r, &req) {
		return
	}
	b, err := run(h.s, r, id, req.Version)
	answerBatch(w, r, http.StatusOK, b, err)
}

func (h *handler) openBatch(w http.ResponseWriter, r *http.Request) {
	h.simpleBatchAction(w, r, func(s *Service, r *http.Request, id string, v int) (BatchDetail, error) {
		ctx, cancel := deadline(r)
		defer cancel()
		return s.OpenBatch(ctx, actorOf(r), id, v)
	})
}

func (h *handler) closeBatch(w http.ResponseWriter, r *http.Request) {
	h.simpleBatchAction(w, r, func(s *Service, r *http.Request, id string, v int) (BatchDetail, error) {
		ctx, cancel := deadline(r)
		defer cancel()
		return s.CloseBatch(ctx, actorOf(r), id, v)
	})
}

func (h *handler) dispatchBatch(w http.ResponseWriter, r *http.Request) {
	h.simpleBatchAction(w, r, func(s *Service, r *http.Request, id string, v int) (BatchDetail, error) {
		ctx, cancel := deadline(r)
		defer cancel()
		return s.DispatchBatch(ctx, actorOf(r), id, v)
	})
}

func (h *handler) goAhead(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "batch")
	if !ok {
		return
	}
	var req goAheadBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	b, err := h.s.GoAhead(ctx, actorOf(r), id, req.Version, req.GoAheadInput)
	answerBatch(w, r, http.StatusOK, b, err)
}

func (h *handler) extendBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "batch")
	if !ok {
		return
	}
	var req extendBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	b, err := h.s.ExtendBatch(ctx, actorOf(r), id, req.Version, req.DispatchBy)
	answerBatch(w, r, http.StatusOK, b, err)
}

func (h *handler) callOffBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "batch")
	if !ok {
		return
	}
	var req callOffBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	b, err := h.s.CallOffBatch(ctx, actorOf(r), id, req.Version, req.Reason)
	answerBatch(w, r, http.StatusOK, b, err)
}

func (h *handler) arriveBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "batch")
	if !ok {
		return
	}
	var req arriveBody
	if !decodeBody(w, r, &req) {
		return
	}
	if len(req.Sizes) > 200 {
		httpapi.Fail(w, r, fieldProblem("sizes", "Too many sizes."))
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	b, err := h.s.ArriveBatch(ctx, actorOf(r), id, req.Version, req.Sizes)
	answerBatch(w, r, http.StatusOK, b, err)
}

func answerBatch(w http.ResponseWriter, r *http.Request, status int, b BatchDetail, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	httpapi.JSON(w, status, b.ForViewer(p.Role, p.Partner))
}
