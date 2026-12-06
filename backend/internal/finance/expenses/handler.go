package expenses

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type deleteBody struct {
	Reason string `json:"reason" validate:"max=2000"`
}

// Routes registers expenses: owners, admins, finance and every partner (auth.Allowed through Require); the service
// checks again, and keeps a partner without money rights to the expenses they added or paid.
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	view := r.With(auth.Require(auth.PermExpensesView))
	manage := r.With(auth.Require(auth.PermExpensesManage))

	view.Get("/expenses", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("size"))
		out, err := s.List(ctx, actorOf(r), Filter{Month: q.Get("month"), CategoryID: q.Get("category"), PartnerID: q.Get("partner"),
			Q: q.Get("q"), Page: page, Size: size})
		reply(w, r, http.StatusOK, out, err)
	})
	// The month as a file (9e3): a fresh code first, streamed behind sign in, never a public link.
	view.With(stepUp).Get("/expenses/export", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		f, err := s.Export(ctx, actorOf(r), r.URL.Query().Get("month"), r.URL.Query().Get("format"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", f.Type)
		w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(f.Name))
		w.Header().Set("Content-Length", strconv.Itoa(len(f.Bytes)))
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(f.Bytes)
	})
	// Recurring costs (11c). Static paths, matched before /expenses/{id}.
	view.Get("/expenses/recurring", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.RecurringCosts(ctx, actorOf(r))
		reply(w, r, http.StatusOK, out, err)
	})
	saveRecurring := func(w http.ResponseWriter, r *http.Request, id string, status int) {
		var in RecurringInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.SaveRecurring(ctx, actorOf(r), id, in)
		reply(w, r, status, out, err)
	}
	manage.Post("/expenses/recurring", func(w http.ResponseWriter, r *http.Request) { saveRecurring(w, r, "", http.StatusCreated) })
	manage.Put("/expenses/recurring/{id}", func(w http.ResponseWriter, r *http.Request) {
		saveRecurring(w, r, chi.URLParam(r, "id"), http.StatusOK)
	})
	manage.Post("/expenses/recurring/{id}/state", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Action  string `json:"action" validate:"max=10"`
			Version int    `json:"version" validate:"min=0,max=1000000"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.SetRecurringState(ctx, actorOf(r), chi.URLParam(r, "id"), in.Action, in.Version)
		reply(w, r, http.StatusOK, out, err)
	})
	// Input credit (11d): the month's bills with GST and their state; owners, admins and finance mark one by hand.
	view.Get("/expenses/credit", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.CreditMonth(ctx, actorOf(r), r.URL.Query().Get("month"))
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Put("/expenses/{id}/credit", func(w http.ResponseWriter, r *http.Request) {
		var in CreditInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.SetCredit(ctx, actorOf(r), chi.URLParam(r, "id"), in)
		reply(w, r, http.StatusOK, out, err)
	})
	// Balances and settling up (9d). The static path is matched before /expenses/{id}.
	view.Get("/expenses/balances", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Balances(ctx, actorOf(r))
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Post("/settlements", func(w http.ResponseWriter, r *http.Request) {
		var in SettleInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.RecordSettlement(ctx, actorOf(r), in)
		reply(w, r, http.StatusCreated, out, err)
	})
	manage.Post("/settlements/{id}/delete", func(w http.ResponseWriter, r *http.Request) {
		var in deleteBody
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if err := s.DeleteSettlement(ctx, actorOf(r), chi.URLParam(r, "id"), in.Reason); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	view.Get("/expenses/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Post("/expenses", func(w http.ResponseWriter, r *http.Request) { save(w, r, s, "") })
	// Bills (9c): announce one, send it to the signed link, then confirm it; it waits for its expense's save.
	manage.Post("/expenses/bills", func(w http.ResponseWriter, r *http.Request) {
		var in BillUploadInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.CreateBillUpload(ctx, actorOf(r), in)
		reply(w, r, http.StatusCreated, out, err)
	})
	manage.Post("/expenses/bills/{token}/confirm", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			FileName string `json:"file_name" validate:"max=500"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.ConfirmBill(ctx, actorOf(r), chi.URLParam(r, "token"), in.FileName)
		reply(w, r, http.StatusOK, out, err)
	})
	// A bill streams through Mission Control behind sign in, never as a public link. Its type is the one its bytes
	// proved (never sniffed again). A photo is sandboxed outright; a PDF is not, because Chrome's viewer shows a blank
	// page under a sandbox (checked 5 Dec 2026), so it may only not be framed, as the invoice PDFs are served.
	// Scan a bill (9e2): 30 reads a person an hour. shortcut: counted per server, so two servers allow 60 and a restart
	// resets it; fine for three partners on a free key, move to a shared count if more people scan.
	readLimit := httprate.LimitBy(30, time.Hour,
		func(r *http.Request) (string, error) {
			p, _ := auth.FromContext(r.Context())
			return p.StaffID, nil
		},
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			httpapi.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "That is a lot of bills read in an hour. Type this one in, or try again later.", nil)
		}),
	)
	manage.With(readLimit).Post("/expenses/bills/{bill}/read", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.ReadBill(ctx, actorOf(r), chi.URLParam(r, "bill"))
		reply(w, r, http.StatusOK, out, err)
	})
	view.Get("/expenses/{id}/bills/{bill}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		f, err := s.OpenBill(ctx, actorOf(r), chi.URLParam(r, "id"), chi.URLParam(r, "bill"))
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
	manage.Put("/expenses/{id}", func(w http.ResponseWriter, r *http.Request) { save(w, r, s, chi.URLParam(r, "id")) })
	manage.Post("/expenses/{id}/delete", func(w http.ResponseWriter, r *http.Request) {
		var in deleteBody
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if err := s.Delete(ctx, actorOf(r), chi.URLParam(r, "id"), in.Reason); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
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
