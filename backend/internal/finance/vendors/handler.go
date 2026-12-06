package vendors

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers vendors: seen by money roles, operations and every partner (auth.Allowed through Require), changed by
// owners, admins and finance. Making one from a lead also needs the Leads rights. The service checks again.
func Routes(r chi.Router, s *Service) {
	view := r.With(auth.Require(auth.PermVendorsView))
	manage := r.With(auth.Require(auth.PermVendorsManage))

	view.Get("/vendors", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("size"))
		out, err := s.List(ctx, actorOf(r), q.Get("q"), q.Get("active"), page, size)
		reply(w, r, http.StatusOK, out, err)
	})
	view.Get("/vendors/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	// BIS licences (12d): read by people who see purchase orders, changed by owners, admins and finance; the service
	// checks the exact rights.
	r.With(auth.Require(auth.PermPurchasesView)).Get("/vendors/{id}/licences/{licence}/file", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		f, err := s.OpenLicenceFile(ctx, actorOf(r), chi.URLParam(r, "id"), chi.URLParam(r, "licence"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", f.ContentType)
		w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", f.FileName))
		w.Header().Set("Content-Length", strconv.Itoa(len(f.Bytes)))
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if f.ContentType == "application/pdf" {
			w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		} else {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; sandbox")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(f.Bytes)
	})
	manage.Post("/vendors/licence-files", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ContentType string `json:"content_type" validate:"max=100"`
			SizeBytes   int64  `json:"size_bytes"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.LicenceUpload(ctx, actorOf(r), in.ContentType, in.SizeBytes)
		reply(w, r, http.StatusCreated, out, err)
	})
	manage.Post("/vendors/{id}/licences", func(w http.ResponseWriter, r *http.Request) { saveLicence(w, r, s, "") })
	manage.Put("/vendors/{id}/licences/{licence}", func(w http.ResponseWriter, r *http.Request) {
		saveLicence(w, r, s, chi.URLParam(r, "licence"))
	})
	manage.Post("/vendors/{id}/licences/{licence}/remove", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Version int `json:"version" validate:"min=0,max=1000000"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.RemoveLicence(ctx, actorOf(r), chi.URLParam(r, "id"), chi.URLParam(r, "licence"), in.Version)
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Post("/vendors", func(w http.ResponseWriter, r *http.Request) { save(w, r, s, "") })
	manage.Put("/vendors/{id}", func(w http.ResponseWriter, r *http.Request) { save(w, r, s, chi.URLParam(r, "id")) })
	manage.With(auth.Require(auth.PermLeadsView)).Post("/vendors/from-lead/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.FromLead(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
}

func save(w http.ResponseWriter, r *http.Request, s *Service, id string) {
	var in Input
	if !httpapi.Decode(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	out, err := s.Save(ctx, actorOf(r), id, in)
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	reply(w, r, status, out, err)
}

func saveLicence(w http.ResponseWriter, r *http.Request, s *Service, id string) {
	var in LicenceInput
	if !httpapi.Decode(w, r, &in) {
		return
	}
	// A photo is checked and stored on the way, which takes a moment longer than the usual call.
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	out, err := s.SaveLicence(ctx, actorOf(r), chi.URLParam(r, "id"), id, in)
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	reply(w, r, status, out, err)
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName, Role: p.Role, Partner: p.Partner}
}

func reply(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, status, v)
}
