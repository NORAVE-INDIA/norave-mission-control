package campaigns

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/aiwrite"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type writeBody struct {
	Version int    `json:"version" validate:"min=1"`
	Idea    string `json:"idea" validate:"max=2000"`
}

type listBody struct {
	Kind string `json:"kind" validate:"max=20"`
	Ref  string `json:"ref" validate:"max=40"`
}

type promptBody struct {
	Version int    `json:"version" validate:"min=1"`
	Prompt  string `json:"prompt" validate:"max=20000"`
}

// Routes registers the campaigns: campaigns.view reads them, campaigns.edit changes them, campaigns.send sends their
// emails. The service checks the same again. Writing the image prompt waits on Groq, so it shares the AI routes' per
// person limit and long deadline. stepUp guards the download of a campaign's people.
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	view := r.With(auth.Require(auth.PermCampaignsView))
	edit := r.With(auth.Require(auth.PermCampaignsEdit))
	view.Get("/campaigns", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.List(ctx, actorOf(r), r.URL.Query().Get("q"))
		reply(w, r, http.StatusOK, out, err)
	})
	// The Calendar tab and the member's own calendar link (15e); everyone who sees campaigns has their own.
	view.Get("/campaigns/calendar", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Month(ctx, actorOf(r), r.URL.Query().Get("month"))
		reply(w, r, http.StatusOK, out, err)
	})
	view.Get("/campaigns/calendar/link", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.CalendarLinkOf(ctx, actorOf(r))
		reply(w, r, http.StatusOK, out, err)
	})
	view.Post("/campaigns/calendar/link", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.MakeCalendarLink(ctx, actorOf(r))
		w.Header().Set("Cache-Control", "no-store")
		reply(w, r, http.StatusOK, out, err)
	})
	view.Delete("/campaigns/calendar/link", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		err := s.RemoveCalendarLink(ctx, actorOf(r))
		reply(w, r, http.StatusOK, map[string]bool{"ok": true}, err)
	})
	journeyRoutes(view, edit, r.With(auth.Require(auth.PermCampaignsSend)), s)
	view.Get("/campaigns/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Get(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	edit.Post("/campaigns", func(w http.ResponseWriter, r *http.Request) {
		var in Input
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Create(ctx, actorOf(r), in)
		reply(w, r, http.StatusCreated, out, err)
	})
	edit.Put("/campaigns/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in Input
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Update(ctx, actorOf(r), chi.URLParam(r, "id"), in)
		reply(w, r, http.StatusOK, out, err)
	})
	edit.Delete("/campaigns/{id}", func(w http.ResponseWriter, r *http.Request) {
		version, err := strconv.Atoi(r.URL.Query().Get("version"))
		if err != nil || version < 1 {
			httpapi.Error(w, r, http.StatusBadRequest, "VALIDATION", "Open the campaign again, then delete it.", nil)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if err := s.Delete(ctx, actorOf(r), chi.URLParam(r, "id"), version); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	edit.With(aiwrite.Limit).Post("/campaigns/{id}/prompt", func(w http.ResponseWriter, r *http.Request) {
		var in writeBody
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 52*time.Second)
		defer cancel()
		out, err := s.WritePrompt(ctx, actorOf(r), chi.URLParam(r, "id"), in.Version, in.Idea)
		reply(w, r, http.StatusOK, out, err)
	})
	edit.Put("/campaigns/{id}/prompt", func(w http.ResponseWriter, r *http.Request) {
		var in promptBody
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.SetPrompt(ctx, actorOf(r), chi.URLParam(r, "id"), in.Version, in.Prompt)
		reply(w, r, http.StatusOK, out, err)
	})
	manage := r.With(auth.Require(auth.PermPeopleManage))
	peopleRoutes(view, manage, s)
	emailRoutes(view, edit, r.With(auth.Require(auth.PermCampaignsSend)), manage, s)
	// The people with their numbers in full stream through Mission Control behind sign in, never as a public link.
	manage.With(stepUp).Get("/campaigns/{id}/people/export", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		f, err := s.ExportPeople(ctx, actorOf(r), chi.URLParam(r, "id"), r.URL.Query().Get("format"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		writeFile(w, f)
	})
}

type sendBody struct {
	// SendAt is when to send it; none means now.
	SendAt *time.Time `json:"send_at"`
}

// emailRoutes are a campaign's emails (15d): read and previewed by everyone who sees campaigns, written and tested by
// campaigns.edit, sent, called back and stopped by campaigns.send, the send log by people.manage. A call to the store
// can take a few seconds, so those routes wait longer.
// journeyRoutes are the Journeys tab (15f): everyone who sees campaigns reads and previews them, editors change their
// words and wait, owners and admins switch them on or off.
func journeyRoutes(view, edit, send chi.Router, s *Service) {
	view.Get("/campaigns/journeys", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Journeys(ctx, actorOf(r))
		reply(w, r, http.StatusOK, out, err)
	})
	view.Post("/campaigns/journeys/{kind}/preview", func(w http.ResponseWriter, r *http.Request) {
		var in EmailInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		out, err := s.PreviewJourney(ctx, actorOf(r), chi.URLParam(r, "kind"), in)
		reply(w, r, http.StatusOK, out, err)
	})
	edit.Put("/campaigns/journeys/{kind}", func(w http.ResponseWriter, r *http.Request) {
		var in JourneyInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.SaveJourney(ctx, actorOf(r), chi.URLParam(r, "kind"), in)
		reply(w, r, http.StatusOK, out, err)
	})
	edit.Post("/campaigns/journeys/{kind}/test", func(w http.ResponseWriter, r *http.Request) {
		var in EmailInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		out, err := s.TestJourney(ctx, actorOf(r), chi.URLParam(r, "kind"), in)
		reply(w, r, http.StatusOK, out, err)
	})
	send.Post("/campaigns/journeys/{kind}/switch", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On bool `json:"on"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.SwitchJourney(ctx, actorOf(r), chi.URLParam(r, "kind"), in.On)
		reply(w, r, http.StatusOK, out, err)
	})
}

func emailRoutes(view, edit, send, manage chi.Router, s *Service) {
	view.Get("/campaigns/{id}/emails", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Emails(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	view.Post("/campaigns/{id}/emails/preview", func(w http.ResponseWriter, r *http.Request) {
		var in EmailInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		out, err := s.PreviewEmail(ctx, actorOf(r), chi.URLParam(r, "id"), in)
		reply(w, r, http.StatusOK, out, err)
	})
	edit.Post("/campaigns/{id}/emails", func(w http.ResponseWriter, r *http.Request) {
		var in EmailInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.SaveEmail(ctx, actorOf(r), chi.URLParam(r, "id"), "", in)
		reply(w, r, http.StatusCreated, out, err)
	})
	edit.Put("/campaigns/{id}/emails/{emailId}", func(w http.ResponseWriter, r *http.Request) {
		var in EmailInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.SaveEmail(ctx, actorOf(r), chi.URLParam(r, "id"), chi.URLParam(r, "emailId"), in)
		reply(w, r, http.StatusOK, out, err)
	})
	edit.Delete("/campaigns/{id}/emails/{emailId}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.DeleteEmail(ctx, actorOf(r), chi.URLParam(r, "id"), chi.URLParam(r, "emailId"))
		reply(w, r, http.StatusOK, out, err)
	})
	edit.Post("/campaigns/{id}/emails/test", func(w http.ResponseWriter, r *http.Request) {
		var in EmailInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.TestEmail(ctx, actorOf(r), chi.URLParam(r, "id"), in)
		reply(w, r, http.StatusOK, out, err)
	})
	send.Post("/campaigns/{id}/emails/{emailId}/send", func(w http.ResponseWriter, r *http.Request) {
		var in sendBody
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.SendEmail(ctx, actorOf(r), chi.URLParam(r, "id"), chi.URLParam(r, "emailId"), in.SendAt)
		reply(w, r, http.StatusOK, out, err)
	})
	send.Post("/campaigns/{id}/emails/{emailId}/call-back", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.CallBack(ctx, actorOf(r), chi.URLParam(r, "id"), chi.URLParam(r, "emailId"))
		reply(w, r, http.StatusOK, out, err)
	})
	send.Post("/campaigns/{id}/emails/{emailId}/stop", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.Stop(ctx, actorOf(r), chi.URLParam(r, "id"), chi.URLParam(r, "emailId"))
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Get("/campaigns/{id}/emails/{emailId}/log", func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.SendLogOf(ctx, actorOf(r), chi.URLParam(r, "id"), chi.URLParam(r, "emailId"), page)
		reply(w, r, http.StatusOK, out, err)
	})
}

// peopleRoutes are a campaign's people (15c): the counts for everyone who sees campaigns, the rest people.manage.
func peopleRoutes(view, manage chi.Router, s *Service) {
	view.Get("/campaigns/{id}/people/summary", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Audience(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Get("/campaigns/{id}/people", func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.People(ctx, actorOf(r), chi.URLParam(r, "id"), r.URL.Query().Get("q"), page)
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Get("/campaigns/{id}/people/sources", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.Sources(ctx, actorOf(r), chi.URLParam(r, "id"))
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Post("/campaigns/{id}/people/lists", func(w http.ResponseWriter, r *http.Request) {
		var in listBody
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.AddList(ctx, actorOf(r), chi.URLParam(r, "id"), in.Kind, in.Ref)
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Post("/campaigns/{id}/people/file/preview", func(w http.ResponseWriter, r *http.Request) {
		name, b, ok := readFile(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.PreviewFile(ctx, actorOf(r), chi.URLParam(r, "id"), name, b)
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Post("/campaigns/{id}/people/file", func(w http.ResponseWriter, r *http.Request) {
		name, b, ok := readFile(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.ImportFile(ctx, actorOf(r), chi.URLParam(r, "id"), name, b)
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Delete("/campaigns/{id}/people", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.RemoveGroup(ctx, actorOf(r), chi.URLParam(r, "id"), r.URL.Query().Get("source"), r.URL.Query().Get("ref"))
		reply(w, r, http.StatusOK, out, err)
	})
	manage.Delete("/campaigns/{id}/people/{personId}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		out, err := s.RemovePerson(ctx, actorOf(r), chi.URLParam(r, "id"), chi.URLParam(r, "personId"))
		reply(w, r, http.StatusOK, out, err)
	})
}

// readFile reads the uploaded "file" part whole. The body limit keeps it under 1 MB.
func readFile(w http.ResponseWriter, r *http.Request) (string, []byte, bool) {
	file, header, err := r.FormFile("file")
	if err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			httpapi.Fail(w, r, problem(http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "The file is too big. Split it and import the parts.", nil))
			return "", nil, false
		}
		httpapi.Fail(w, r, problem(http.StatusBadRequest, "VALIDATION", "Choose the file to import.", map[string]string{"file": "Choose the file to import."}))
		return "", nil, false
	}
	defer func() { _ = file.Close() }()
	b, err := io.ReadAll(io.LimitReader(file, MaxFileBytes+1))
	if err != nil {
		httpapi.Fail(w, r, err)
		return "", nil, false
	}
	return header.Filename, b, true
}

// CalendarRoutes is the one campaign route with no session: a calendar app reading a member's private link
// (/v1/calendar/<secret>.ics). The secret is the key; the member must still be active and see campaigns.
func CalendarRoutes(r chi.Router, s *Service) {
	r.Get("/calendar/{file}", func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutSuffix(chi.URLParam(r, "file"), ".ics")
		if !ok {
			httpapi.Fail(w, r, errNoFeed)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		body, err := s.Feed(ctx, token)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		// A calendar that asks again with the ETag it has gets "not changed" while nothing moved.
		sum := sha256.Sum256([]byte(body))
		w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("ETag", `"`+hex.EncodeToString(sum[:16])+`"`)
		w.Header().Set("X-Robots-Tag", "noindex")
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(body))
	})
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	if p == nil {
		return Actor{}
	}
	return Actor{ID: p.StaffID, Name: p.FullName, Role: p.Role, Email: p.Email}
}

func reply(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, status, v)
}
