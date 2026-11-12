package system

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func TestStatusReportsDatabaseState(t *testing.T) {
	cases := []struct {
		name string
		db   httpapi.Pinger
		want string
	}{
		{"no database", nil, "not_configured"},
		{"database down", fakeDB{errors.New("down")}, "unreachable"},
		{"database up", fakeDB{}, "ok"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := httpapi.NewRouter(httpapi.Deps{
				Env: "development", RateLimitPerMin: 100, RequestTimeout: time.Second, Started: time.Now(),
				// Sign in is covered in internal/app. This test is about the payload.
				RequireAuth: func(next http.Handler) http.Handler { return next },
				Mount: func(r chi.Router) {
					Routes(r, Info{Version: "test", Env: "development", Started: time.Now(), DB: tc.db})
				},
			})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/system/status", nil))
			var st Status
			if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || rec.Code != 200 {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
			if st.Database != tc.want || st.Service != "mission-control-api" || st.GoVersion == "" {
				t.Fatalf("bad status: %+v", st)
			}
		})
	}
}
