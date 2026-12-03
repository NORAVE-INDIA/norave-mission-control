package catalog

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Changing a barcode asks for a fresh confirmation before anything else, and only owners and admins reach it; the
// service is never called in these cases (it has no database here).
func TestChangeBarcodeRouteAsksFirst(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	r := chi.NewRouter()
	BarcodeRoutes(r, &Service{}, auth.RequireStepUp(func() time.Time { return now }))
	send := func(role string, stepUp *time.Time) (int, string) {
		req := httptest.NewRequest(http.MethodPost, "/variants/01a23d0d-b35b-7e31-b183-1eb9eeab66b6/barcode/change", strings.NewReader(`{}`))
		req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{StaffID: "x", Role: role, StepUpAt: stepUp, TwoFactorOn: true}))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var body struct {
			Error struct{ Code string } `json:"error"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		return w.Code, body.Error.Code
	}
	if code, why := send("owner", nil); code != http.StatusForbidden || why != "STEP_UP_REQUIRED" {
		t.Errorf("owner without a fresh confirmation: %d %s, want 403 STEP_UP_REQUIRED", code, why)
	}
	old := now.Add(-time.Hour)
	if code, why := send("owner", &old); code != http.StatusForbidden || why != "STEP_UP_REQUIRED" {
		t.Errorf("owner with an old confirmation: %d %s, want 403 STEP_UP_REQUIRED", code, why)
	}
	fresh := now.Add(-time.Minute)
	if code, why := send("editor", &fresh); code != http.StatusForbidden || why == "STEP_UP_REQUIRED" {
		t.Errorf("editor: %d %s, want refused for the role", code, why)
	}
}
