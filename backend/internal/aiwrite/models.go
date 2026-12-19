package aiwrite

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/billread"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/groq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The AI jobs whose model a person chooses (Phase D, Da).
const (
	PurposeWriting     = "writing"
	PurposeBillReading = "bill_reading"
	// PurposeShopSearch is read by the store (content_public.search_bot_v1), never called here.
	PurposeShopSearch = "shop_search"
	// ShopSearchModel answers fast and keeps to a JSON answer; the store holds the same default.
	ShopSearchModel = "openai/gpt-oss-20b"
)

type purpose struct{ label, what, fallback string }

// purposes are the jobs in the order Settings shows them, each with its default model.
var purposes = []struct {
	key string
	purpose
}{
	{PurposeWriting, purpose{"Writing", "Every Write with AI button.", Model}},
	{PurposeBillReading, purpose{"Reading bills", "Scan a bill in Expenses, describing photos and finding the pieces in a look. The model must read pictures.", billread.Model}},
	{PurposeShopSearch, purpose{"Shop search", "Reads a long search in the store, typed or spoken. Pick a fast model.", ShopSearchModel}},
}

func purposeOf(key string) (purpose, bool) {
	for _, p := range purposes {
		if p.key == key {
			return p.purpose, true
		}
	}
	return purpose{}, false
}

// ModelFor is the model a job uses now: the one chosen in Settings, else its default. A database problem uses the
// default, so the button still works.
func ModelFor(ctx context.Context, d dbq.DBTX, key string) string {
	p, _ := purposeOf(key)
	if d == nil {
		return p.fallback
	}
	m, err := dbq.New(d).GetAIModel(ctx, key)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			slog.WarnContext(ctx, "Could not read the chosen AI model, using the default", "job", key, "error", err)
		}
		return p.fallback
	}
	return m
}

// notForWords are kinds of Groq models that hear, speak or guard rather than write or read: never offered.
var notForWords = regexp.MustCompile(`(?i)whisper|tts|orpheus|playai|guard`)

// modelID is the shape of a Groq model id.
var modelID = regexp.MustCompile(`^[A-Za-z0-9._/:-]{1,100}$`)

// Models is Settings, AI models: the list of Groq's models and the choice for each job.
type Models struct {
	DB  auth.DB
	Key func(context.Context) (string, error)
	// ListURL points at a fake Groq in tests; empty is Groq's address.
	ListURL string
	// Writer and Reader try a model before it is saved, the same way the jobs call it.
	Writer Groq
	Reader billread.Reader
}

// ModelChoice is one job's model as Settings shows it.
type ModelChoice struct {
	Purpose string `json:"purpose"`
	Label   string `json:"label"`
	What    string `json:"what"`
	Model   string `json:"model"`
	Default string `json:"default"`
	// Offered says whether Groq still offers the model; null when Groq's list was not read.
	Offered        *bool     `json:"offered"`
	DefaultOffered *bool     `json:"default_offered"`
	UpdatedBy      string    `json:"updated_by"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// ModelsView is the whole Models card.
type ModelsView struct {
	Items []ModelChoice `json:"items"`
	// Choices is Groq's list, read only for people who can change the models.
	Choices []groq.Model `json:"choices"`
	// Problem says why the list is missing, in plain words; "" when it loaded or was not needed. ProblemCode is
	// "no_key" or "key_refused" (both fixed in Integrations) or "unreachable".
	Problem     string `json:"problem"`
	ProblemCode string `json:"problem_code"`
	CanEdit     bool   `json:"can_edit"`
}

// listProblem is why Groq's list is missing: a code for the screen and the words to show.
type listProblem struct{ code, words string }

// choices reads Groq's list of models that write or read, with the key, or says why it could not.
func (m Models) choices(ctx context.Context) ([]groq.Model, string, *listProblem) {
	key, err := m.Key(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Could not read the Groq key", "error", err)
		return nil, "", &listProblem{"unreachable", "The Groq key could not be read. Try again in a moment."}
	}
	if key == "" {
		return nil, "", &listProblem{"no_key", "Save the Groq key in Integrations first."}
	}
	// shortcut: the list is read on each open by owners and admins (a few times a day), no cache; add one if Groq limits it.
	list, err := groq.Models(ctx, nil, m.ListURL, key)
	switch {
	case errors.Is(err, groq.ErrRefusedKey):
		return nil, key, &listProblem{"key_refused", "Groq did not accept the saved key. Check it in Integrations."}
	case err != nil:
		slog.WarnContext(ctx, "Could not read Groq's models", "error", err)
		return nil, key, &listProblem{"unreachable", "Groq's list could not load. Try again in a moment."}
	}
	out := list[:0]
	for _, c := range list {
		if !notForWords.MatchString(c.ID) {
			out = append(out, c)
		}
	}
	return out, key, nil
}

// View answers the Models card for this person. Groq's list is read only for people who can change the models.
func (m Models) View(ctx context.Context, p *auth.Principal) (ModelsView, error) {
	rows, err := dbq.New(m.DB).ListAIModels(ctx)
	if err != nil {
		return ModelsView{}, fmt.Errorf("list the AI models: %w", err)
	}
	saved := map[string]dbq.ListAIModelsRow{}
	for _, r := range rows {
		saved[r.Purpose] = r
	}
	v := ModelsView{Items: []ModelChoice{}, Choices: []groq.Model{}, CanEdit: p != nil && auth.Can(p.Role, auth.PermAIManage)}
	offered := map[string]bool{}
	listed := false
	if v.CanEdit {
		list, _, problem := m.choices(ctx)
		if problem != nil {
			v.Problem, v.ProblemCode = problem.words, problem.code
		} else {
			v.Choices, listed = list, true
			for _, c := range list {
				offered[c.ID] = true
			}
		}
	}
	isOffered := func(id string) *bool {
		if !listed {
			return nil
		}
		ok := offered[id]
		return &ok
	}
	for _, pp := range purposes {
		c := ModelChoice{Purpose: pp.key, Label: pp.label, What: pp.what, Model: pp.fallback, Default: pp.fallback}
		if r, ok := saved[pp.key]; ok {
			c.Model, c.UpdatedBy, c.UpdatedAt = r.Model, r.UpdatedByName, r.UpdatedAt.UTC()
		}
		c.Offered, c.DefaultOffered = isOffered(c.Model), isOffered(c.Default)
		v.Items = append(v.Items, c)
	}
	return v, nil
}

// Choose tries the model for the job and saves it, or puts the job back to its default (reset, or the default chosen).
// The try happens before the save, outside its transaction.
func (m Models) Choose(ctx context.Context, p *auth.Principal, key, model string, reset bool) error {
	pp, ok := purposeOf(key)
	if !ok {
		return &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "There is no such AI job."}
	}
	model = strings.TrimSpace(model)
	if model == pp.fallback {
		reset = true
	}
	if !reset {
		if !modelID.MatchString(model) {
			return fieldProblem("Choose a model from the list.")
		}
		list, groqKey, problem := m.choices(ctx)
		if problem != nil {
			return &httpapi.Problem{Status: http.StatusServiceUnavailable, Code: "AI_NOT_READY", Message: problem.words}
		}
		found := false
		for _, c := range list {
			found = found || c.ID == model
		}
		if !found {
			return fieldProblem("Groq does not offer this model now. Choose another.")
		}
		if err := m.try(ctx, key, groqKey, model); err != nil {
			slog.InfoContext(ctx, fmt.Sprintf("AI model %s not chosen for %s, it could not do the job", model, pp.label), "error", err)
			return err
		}
	}
	return db.InTx(ctx, m.DB, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		before, err := q.GetAIModel(ctx, key)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			before = pp.fallback
		case err != nil:
			return fmt.Errorf("read the chosen AI model: %w", err)
		}
		if reset {
			err = q.ResetAIModel(ctx, key)
			model = pp.fallback
		} else {
			err = q.SaveAIModel(ctx, dbq.SaveAIModelParams{Purpose: key, Model: model, UpdatedBy: &p.StaffID})
		}
		if err != nil {
			return err
		}
		slog.InfoContext(ctx, fmt.Sprintf("AI model for %s chosen by %s", pp.label, p.FullName), "model", model, "default", reset)
		return audit.Record(ctx, q, audit.Entry{
			ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionAIModelChanged, Entity: audit.EntityAIModel, EntityID: key,
			Before: map[string]any{"job": pp.label, "model": before},
			After:  map[string]any{"job": pp.label, "model": model, "default": reset},
		})
	})
}

// try makes one small real call with the model, the way the job calls it, and says in words when it cannot do the job.
func (m Models) try(ctx context.Context, job, key, model string) error {
	var err error
	cant := "This model could not write in the shape the writing button needs. Choose another."
	if job == PurposeBillReading {
		err = m.Reader.Try(ctx, key, model)
		cant = "This model could not read a picture. Choose another."
	} else {
		// Shop search's answer is a JSON object too, so the writing try proves a model can do it.
		err = m.Writer.Try(ctx, key, model)
		if job == PurposeShopSearch {
			cant = "This model could not answer in the shape the store's search needs. Choose another."
		}
	}
	var refused *groq.Refused
	switch {
	case err == nil:
		return nil
	case errors.As(err, &refused):
		// Groq's own reason is technical ("messages[0].content must be a string"): the log keeps it, the screen says
		// what it means.
		slog.InfoContext(ctx, "Groq refused the model it was asked to try", "model", model, "reason", refused.Reason)
		return fieldProblem(cant)
	case errors.Is(err, groq.ErrGone):
		return fieldProblem("Groq does not offer this model now. Choose another.")
	case errors.Is(err, ErrBusy), errors.Is(err, billread.ErrBusy), errors.Is(err, context.DeadlineExceeded):
		return &httpapi.Problem{Status: http.StatusServiceUnavailable, Code: "AI_BUSY", Message: "Groq is busy, so the model could not be tried. Try again in a minute."}
	case errors.Is(err, ErrRefusedKey), errors.Is(err, billread.ErrRefusedKey):
		return &httpapi.Problem{Status: http.StatusConflict, Code: "AI_NOT_READY", Message: "Groq did not accept the saved key. Check it in Integrations."}
	case errors.Is(err, ErrBadAnswer), errors.Is(err, billread.ErrUnreadable):
		return fieldProblem(cant)
	}
	return err
}

func fieldProblem(msg string) error {
	return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: msg, Fields: map[string]string{"model": msg}}
}

// ModelRoutes registers GET /ai/models (everyone who sees the AI bots) and PUT /ai/models/{purpose} (owners and admins).
func ModelRoutes(r chi.Router, m Models) {
	r.With(auth.Require(auth.PermCatalogView)).Get("/ai/models", func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.FromContext(r.Context())
		v, err := m.View(r.Context(), p)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, v)
	})
	r.With(auth.Require(auth.PermAIManage), perPerson("That is a lot of models tried in a minute. Please wait a moment.")).
		Put("/ai/models/{purpose}", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Model string `json:"model"`
				Reset bool   `json:"reset"`
			}
			if !httpapi.Decode(w, r, &in) {
				return
			}
			if in.Model == "" && !in.Reset {
				msg := "Choose a model from the list."
				httpapi.Error(w, r, http.StatusBadRequest, "VALIDATION", msg, map[string]string{"model": msg})
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
			defer cancel()
			p, _ := auth.FromContext(ctx)
			if err := m.Choose(ctx, p, chi.URLParam(r, "purpose"), in.Model, in.Reset); err != nil {
				httpapi.Fail(w, r, err)
				return
			}
			v, err := m.View(ctx, p)
			if err != nil {
				httpapi.Fail(w, r, err)
				return
			}
			httpapi.JSON(w, http.StatusOK, v)
		})
}
