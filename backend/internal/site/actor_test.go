package site

import (
	"net/http/httptest"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// The owner moved the store design switch on staging and was told only owners and admins may: the person saving
// reached the service without their role. The role must travel with them.
func TestActorOfCarriesTheRole(t *testing.T) {
	r := httptest.NewRequest("PUT", "/v1/site/draft", nil)
	r = r.WithContext(auth.WithPrincipal(r.Context(), &auth.Principal{StaffID: "s1", FullName: "Simran", Role: auth.RoleOwner}))
	a := actorOf(r)
	if a.Role != auth.RoleOwner {
		t.Fatalf("role = %q, want owner", a.Role)
	}
	if err := designAllowed(a, map[string]any{"design": designCurrent}, map[string]any{"design": designEveryone}); err != nil {
		t.Fatalf("an owner must move the store design: %v", err)
	}
}
