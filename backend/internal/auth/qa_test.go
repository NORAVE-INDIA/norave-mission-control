package auth

import "testing"

func TestIsQAEmail(t *testing.T) {
	for _, tc := range []struct {
		email string
		want  bool
	}{
		{"qa-owner@qa.invalid", true},
		{"QA-Viewer@QA.Invalid", true},
		{"  qa-admin@qa.invalid  ", true},
		{"test-1234@example.invalid", false},
		{"simran@norave.in", false},
		{"qa.invalid@gmail.com", false},
		{"someone@notqa.invalid", false},
		{"", false},
	} {
		if got := IsQAEmail(tc.email); got != tc.want {
			t.Errorf("IsQAEmail(%q) = %v, want %v", tc.email, got, tc.want)
		}
	}
}

// A QA account works on a development run only. Everything else is blocked,
// and a real address is never blocked.
func TestQABlockedOnlyOutsideDevelopment(t *testing.T) {
	dev := &Service{set: Settings{Dev: true}}
	live := &Service{set: Settings{Dev: false}}
	if dev.qaBlocked("qa-owner@qa.invalid") {
		t.Error("a development run must allow a QA account")
	}
	if !live.qaBlocked("qa-owner@qa.invalid") {
		t.Error("outside development a QA account must be blocked")
	}
	for _, s := range []*Service{dev, live} {
		if s.qaBlocked("simran@norave.in") {
			t.Error("a real account must never be blocked")
		}
	}
}
