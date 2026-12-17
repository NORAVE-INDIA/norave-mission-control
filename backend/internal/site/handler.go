package site

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type handler struct{ s *Service }

const dbTimeout = 10 * time.Second

// Routes registers the site routes. The permission each needs is on its line. A nil service (no database)
// registers nothing.
func Routes(r chi.Router, s *Service) {
	if s == nil {
		return
	}
	h := &handler{s: s}
	view := r.With(auth.Require(auth.PermContentView))
	edit := r.With(auth.Require(auth.PermContentEdit))
	run := r.With(auth.Require(auth.PermPublishRun))
	restore := r.With(auth.Require(auth.PermPublishRestore))

	view.Get("/site", h.get)
	view.Get("/site/links", h.links)
	edit.Put("/site/draft", h.saveDraft)
	edit.Delete("/site/draft", h.discardDraft)
	edit.With(limitPreviewMints()).Post("/site/preview-link", h.previewLink)
	// Drawing an email saves and sends nothing, so everyone who sees the site sees how its emails look (like campaigns).
	view.With(limitEmailPreview()).Post("/site/emails/preview", h.emailPreview)
	edit.Post("/site/emails/test", h.emailTest)
	run.Post("/site/publish", h.publish)
	view.Get("/site/versions", h.listVersions)
	view.Get("/site/versions/{n}", h.getVersion)
	view.Get("/site/diff", h.diff)
	restore.Post("/site/versions/{n}/restore", h.restore)
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName, Role: p.Role} // the role decides who may move the store design
}

func deadline(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), dbTimeout)
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	return httpapi.DecodeStatus(w, r, dst, http.StatusBadRequest)
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	v, err := h.s.Get(ctx)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}

// links lists the store pages a link can lead to, for the link picker.
func (h *handler) links(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.LinkTargets(ctx)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) saveDraft(w http.ResponseWriter, r *http.Request) {
	var req DraftInput
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	v, err := h.s.SaveDraft(ctx, actorOf(r), req)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}

func (h *handler) discardDraft(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.DiscardDraft(ctx, actorOf(r)); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) publish(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Revision int    `json:"revision" validate:"required,min=1"`
		Note     string `json:"note"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	v, err := h.s.Publish(ctx, actorOf(r), PublishInput{Revision: req.Revision, Note: req.Note, RequestKey: strings.TrimSpace(r.Header.Get("Idempotency-Key"))})
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}

func versionNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(chi.URLParam(r, "n"))
	if err != nil || n < 1 || n > 1000000 {
		httpapi.Fail(w, r, versionNotFound())
		return 0, false
	}
	return n, true
}

var pageSizes = map[int]bool{10: true, 20: true, 50: true}

func (h *handler) listVersions(w http.ResponseWriter, r *http.Request) {
	page, size := 1, 10
	if v := r.URL.Query().Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100000 {
			httpapi.Fail(w, r, fieldProblem("page", "Use a page number from 1."))
			return
		}
		page = n
	}
	if v := r.URL.Query().Get("size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || !pageSizes[n] {
			httpapi.Fail(w, r, fieldProblem("size", "Choose one of the offered page sizes."))
			return
		}
		size = n
	}
	ctx, cancel := deadline(r)
	defer cancel()
	items, total, err := h.s.ListVersions(ctx, page, size)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h *handler) getVersion(w http.ResponseWriter, r *http.Request) {
	n, ok := versionNumber(w, r)
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	v, err := h.s.GetVersion(ctx, n)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}

func (h *handler) diff(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.Diff(ctx, r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}

func (h *handler) restore(w http.ResponseWriter, r *http.Request) {
	n, ok := versionNumber(w, r)
	if !ok {
		return
	}
	var req struct {
		ReplaceDraft bool `json:"replace_draft"`
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, httpapi.MaxBodyBytes))
	if err != nil {
		httpapi.Error(w, r, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "The request is too large.", nil)
		return
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		r.Body = io.NopCloser(bytes.NewReader(raw))
		if !decodeBody(w, r, &req) {
			return
		}
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.Restore(ctx, actorOf(r), n, req.ReplaceDraft)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}
