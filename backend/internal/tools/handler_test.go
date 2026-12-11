package tools

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/go-chi/chi/v5"
)

func TestCardSaveRouteRejectsInvalidRequestsBeforeStorage(t *testing.T) {
	r := chi.NewRouter()
	Routes(r, "http://localhost:3100", "https://norave.in", nil)
	for _, tc := range []struct {
		name, role, body string
		status           int
	}{
		{"viewer", auth.RoleViewer, `{}`, http.StatusForbidden},
		{"operations", auth.RoleOperations, `{}`, http.StatusForbidden},
		{"finance", auth.RoleFinance, `{}`, http.StatusForbidden},
		{"missing version", auth.RoleEditor, `{"defaults":{}}`, http.StatusUnprocessableEntity},
		{"missing defaults", auth.RoleEditor, `{"version":0}`, http.StatusUnprocessableEntity},
		{"negative version", auth.RoleEditor, `{"defaults":{},"version":-1}`, http.StatusUnprocessableEntity},
		{"shared name", auth.RoleOwner, `{"defaults":{"name":"Someone else"},"version":0}`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, "/tools/card/defaults", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{Role: tc.role}))
			out := httptest.NewRecorder()
			r.ServeHTTP(out, req)
			if out.Code != tc.status {
				t.Fatalf("got %d %s; want %d", out.Code, out.Body.String(), tc.status)
			}
		})
	}
}
