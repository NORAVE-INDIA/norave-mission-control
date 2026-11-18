package media

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
)

type handler struct{ s *Service }

// dbTimeout bounds the requests that only touch the database.
const dbTimeout = 10 * time.Second

// LongTimeout is the request time allowed for the routes that process images.
// It is a little above ProcessTimeout and below the 60 second Cloud Run limit.
const LongTimeout = 55 * time.Second

// listSizes are the page sizes the library offers.
var listSizes = map[int]bool{24: true, 48: true, 96: true}

// Routes registers the /media routes. A nil service means media storage is not
// set up: every route then answers 503 after the permission check, and the
// rest of the app keeps working.
func Routes(r chi.Router, s *Service) {
	h := &handler{s: s}
	view := r.With(auth.Require(auth.PermMediaView), h.configured)
	manage := r.With(auth.Require(auth.PermMediaManage), h.configured)
	manage.Post("/media/uploads", h.createUpload)
	manage.Delete("/media/uploads/{id}", h.discardUpload)
	manage.Post("/media/{id}/confirm", h.confirm)
	manage.Post("/media/{id}/restore", h.restore)
	// Only people who may make the fitted photo read the frame: reading an older photo saves what its pixels say.
	manage.Get("/media/{id}/look-fit", h.lookFit)
	manage.Post("/media/{id}/look-fit", h.fitLook)
	manage.Patch("/media/{id}", h.update)
	manage.Delete("/media/{id}", h.remove)
	view.Get("/media", h.list)
	view.Get("/media/{id}", h.get)
	// Everyone signed in manages their own profile picture, so these need no permission.
	own := r.With(h.configured)
	own.Post("/account/avatar/uploads", h.createAvatarUpload)
	own.Put("/account/avatar", h.saveAvatar)
	own.Delete("/account/avatar", h.removeAvatar)
	own.Get("/account/avatar/image", h.avatarImage)
}

// IsLongRoute reports whether a request runs image processing (confirm and
// crop changes), so the router can give it a longer deadline.
func IsLongRoute(r *http.Request) bool {
	// Saving a clothing rail 3D model copies the whole file through storage.
	if m, ok := strings.CutPrefix(r.URL.Path, "/v1/clothing-rail/products/"); ok && r.Method == http.MethodPut && strings.HasSuffix(m, "/model") {
		return true
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/v1/media/")
	if !ok || rest == "" {
		return false
	}
	switch r.Method {
	case http.MethodGet:
		// Reading an older photo for the look frame may fetch its stored copy.
		id, tail, _ := strings.Cut(rest, "/")
		return id != "" && tail == "look-fit"
	case http.MethodPost:
		id, tail, _ := strings.Cut(rest, "/")
		return id != "" && (tail == "confirm" || tail == "look-fit")
	case http.MethodPatch:
		return !strings.Contains(rest, "/")
	}
	return false
}

func (h *handler) configured(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.s == nil {
			httpapi.Error(w, r, http.StatusServiceUnavailable, "MEDIA_NOT_CONFIGURED", "Media storage is not set up yet.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName}
}

func deadline(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), dbTimeout)
}

// idParam returns the image id of the route, or answers 404 for a malformed one.
func idParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if !auth.IsUUID(id) {
		httpapi.Fail(w, r, notFound())
		return "", false
	}
	return id, true
}

type uploadRequest struct {
	Filename    string `json:"filename" validate:"required,max=255"`
	ContentType string `json:"content_type" validate:"required,max=100"`
	SizeBytes   int64  `json:"size_bytes" validate:"required,min=1"`
}

func (h *handler) createUpload(w http.ResponseWriter, r *http.Request) {
	var req uploadRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	t, err := h.s.CreateUpload(ctx, actorOf(r), UploadInput(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, t)
}

func (h *handler) discardUpload(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.DiscardUpload(ctx, actorOf(r), id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type confirmRequest struct {
	AltText string `json:"alt_text"`
}

func (h *handler) confirm(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var req confirmRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	a, err := h.s.Confirm(r.Context(), actorOf(r), id, req.AltText)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, a)
}

func (h *handler) lookFit(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	f, err := h.s.LookFit(r.Context(), id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, f)
}

type fitLookRequest struct {
	Place *process.LookPlace `json:"place" validate:"required"`
}

func (h *handler) fitLook(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var req fitLookRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	a, err := h.s.FitLook(r.Context(), actorOf(r), id, *req.Place)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, a)
}

type updateRequest struct {
	AltText *string                  `json:"alt_text"`
	Crops   map[string]*process.Crop `json:"crops"`
}

func (h *handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var req updateRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	a, err := h.s.Update(r.Context(), actorOf(r), id, UpdateInput(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, a)
}

func (h *handler) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	force := false
	switch v := r.URL.Query().Get("force"); v {
	case "", "false":
	case "true":
		force = true
	default:
		httpapi.Fail(w, r, fieldProblem("force", "Use true or false."))
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.Delete(ctx, actorOf(r), id, force); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) restore(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	a, err := h.s.Restore(ctx, actorOf(r), id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, a)
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	a, err := h.s.Get(ctx, id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, a)
}

// parseList reads and checks the list query, or returns the problem to send.
func parseList(r *http.Request) (ListQuery, *httpapi.Problem) {
	v := r.URL.Query()
	q := ListQuery{Page: 1, Size: 24, Sort: SortNewest, View: ViewLibrary, Q: strings.TrimSpace(v.Get("q"))}
	if s := v.Get("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100000 {
			return q, fieldProblem("page", "Use a page number from 1.")
		}
		q.Page = n
	}
	if s := v.Get("size"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || !listSizes[n] {
			return q, fieldProblem("size", "Choose 24, 48 or 96.")
		}
		q.Size = n
	}
	if s := v.Get("sort"); s != "" {
		if s != SortNewest && s != SortOldest && s != SortName {
			return q, fieldProblem("sort", "Choose newest, oldest or name.")
		}
		q.Sort = s
	}
	if s := v.Get("view"); s != "" {
		if s != ViewLibrary && s != ViewTrash {
			return q, fieldProblem("view", "Choose library or trash.")
		}
		q.View = s
	}
	if utf8.RuneCountInString(q.Q) > 100 {
		return q, fieldProblem("q", "Search for 100 characters or fewer.")
	}
	return q, nil
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	q, p := parseList(r)
	if p != nil {
		httpapi.Fail(w, r, p)
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.List(ctx, q)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}

type avatarUploadRequest struct {
	ContentType string `json:"content_type" validate:"required,max=100"`
	SizeBytes   int64  `json:"size_bytes" validate:"required,min=1"`
}

func (h *handler) createAvatarUpload(w http.ResponseWriter, r *http.Request) {
	var req avatarUploadRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	t, err := h.s.CreateAvatarUpload(ctx, actorOf(r), AvatarUploadInput(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, t)
}

type saveAvatarRequest struct {
	UploadID string `json:"upload_id" validate:"required,max=64"`
}

func (h *handler) saveAvatar(w http.ResponseWriter, r *http.Request) {
	var req saveAvatarRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), ProcessTimeout)
	defer cancel()
	v, err := h.s.SaveAvatar(ctx, actorOf(r), req.UploadID)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}

func (h *handler) removeAvatar(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.RemoveAvatar(ctx, actorOf(r)); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) avatarImage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	data, err := h.s.AvatarImage(ctx, actorOf(r))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data) //nolint:gosec // our own re-encoded WebP, sent as image/webp with nosniff
}
