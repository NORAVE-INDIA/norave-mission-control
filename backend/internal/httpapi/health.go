package httpapi

import (
	"context"
	"net/http"
	"time"
)

type health struct {
	db      Pinger
	version string
	started time.Time
}

// live answers without touching the database, so the keep warm ping never
// wakes Neon.
func (h health) live(w http.ResponseWriter, _ *http.Request) {
	JSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"version":  h.version,
		"uptime_s": int(time.Since(h.started).Seconds()),
	})
}

// ready checks the database with a short deadline.
func (h health) ready(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		JSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready", "checks": map[string]string{"database": "not_configured"}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := h.db.Ping(ctx); err != nil {
		JSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready", "checks": map[string]string{"database": "unreachable"}})
		return
	}
	JSON(w, http.StatusOK, map[string]any{"status": "ready", "checks": map[string]string{"database": "ok"}})
}
