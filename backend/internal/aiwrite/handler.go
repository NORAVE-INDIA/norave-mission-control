package aiwrite

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// perMinute keeps a person to a few drafts a minute, so Groq's free allowance lasts the day.
const perMinute = 6

// IsLongRoute picks out the draft route for the server's long deadline (55 seconds): an answer and one retry from
// Groq, each held to 25 seconds, fit inside it.
func IsLongRoute(r *http.Request) bool {
	return r.Method == http.MethodPost && (strings.HasPrefix(r.URL.Path, "/v1/products/") || strings.HasPrefix(r.URL.Path, "/v1/collections/")) &&
		strings.HasSuffix(r.URL.Path, "/seo-draft")
}

// FactsOf reads a product or collection as the editor shows it, working copy included.
type FactsOf func(ctx context.Context, id string) (Facts, error)

// Routes registers GET /ai (is the button ready) and POST /products/{id}/seo-draft and /collections/{id}/seo-draft
// for people who edit the catalog.
func Routes(r chi.Router, w Writer, products, collections FactsOf) {
	edit := r.With(auth.Require(auth.PermCatalogManage))
	edit.Get("/ai", func(rw http.ResponseWriter, r *http.Request) {
		key, err := w.Key(r.Context())
		if err != nil {
			slog.ErrorContext(r.Context(), "Could not read the Groq key", "error", err)
		}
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
	edit.With(limit).Post("/products/{id}/seo-draft", draft(w, products))
	edit.With(limit).Post("/collections/{id}/seo-draft", draft(w, collections))
}

// draft answers one draft request for the thing facts reads.
func draft(w Writer, facts FactsOf) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Action string `json:"action"`
			// The text in the boxes now, saved or not: Rephrase, Shorter and More luxurious work on it.
			Title       *string `json:"title"`
			Description *string `json:"description"`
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
		ctx, cancel := context.WithTimeout(r.Context(), 52*time.Second)
		defer cancel()
		f, err := facts(ctx, chi.URLParam(r, "id"))
		if err != nil {
			httpapi.Fail(rw, r, err)
			return
		}
		if in.Title != nil {
			f.SEOTitle = *in.Title
		}
		if in.Description != nil {
			f.SEODescription = *in.Description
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
	}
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
