package orders

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// returnRoutes are the routes of returns and exchanges (Phase 5b): answer, the return pickup, checking a piece in and
// settling, with the shopper's and the checks' photos.
func returnRoutes(view, fulfil chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	ctx10 := func(r *http.Request) (context.Context, context.CancelFunc) {
		return context.WithTimeout(r.Context(), 10*time.Second)
	}
	// Returns and exchanges (5b2): the people who pack and send approve or refuse; the shopper's photos are for the
	// people who may see the shopper's details, like the packing photo.
	fulfil.Post("/orders/{id}/returns/{number}", func(w http.ResponseWriter, r *http.Request) {
		var in ReturnAnswer
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.AnswerReturn(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"), in)
		reply(w, r, out, err)
	})
	// The return pickup (5b3): booked with Shiprocket, typed when booked by hand, and asked for again.
	fulfil.Post("/orders/{id}/returns/{number}/pickup", func(w http.ResponseWriter, r *http.Request) {
		// Up to five calls to Shiprocket and the store, each with its own 10 second limit.
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		out, err := s.BookReturnPickup(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"))
		reply(w, r, out, err)
	})
	fulfil.Post("/orders/{id}/returns/{number}/pickup/by-hand", func(w http.ResponseWriter, r *http.Request) {
		var in ReturnPickupInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.ReturnPickupByHand(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"), in)
		reply(w, r, out, err)
	})
	fulfil.Post("/orders/{id}/returns/{number}/pickup/again", func(w http.ResponseWriter, r *http.Request) {
		// Up to five calls to Shiprocket and the store, each with its own 10 second limit.
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		out, err := s.AskReturnPickupAgain(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"))
		reply(w, r, out, err)
	})
	// Settle a return (5b5): the people who pack and send settle with a new size or a piece sent back; a refund of
	// some pieces is for the people who refund, with a fresh code, like every refund (a long route, IsLongRoute).
	fulfil.Post("/orders/{id}/returns/{number}/settle", func(w http.ResponseWriter, r *http.Request) {
		var in SettleInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.SettleReturn(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"), in, false)
		reply(w, r, out, err)
	})
	view.With(auth.Require(auth.PermOrdersRefund), stepUp).Post("/orders/{id}/returns/{number}/refund", func(w http.ResponseWriter, r *http.Request) {
		var in SettleInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.SettleReturn(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"), in, true)
		reply(w, r, out, err)
	})
	view.With(auth.Require(auth.PermOrdersViewContact)).Get("/orders/{id}/returns/{number}/photos/{n}", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(chi.URLParam(r, "n"))
		if err != nil {
			httpapi.Fail(w, r, notFound())
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		jpg, err := s.ReturnPhoto(ctx, chi.URLParam(r, "id"), chi.URLParam(r, "number"), n)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(jpg) //nolint:gosec // a JPEG the store checked, sent as image/jpeg with nosniff
	})
	// The piece arrives (5b4): the people who pack and send scan a returned piece and check it in; the photo of a
	// piece that is not fine is for the people who may see the shopper's details, like the packing photo.
	fulfil.Get("/orders/return-pieces", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.FindReturnPieces(ctx, r.URL.Query().Get("code"))
		reply(w, r, map[string]any{"items": out}, err)
	})
	fulfil.Post("/orders/{id}/returns/{number}/checks", func(w http.ResponseWriter, r *http.Request) {
		var in ReturnCheckInput
		var photo []byte
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt == "application/json" {
			// An app's check (5b6, check_return_piece): the same fields, never a photo.
			if !httpapi.Decode(w, r, &in) {
				return
			}
		} else if !readCheckForm(w, r, &in, &photo) {
			return
		}
		// A photo to keep and a call to the store, like the packing photo's time.
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		out, err := s.CheckReturnPiece(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"), in, photo)
		reply(w, r, out, err)
	})
	view.With(auth.Require(auth.PermOrdersViewContact)).Get("/orders/{id}/return-checks/{check}/photo", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		jpg, err := s.ReturnCheckPhoto(ctx, chi.URLParam(r, "id"), chi.URLParam(r, "check"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(jpg) //nolint:gosec // a JPEG the server encoded itself, sent as image/jpeg with nosniff
	})
}

// readCheckForm reads the screen's check: its fields and an optional photo of a piece that is not fine.
func readCheckForm(w http.ResponseWriter, r *http.Request, in *ReturnCheckInput, photo *[]byte) bool {
	file, _, err := r.FormFile("file")
	switch {
	case err == nil:
		defer func() { _ = file.Close() }()
		if *photo, err = io.ReadAll(io.LimitReader(file, httpapi.MaxBodyBytes)); err != nil {
			httpapi.Fail(w, r, err)
			return false
		}
	case errors.Is(err, http.ErrMissingFile):
	default:
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			httpapi.Error(w, r, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "That photo is too large to send. Try again, it is made smaller first.", nil)
			return false
		}
		httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION", "Fill in the check again, then save.", nil)
		return false
	}
	qty, _ := strconv.Atoi(r.FormValue("quantity"))
	*in = ReturnCheckInput{Line: r.FormValue("line"), Outcome: r.FormValue("outcome"), Quantity: qty, Why: r.FormValue("why"),
		Note: r.FormValue("note"), Key: r.FormValue("key")}
	return true
}
