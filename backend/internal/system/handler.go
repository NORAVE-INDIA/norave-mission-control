// Package system reports how Mission Control itself is running, for the
// System card on the dashboard. From S3 it sits behind staff sign in.
package system

import (
	"context"
	"net/http"
	"runtime"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Status is the payload of GET /v1/system/status.
type Status struct {
	Service    string `json:"service"`
	Version    string `json:"version"`
	Env        string `json:"env"`
	GoVersion  string `json:"go_version"`
	StartedAt  string `json:"started_at"`
	UptimeS    int64  `json:"uptime_s"`
	Database   string `json:"database"`
	DatabaseMS int64  `json:"database_ms"`
}

// Info is what the handler needs to describe the running server.
type Info struct {
	Version string
	Env     string
	Started time.Time
	DB      httpapi.Pinger // nil when DATABASE_URL is empty
	// Runs answers the Jobs card (Phase 13a1); nil when there is no database.
	Runs *Runs
}

// Routes registers GET /system/status, GET /system/jobs and GET /system/services. It checks the database, so the
// dashboard calls it once per visit, never on a timer (Neon must be able to sleep).
func Routes(r chi.Router, in Info) {
	r.Get("/system/status", func(w http.ResponseWriter, r *http.Request) {
		st := Status{
			Service: "mission-control-api", Version: in.Version, Env: in.Env,
			GoVersion: runtime.Version(), StartedAt: in.Started.UTC().Format(time.RFC3339),
			UptimeS: int64(time.Since(in.Started).Seconds()), Database: "not_configured",
		}
		if in.DB != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			start := time.Now()
			if err := in.DB.Ping(ctx); err != nil {
				st.Database = "unreachable"
			} else {
				st.Database = "ok"
			}
			st.DatabaseMS = time.Since(start).Milliseconds()
		}
		httpapi.JSON(w, http.StatusOK, st)
	})
	if in.Runs == nil {
		return
	}
	r.Get("/system/jobs", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := in.Runs.Report(ctx, p)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, out)
	})
	r.Get("/system/services", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := in.Runs.Services(ctx, p)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, out)
	})
}
