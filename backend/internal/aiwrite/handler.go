package aiwrite

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// perMinute keeps a person to a few drafts a minute, so Groq's free allowance lasts the day.
const perMinute = 6

// Routes registers GET /ai (is the button ready) and POST /products/{id}/seo-draft for people who edit products.
// facts reads the product as the editor shows it, working copy included.
func Routes(r chi.Router, w Writer, facts func(ctx context.Context, id string) (Facts, error)) {
	edit := r.With(auth.Require(auth.PermCatalogManage))
	edit.Get("/ai", func(rw http.ResponseWriter, r *http.Request) {
		key, err := w.Key(r.Context())
		httpapi.JSON(rw, http.StatusOK, map[string]bool{"ready": err == nil && key != ""})
	})
	limit := httprate.LimitBy(perMinute, time.Minute,
		func(r *http.Request) (string, error) {
			if p, ok := auth.FromContext(r.Context()); ok {
				return p.StaffID, nil
			}
			return "", nil
		},
		httprate.WithLimitHandler(func(rw http.ResponseWriter, r *http.Request) {
			rw.Header().Set("Retry-After", strconv.Itoa(60))
			httpapi.Error(rw, r, http.StatusTooManyRequests, "RATE_LIMITED", "That is a lot of drafts in a minute. Please wait a moment.", nil)
		}),
	)
	edit.With(limit).Post("/products/{id}/seo-draft", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Action string `json:"action"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<10)).Decode(&in); err != nil {
			httpapi.Error(rw, r, http.StatusBadRequest, "VALIDATION", "Choose what to write.", nil)
			return
		}
		switch in.Action {
		case ActionWrite, ActionRephrase, ActionShorter, ActionLuxury:
		default:
			httpapi.Error(rw, r, http.StatusBadRequest, "VALIDATION", "Choose what to write.", nil)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 70*time.Second)
		defer cancel()
		f, err := facts(ctx, chi.URLParam(r, "id"))
		if err != nil {
			httpapi.Fail(rw, r, err)
			return
		}
		d, err := w.ProductSEO(ctx, f, in.Action)
		switch {
		case errors.Is(err, ErrNoKey), errors.Is(err, ErrRefusedKey):
			httpapi.Error(rw, r, http.StatusConflict, "AI_NOT_READY", sentence(err), nil)
		case errors.Is(err, ErrBusy):
			httpapi.Error(rw, r, http.StatusServiceUnavailable, "AI_BUSY", sentence(err), nil)
		case errors.Is(err, ErrBadAnswer):
			httpapi.Error(rw, r, http.StatusBadGateway, "AI_BAD_ANSWER", sentence(err), nil)
		case err != nil:
			httpapi.Fail(rw, r, err)
		default:
			httpapi.JSON(rw, http.StatusOK, d)
		}
	})
}

// sentence turns an error into a line for the screen: first letter capital, full stop at the end.
func sentence(err error) string {
	r := []rune(err.Error())
	if len(r) == 0 {
		return ""
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r) + "."
}
