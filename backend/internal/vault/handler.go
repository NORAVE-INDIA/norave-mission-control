package vault

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type handler struct{ s *Service }

// dbTimeout bounds a request: the Vault only touches the database.
const dbTimeout = 10 * time.Second

// Routes registers the /vault routes. A nil service means the Vault keys are
// not set up: every route then answers 503 VAULT_NOT_CONFIGURED after the
// permission check, and the rest of the app keeps working. Anything that
// changes or shows a value needs a fresh 2FA code (stepUp).
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	h := &handler{s: s}
	r.With(auth.Require(auth.PermVaultView), h.configured).Get("/vault", h.list)
	manage := r.With(auth.Require(auth.PermVaultManage), h.configured, stepUp)
	manage.Post("/vault", h.create)
	manage.Patch("/vault/{id}", h.update)
	manage.Delete("/vault/{id}", h.remove)
	r.With(auth.Require(auth.PermVaultReveal), h.configured, stepUp).Post("/vault/{id}/reveal", h.reveal)
}

// configured answers 503 when the keys are missing, and marks every answer as not cacheable.
func (h *handler) configured(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.s == nil {
			httpapi.Error(w, r, http.StatusServiceUnavailable, "VAULT_NOT_CONFIGURED", "The Vault is not set up yet.", nil)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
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

func idParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if !auth.IsUUID(id) {
		httpapi.Fail(w, r, notFound())
		return "", false
	}
	return strings.ToLower(id), true
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	items, cats, err := h.s.List(ctx, r.URL.Query().Get("q"), strings.TrimSpace(r.URL.Query().Get("category")))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items, "categories": cats})
}

type createRequest struct {
	Name     string `json:"name" validate:"required"`
	Category string `json:"category"`
	Value    string `json:"value" validate:"required"`
	Notes    string `json:"notes"`
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	item, err := h.s.Create(ctx, actorOf(r), CreateInput(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, item)
}

// notesField tells a missing notes key from an explicit null.
type notesField struct {
	Text  *string // the text sent, nil when the key was missing or null
	Clear bool    // true only for "notes": null
}

// UnmarshalJSON runs for a present key, null included. A missing key never reaches it.
func (n *notesField) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		n.Clear = true
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	n.Text = &s
	return nil
}

// updateRequest: a missing key keeps what is saved. For notes, "notes": null removes
// them, and an empty string keeps them like a missing key.
type updateRequest struct {
	Name     *string    `json:"name"`
	Category *string    `json:"category"`
	Value    *string    `json:"value"`
	Notes    notesField `json:"notes"`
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
	ctx, cancel := deadline(r)
	defer cancel()
	item, err := h.s.Update(ctx, actorOf(r), id, UpdateInput{Name: req.Name, Category: req.Category, Value: req.Value, Notes: req.Notes.Text, ClearNotes: req.Notes.Clear})
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, item)
}

func (h *handler) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.Delete(ctx, actorOf(r), id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) reveal(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	v, err := h.s.Reveal(ctx, actorOf(r), id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	slog.InfoContext(r.Context(), "Vault value revealed", "item_id", id)
	httpapi.JSON(w, http.StatusOK, v)
}
