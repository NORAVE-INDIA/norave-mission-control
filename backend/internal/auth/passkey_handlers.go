package auth

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// The passkey routes (docs/PASSKEYS.md). Each "options" route asks the device a question and sets the cookie; the
// route after it takes the device's answer, the browser's own JSON of the passkey, under "credential".

type passkeyAnswer struct {
	Credential json.RawMessage `json:"credential" validate:"required"`
}

type passkeyAddRequest struct {
	Name       string          `json:"name" validate:"max=200"`
	Credential json.RawMessage `json:"credential" validate:"required"`
}

func passkeyToken(r *http.Request, purpose string) string {
	c, err := r.Cookie(PasskeyCookie + purpose)
	if err != nil {
		return ""
	}
	return c.Value
}

// sendQuestion sends the device's question and keeps its token in the cookie.
func sendQuestion(w http.ResponseWriter, r *http.Request, start PasskeyStart, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	setPasskeyCookie(w, start.Purpose, start.Token)
	httpapi.JSON(w, http.StatusOK, start.Options)
}

func (h *handler) passkeySignInOptions(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	start, err := h.s.StartPasskeySignIn(ctx)
	sendQuestion(w, r, start, err)
}

func (h *handler) passkeySignIn(w http.ResponseWriter, r *http.Request) {
	var req passkeyAnswer
	if !decode400(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.PasskeySignIn(ctx, passkeyToken(r, passkeySignIn), req.Credential, ClientFrom(r))
	clearPasskeyCookie(w, passkeySignIn)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	SetSessionCookie(w, res.Token)
	ClearMFACookie(w)
	httpapi.JSON(w, http.StatusOK, map[string]any{"next": "done", "session": res.Body})
}

func (h *handler) passkeys(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.ListPasskeys(ctx, p)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) passkeyAddOptions(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	start, err := h.s.StartAddPasskey(ctx, p)
	sendQuestion(w, r, start, err)
}

func (h *handler) passkeyAdd(w http.ResponseWriter, r *http.Request) {
	var req passkeyAddRequest
	if !decode400(w, r, &req) {
		return
	}
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	item, err := h.s.AddPasskey(ctx, p, passkeyToken(r, passkeyAdd), req.Name, req.Credential)
	clearPasskeyCookie(w, passkeyAdd)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, item)
}

func (h *handler) passkeyRemove(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	found, err := h.s.RemovePasskey(ctx, p, chi.URLParam(r, "id"))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	if !found {
		httpapi.Error(w, r, http.StatusNotFound, "NOT_FOUND", "That passkey was not found.", nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) passkeyStepUpOptions(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	start, err := h.s.StartPasskeyStepUp(ctx, p)
	sendQuestion(w, r, start, err)
}

func (h *handler) passkeyStepUp(w http.ResponseWriter, r *http.Request) {
	var req passkeyAnswer
	if !decode400(w, r, &req) {
		return
	}
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	until, err := h.s.PasskeyStepUp(ctx, p, passkeyToken(r, passkeyStepUp), req.Credential)
	clearPasskeyCookie(w, passkeyStepUp)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"step_up_until": second(until)})
}
