package team

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type handler struct{ s *Service }

const dbTimeout = 10 * time.Second

func deadline(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), dbTimeout)
}

// Routes registers the /team routes. stepUp is the middleware that demands a
// fresh 2FA code, applied to everything that changes who can sign in: new and
// renewed invites, role changes, disabling and deleting for good (which also
// asks for the owner's password every time).
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	h := &handler{s: s}
	view := auth.Require(auth.PermTeamView)
	manage := auth.Require(auth.PermTeamManage)
	r.With(view).Get("/team", h.list)
	r.With(manage, stepUp).Post("/team/invites", h.invite)
	r.With(manage, stepUp).Post("/team/{id}/invite", h.renew)
	r.With(manage, stepUp).Post("/team/{id}/password-reset", h.sendReset)
	r.With(manage, stepUp).Put("/team/{id}/password", h.setPassword)
	r.With(manage, stepUp).Patch("/team/{id}", h.update)
	r.With(manage, stepUp).Delete("/team/{id}", h.remove)
}

// actorOf turns the signed in person into the actor of a change.
func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName, Role: p.Role}
}

type inviteRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	FullName string `json:"full_name" validate:"required,min=1,max=120"`
	Role     string `json:"role" validate:"required,oneof=owner admin editor operations finance viewer"`
}

type updateRequest struct {
	Role   *string `json:"role" validate:"omitempty,oneof=owner admin editor operations finance viewer"`
	Status *string `json:"status" validate:"omitempty,oneof=active disabled"`
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.List(ctx)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) invite(w http.ResponseWriter, r *http.Request) {
	var req inviteRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.Invite(ctx, actorOf(r), InviteInput(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, res)
}

func (h *handler) renew(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !auth.IsUUID(id) {
		httpapi.Fail(w, r, notFound())
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	link, err := h.s.RenewInvite(ctx, actorOf(r), id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, link)
}

func (h *handler) sendReset(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !auth.IsUUID(id) {
		httpapi.Fail(w, r, notFound())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout+10*time.Second) // the email is sent inside the request, capped at 8 seconds
	defer cancel()
	if err := h.s.SendPasswordReset(ctx, actorOf(r), id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type setPasswordRequest struct {
	Password string `json:"password" validate:"required,max=1024"`
}

// setPassword sets a member's new password, typed by an owner or admin.
func (h *handler) setPassword(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !auth.IsUUID(id) {
		httpapi.Fail(w, r, notFound())
		return
	}
	var req setPasswordRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.SetMemberPassword(ctx, actorOf(r), id, req.Password); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !auth.IsUUID(id) {
		httpapi.Fail(w, r, notFound())
		return
	}
	var req updateRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	m, err := h.s.Update(ctx, actorOf(r), id, req.Role, req.Status)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, m)
}

type deleteRequest struct {
	Password string `json:"password" validate:"required,max=1024"`
}

// remove deletes a disabled member for good. The owner's password comes in the
// body and is checked on every delete.
func (h *handler) remove(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !auth.IsUUID(id) {
		httpapi.Fail(w, r, notFound())
		return
	}
	var req deleteRequest
	if !httpapi.DecodeStatus(w, r, &req, http.StatusBadRequest) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.Delete(ctx, actorOf(r), id, req.Password); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
