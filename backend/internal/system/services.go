package system

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Service states. Colour is never the only sign: the screen says each in words.
const (
	StateOK       = "ok"
	StateProblem  = "problem"
	StateNotSetUp = "not_set_up"
	StateUnknown  = "unknown" // set up, nothing to go on yet
)

// ServiceRow is one outside service on System's Services card (Phase 13a2): its state and the fact behind it. What
// names the fact (the screen words it): sent, retrying, none_sent; uploaded, no_uploads; read, not_answering,
// not_read, job_failed; tested_ok, tested_long_ago, tested_failed, untested; not_set_up.
type ServiceRow struct {
	Key   string     `json:"key"`
	Name  string     `json:"name"`
	State string     `json:"state"`
	What  string     `json:"what"`
	At    *time.Time `json:"at"`
	Count int32      `json:"count"`
}

// ServicesReport is the Services card, and whether this person may open Integrations to fix one.
type ServicesReport struct {
	Services []ServiceRow `json:"services"`
	CanFix   bool         `json:"can_fix"`
}

// tested are the services known by their last connection test on Integrations.
var tested = []struct{ key, name string }{
	{integrations.GmailKey, "Email (Gmail)"},
	{integrations.ShiprocketKey, "Couriers (Shiprocket)"},
	{integrations.GroqKey, "AI writing (Groq)"},
}

// Services reads what is already kept about each outside service; a visit calls none of them.
func (r *Runs) Services(ctx context.Context, p *auth.Principal) (ServicesReport, error) {
	if p == nil || !p.May(auth.PermSystemView) {
		return ServicesReport{}, &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Your role does not allow this."}
	}
	f, err := r.q.ServiceFacts(ctx)
	if err != nil {
		return ServicesReport{}, fmt.Errorf("read service facts: %w", err)
	}
	var upload *time.Time
	if t, err := r.q.LastReadyUpload(ctx); err == nil {
		upload = &t
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return ServicesReport{}, fmt.Errorf("read last upload: %w", err)
	}
	saved, err := r.q.SavedIntegrations(ctx)
	if err != nil {
		return ServicesReport{}, fmt.Errorf("read saved integrations: %w", err)
	}
	tests, err := r.q.ListIntegrationTests(ctx)
	if err != nil {
		return ServicesReport{}, fmt.Errorf("read integration tests: %w", err)
	}
	// The job that reads Razorpay (13a1): a run that did not finish says more than an old good read.
	var payoutsJob *dbq.JobRunsLastRow
	if runs, err := r.q.JobRunsLast(ctx, dbq.JobRunsLastParams{DayAgo: r.now(), Jobs: []string{"razorpay_settlements"}}); err != nil {
		return ServicesReport{}, fmt.Errorf("read the payouts job: %w", err)
	} else if len(runs) > 0 {
		payoutsJob = &runs[0]
	}
	out := ServicesReport{CanFix: p.May(auth.PermIntegrationsView), Services: []ServiceRow{
		storeRow(f.StoreSentAt, f.StoreRetrying),
		storageRow(r.media, upload),
		razorpayRow(slices.Contains(saved, integrations.RazorpayKey), f.RazorpayOkAt, f.RazorpayTryAt, f.RazorpayProblem, payoutsJob),
	}}
	for _, t := range tested {
		out.Services = append(out.Services, testedRow(t.key, t.name, slices.Contains(saved, t.key), tests, r.now()))
	}
	return out, nil
}

// TestFresh is how long a passed connection test counts as working; older, it may have changed since (a key that
// expired, settings saved from another copy of Mission Control), so the card asks for a new test.
const TestFresh = 7 * 24 * time.Hour

// testedRow: a service known by its last connection test (Integrations' Test button).
func testedRow(key, name string, saved bool, tests []dbq.VaultIntegrationTest, now time.Time) ServiceRow {
	row := ServiceRow{Key: key, Name: name}
	i := slices.IndexFunc(tests, func(x dbq.VaultIntegrationTest) bool { return x.IntegrationKey == key })
	switch {
	case !saved:
		row.State, row.What = StateNotSetUp, "not_set_up"
	case i < 0:
		row.State, row.What = StateUnknown, "untested"
	case tests[i].Ok && now.Sub(tests[i].TestedAt) > TestFresh:
		at := tests[i].TestedAt
		row.State, row.What, row.At = StateUnknown, "tested_long_ago", &at
	case tests[i].Ok:
		at := tests[i].TestedAt
		row.State, row.What, row.At = StateOK, "tested_ok", &at
	default:
		at := tests[i].TestedAt
		row.State, row.What, row.At = StateProblem, "tested_failed", &at
	}
	return row
}

// storeRow: a change the store did not answer is being tried again (a problem), else the last change it took.
func storeRow(sent *time.Time, retrying int32) ServiceRow {
	row := ServiceRow{Key: "store", Name: "The store", At: sent}
	switch {
	case retrying > 0:
		row.State, row.What, row.Count = StateProblem, "retrying", retrying
	case sent != nil:
		row.State, row.What = StateOK, "sent"
	default:
		row.State, row.What = StateUnknown, "none_sent"
	}
	return row
}

// storageRow: file storage is set up in the server's settings; the last finished upload shows it answered.
func storageRow(configured bool, upload *time.Time) ServiceRow {
	row := ServiceRow{Key: "storage", Name: "File storage", At: upload}
	switch {
	case !configured:
		row.State, row.What, row.At = StateNotSetUp, "not_set_up", nil
	case upload != nil:
		row.State, row.What = StateOK, "uploaded"
	default:
		row.State, row.What = StateUnknown, "no_uploads"
	}
	return row
}

// razorpayRow: Razorpay is a problem when its last try came after its last good read and left a problem, or when the
// job that reads it last did not finish after that read.
func razorpayRow(saved bool, ok, try *time.Time, problem string, job *dbq.JobRunsLastRow) ServiceRow {
	row := ServiceRow{Key: integrations.RazorpayKey, Name: "Payments (Razorpay)"}
	switch {
	case !saved:
		row.State, row.What = StateNotSetUp, "not_set_up"
	case job != nil && job.Outcome == "failed" && (ok == nil || job.StartedAt.After(*ok)):
		at := job.StartedAt
		row.State, row.What, row.At = StateProblem, "job_failed", &at
	case problem != "" && try != nil && (ok == nil || try.After(*ok)):
		row.State, row.What, row.At = StateProblem, "not_answering", try
	case ok != nil:
		row.State, row.What, row.At = StateOK, "read", ok
	default:
		row.State, row.What = StateUnknown, "not_read"
	}
	return row
}
