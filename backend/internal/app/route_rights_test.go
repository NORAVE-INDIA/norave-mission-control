package app

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// routeRights is every signed in route and whether it turns away a person whose role has no rights, from the real
// wiring.
func routeRights(t *testing.T) map[string]bool {
	t.Helper()
	cfg, err := config.Load(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	var deps httpapi.Deps
	Wire(&deps, Params{Config: cfg})
	r := chi.NewRouter()
	deps.Mount(r)
	out := map[string]bool{}
	err = chi.Walk(r, func(method, route string, h http.Handler, mws ...func(http.Handler) http.Handler) error {
		for i := len(mws) - 1; i >= 0; i-- {
			h = mws[i](h)
		}
		out[method+" "+route] = refusesNobody(h, method, route)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var routeParam = regexp.MustCompile(`\{[^}]+\}`)

// refusesNobody calls a route as a signed in person whose role has no rights and says whether its right check turned
// them away. It tests what the route does, not what its code is called: the compiler names an inlined check after
// the caller (Go 1.26 does, 1.27 did not), which once made this test pass on one Go and fail on another.
func refusesNobody(h http.Handler, method, route string) (refused bool) {
	// A route with no check reaches its handler, which has no database here and may panic: not refused.
	defer func() {
		if recover() != nil {
			refused = false
		}
	}()
	req := httptest.NewRequest(method, routeParam.ReplaceAllString(route, "00000000-0000-4000-8000-000000000000"), strings.NewReader("{}"))
	req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{StaffID: "00000000-0000-4000-8000-000000000001", Role: "nobody"}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), "Your role does not allow this.")
}

// signedInOnly are the routes any signed in person may call, each for a reason; every other route must name the right
// it needs (Phase 14a). A new route without a right fails here until it gets one or a reason is written below.
var signedInOnly = map[string]string{
	"GET /auth/sessions":                 "a person's own sessions",
	"DELETE /auth/sessions/{id}":         "a person's own sessions",
	"POST /auth/sessions/revoke-others":  "a person's own sessions",
	"POST /auth/logout":                  "a person's own sign out",
	"POST /auth/step-up":                 "a person confirms themselves",
	"POST /auth/step-up/passkey/options": "a person confirms themselves with Face ID",
	"POST /auth/step-up/passkey":         "a person confirms themselves with Face ID",
	"GET /auth/passkeys":                 "a person's own passkeys",
	"POST /auth/passkeys/options":        "a person's own passkeys, a fresh confirmation asked",
	"POST /auth/passkeys":                "a person's own passkeys",
	"DELETE /auth/passkeys/{id}":         "a person's own passkeys",
	"POST /auth/password/change":         "a person's own password, the current one asked",
	"POST /auth/recovery-codes":          "a person's own recovery codes",
	"POST /auth/login-code/setup":        "a person's own login code",
	"POST /auth/login-code/on":           "a person's own login code",
	"POST /auth/login-code/off":          "a person's own login code, the current code asked",
	"PUT /auth/pins":                     "a person's own pinned pages",
	"GET /account/avatar/image":          "a person's own picture",
	"POST /account/avatar/uploads":       "a person's own picture",
	"PUT /account/avatar":                "a person's own picture",
	"DELETE /account/avatar":             "a person's own picture",
	// Mission Control by MCP (Phase 18): a person connects apps to their own account and sees or ends their own; an
	// owner sees and ends anyone's, checked in the handler.
	"GET /mcp/connect":                    "a person connects an app to their own account",
	"POST /mcp/connect":                   "a person connects an app to their own account, with a fresh code",
	"POST /mcp/connect/deny":              "a person turns down an app asking for their own account",
	"GET /mcp/connections":                "a person's own connected apps; everyone's for owners, checked in the handler",
	"DELETE /mcp/connections/{id}":        "a person's own connected app; anyone's for owners, checked in the handler",
	"PUT /mcp/connections/{id}/ask-first": "an owner's own connected app, with a fresh code, checked in the handler",
	"POST /mcp/approvals/check":           "a person reads a step their own app asked them to approve, found by its key",
	"POST /mcp/approvals/approve":         "a person approves their own app's step, with a fresh code",
	"POST /mcp/approvals/cancel":          "a person turns down their own app's step",
	"GET /news":                           "a person's own Blinking Dots, each kind filtered by its right on the server",
	"POST /news/seen":                     "a person's own Blinking Dots",
	"POST /news/seen-all":                 "a person's own Blinking Dots",
	"POST /news/looked":                   "a person's own Blinking Dots",
	"POST /news/forget":                   "a person's own Blinking Dots",
	"GET /search":                         "every kind of result checks its own right (internal/search/sources.go)",
	"POST /ai/text":                       "each field names its right and the handler checks it; a per person limit",
	"POST /ai/transcribe":                 "voice typing for catalog.manage or price.change, checked in the handler; a per person limit",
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
	for k, refused := range routes {
		if !refused && signedInOnly[k] == "" {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("routes any signed in person can call, with no right and no reason:\n%s", strings.Join(missing, "\n"))
	}
	for k := range signedInOnly {
		refused, ok := routes[k]
		if !ok {
			t.Errorf("%s is listed but no longer exists: take it off the list", k)
		}
		// The probe's own check: a route with no right must get through, or the probe could not see a missing one.
		if refused {
			t.Errorf("%s is listed as open to every signed in person but turned away a person with no rights", k)
		}
	}
	if n := countRefused(routes); n < 200 {
		t.Errorf("only %d routes turned away a person with no rights: the probe is not reaching the checks", n)
	}
}

func countRefused(routes map[string]bool) int {
	n := 0
	for _, refused := range routes {
		if refused {
			n++
		}
	}
	return n
}
