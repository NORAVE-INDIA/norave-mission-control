package httpapi

import (
	"context"
	"net/http"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// readyTTL is how long one database check answers /ready. The route is open to anyone, so a flood of calls
// pings the database at most once in this time instead of once per call.
const readyTTL = 5 * time.Second

// readyPingTimeout bounds one database check.
const readyPingTimeout = 3 * time.Second

// readyCache keeps the last database check, shared by every request. The check runs on its own deadline, never the
// caller's, so a caller that hangs up mid check can never leave "unreachable" behind for everyone else. Callers that
// arrive while a check runs wait for that same check instead of starting their own.
type readyCache struct {
	mu    sync.Mutex
	at    time.Time
	err   error
	group singleflight.Group
	now   func() time.Time // the clock; tests set it
}

func (c *readyCache) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// cached is the last answer while it is younger than readyTTL.
func (c *readyCache) cached() (error, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && c.clock().Sub(c.at) < readyTTL {
		return c.err, true
	}
	return nil, false
}

// check pings the database unless the last answer is younger than readyTTL. The caller waits at most until its own
// request ends; the check itself carries on and is kept for the next caller.
func (c *readyCache) check(ctx context.Context, db Pinger) error {
	if err, ok := c.cached(); ok {
		return err
	}
	done := c.group.DoChan("ping", func() (any, error) {
		pingCtx, cancel := context.WithTimeout(context.Background(), readyPingTimeout)
		defer cancel()
		err := db.Ping(pingCtx)
		c.mu.Lock()
		c.err, c.at = err, c.clock()
		c.mu.Unlock()
		return nil, err
	})
	select {
	case res := <-done:
		return res.Err
	case <-ctx.Done():
		return ctx.Err()
	}
}

type health struct {
	db      Pinger
	version string
	started time.Time
	cache   *readyCache // required: NewRouter always sets it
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
	if err := h.cache.check(r.Context(), h.db); err != nil {
		JSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready", "checks": map[string]string{"database": "unreachable"}})
		return
	}
	JSON(w, http.StatusOK, map[string]any{"status": "ready", "checks": map[string]string{"database": "ok"}})
}
