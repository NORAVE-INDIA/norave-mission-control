package auth

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/httprate"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

// Per address limits (in memory, one process; Redis comes with S5c).
const (
	loginLimit   = 10
	secondLimit  = 20
	limitWindow  = 15 * time.Minute
	maxFailures  = 5
	lockDuration = 15 * time.Minute
)

// limitByIP allows n requests per window from one address, then answers 429
// RATE_LIMITED with Retry-After.
func limitByIP(n int) func(http.Handler) http.Handler {
	return httprate.LimitBy(n, limitWindow,
		func(r *http.Request) (string, error) { return logging.ClientKey(r), nil },
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			if w.Header().Get("Retry-After") == "" {
				w.Header().Set("Retry-After", strconv.Itoa(int(limitWindow.Seconds())))
			}
			httpapi.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Too many attempts. Please wait a while and try again.", nil)
		}),
	)
}
