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

// A QA account works on development and staging runs. Production, and any run
// that was not told it may, blocks it. A real address is never blocked.
func TestQABlockedOnlyWhereNotAllowed(t *testing.T) {
	allowed := &Service{set: Settings{AllowQA: true}}
	blocked := &Service{set: Settings{}} // the zero value fails closed
	if allowed.qaBlocked("qa-owner@qa.invalid") {
		t.Error("a development or staging run must allow a QA account")
	}
	if !blocked.qaBlocked("qa-owner@qa.invalid") {
		t.Error("a run that is not told to allow QA accounts must block them")
	}
	for _, s := range []*Service{allowed, blocked} {
		if s.qaBlocked("simran@norave.in") {
			t.Error("a real account must never be blocked")
		}
	}
}
