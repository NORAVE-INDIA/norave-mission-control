package httpapi

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// readyTTL is how long one database check answers /ready. The route is open to anyone, so a flood of calls
// pings the database at most once in this time instead of once per call.
const readyTTL = 5 * time.Second

// readyCache keeps the last database check, shared by every request.
type readyCache struct {
	mu  sync.Mutex
	at  time.Time
	err error
	now func() time.Time
}

// check pings the database unless the last answer is younger than readyTTL. One caller pings at a time.
func (c *readyCache) check(ctx context.Context, db Pinger) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	if !c.at.IsZero() && now().Sub(c.at) < readyTTL {
		return c.err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	c.err, c.at = db.Ping(ctx), now()
	return c.err
}

type health struct {
	db      Pinger
	version string
	started time.Time
	cache   *readyCache // nil checks the database every time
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

// ready checks the database with a short deadline, at most once every readyTTL.
func (h health) ready(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		JSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready", "checks": map[string]string{"database": "not_configured"}})
		return
	}
	cache := h.cache
	if cache == nil {
		cache = &readyCache{}
	}
	if err := cache.check(r.Context(), h.db); err != nil {
		JSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready", "checks": map[string]string{"database": "unreachable"}})
		return
	}
	JSON(w, http.StatusOK, map[string]any{"status": "ready", "checks": map[string]string{"database": "ok"}})
}
