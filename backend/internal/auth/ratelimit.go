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
	maxFailures  = 5  // wrong tries in a row from one address on one account
	maxAccount   = 20 // wrong tries in a row on one account from any addresses
	lockDuration = 15 * time.Minute
)

// limits are the sign in tries: per address on the sign in page, on the code
// and invite steps, and wrong passwords or codes before an account locks.
type limits struct {
	login, second int
	failures      int32 // per address on one account
	account       int32 // the whole account
}

// looseLimits are for local and staging only (Settings.LooseSignInLimits), never production.
var looseLimits = limits{login: 100, second: 200, failures: 100, account: 400}

// limitsFor picks the loose limits only when asked for, else the strict ones above.
func limitsFor(loose bool) limits {
	if loose {
		return looseLimits
	}
	return limits{login: loginLimit, second: secondLimit, failures: maxFailures, account: maxAccount}
}

// limits returns the sign in limits for this run.
func (s *Service) limits() limits { return limitsFor(s.set.LooseSignInLimits) }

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
