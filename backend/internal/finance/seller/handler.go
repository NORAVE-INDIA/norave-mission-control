package seller

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the seller details routes. Saving and adding a signature need the owner's permission and a
// fresh 2FA code (stepUp), because they change what every invoice prints.
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	view := r.With(auth.Require(auth.PermSellerView))
	manage := r.With(auth.Require(auth.PermSellerManage), stepUp)

	view.Get("/finance/seller", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx)
		reply(w, r, http.StatusOK, out, err)
	})
	view.Get("/finance/seller/signatures/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		png, sum, err := s.SignaturePNG(ctx, chi.URLParam(r, "id"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		// A signature never changes (a new one gets a new id), but it stays private to people signed in.
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Header().Set("ETag", `"`+sum+`"`)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(png) //nolint:gosec // a PNG the server re-encoded itself, sent as image/png with nosniff
	})
	manage.Put("/finance/seller", func(w http.ResponseWriter, r *http.Request) {
		var body Input
		if !httpapi.Decode(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Save(ctx, actorOf(r), body)
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Post("/finance/seller/signatures", func(w http.ResponseWriter, r *http.Request) {
		file, _, err := r.FormFile("file")
		if err != nil {
			var big *http.MaxBytesError
			if errors.As(err, &big) {
				httpapi.Fail(w, r, problem(http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "The signature picture is too large.", nil))
				return
			}
			httpapi.Fail(w, r, problem(http.StatusBadRequest, "VALIDATION", "Sign first.", map[string]string{"file": "Sign first."}))
			return
		}
		defer func() { _ = file.Close() }()
		data, err := io.ReadAll(io.LimitReader(file, MaxSignatureUpload+1))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		out, err := s.AddSignature(ctx, actorOf(r), r.FormValue("method"), data)
		reply(w, r, http.StatusCreated, out, err)
	})
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName}
}

func reply(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, status, v)
}
