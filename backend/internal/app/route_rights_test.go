package app

import (
	"net/http"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// routeRights is every signed in route with the role checks on it, from the real wiring.
func routeRights(t *testing.T) map[string][]string {
	t.Helper()
	cfg, err := config.Load(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	var deps httpapi.Deps
	Wire(&deps, Params{Config: cfg})
	r := chi.NewRouter()
	deps.Mount(r)
	out := map[string][]string{}
	err = chi.Walk(r, func(method, route string, _ http.Handler, mws ...func(http.Handler) http.Handler) error {
		var checks []string
		for _, mw := range mws {
			name := runtime.FuncForPC(reflect.ValueOf(mw).Pointer()).Name()
			if strings.Contains(name, "auth.Require.") || strings.Contains(name, "auth.RequireAny") {
				checks = append(checks, name)
			}
		}
		out[method+" "+route] = checks
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// signedInOnly are the routes any signed in person may call, each for a reason; every other route must name the right
// it needs (Phase 14a). A new route without a right fails here until it gets one or a reason is written below.
var signedInOnly = map[string]string{
	"GET /auth/sessions":                "a person's own sessions",
	"DELETE /auth/sessions/{id}":        "a person's own sessions",
	"POST /auth/sessions/revoke-others": "a person's own sessions",
	"POST /auth/logout":                 "a person's own sign out",
	"POST /auth/step-up":                "a person confirms themselves",
	"POST /auth/password/change":        "a person's own password, the current one asked",
	"POST /auth/recovery-codes":         "a person's own recovery codes",
	"POST /auth/login-code/setup":       "a person's own login code",
	"POST /auth/login-code/on":          "a person's own login code",
	"POST /auth/login-code/off":         "a person's own login code, the current code asked",
	"PUT /auth/pins":                    "a person's own pinned pages",
	"GET /account/avatar/image":         "a person's own picture",
	"POST /account/avatar/uploads":      "a person's own picture",
	"PUT /account/avatar":               "a person's own picture",
	"DELETE /account/avatar":            "a person's own picture",
	"GET /news":                         "a person's own Blinking Dots, each kind filtered by its right on the server",
	"POST /news/seen":                   "a person's own Blinking Dots",
	"POST /news/seen-all":               "a person's own Blinking Dots",
	"POST /news/looked":                 "a person's own Blinking Dots",
	"POST /news/forget":                 "a person's own Blinking Dots",
	"GET /search":                       "every kind of result checks its own right (internal/search/sources.go)",
	"POST /ai/text":                     "each field names its right and the handler checks it; a per person limit",
}

func TestEveryRouteNamesItsRight(t *testing.T) {
	routes := routeRights(t)
	if len(routes) < 100 {
		t.Fatalf("only %d routes found: the wiring was not walked", len(routes))
	}
	for _, k := range []string{"GET /vault", "GET /integrations", "PUT /finance/eway"} {
		if _, ok := routes[k]; !ok {
			t.Errorf("%s was not walked: part of the wiring is missing from this check", k)
		}
	}
	var missing []string
	for k, v := range routes {
		if len(v) == 0 && signedInOnly[k] == "" {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("routes any signed in person can call, with no right and no reason:\n%s", strings.Join(missing, "\n"))
	}
	for k := range signedInOnly {
		if _, ok := routes[k]; !ok {
			t.Errorf("%s is listed but no longer exists: take it off the list", k)
		}
	}
}
