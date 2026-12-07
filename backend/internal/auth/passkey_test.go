package auth

import (
	"strings"
	"testing"
)

func TestRelyingPartyIsTheWebsiteAddress(t *testing.T) {
	tests := []struct {
		base, id, origin string
	}{
		{"https://e1upbb5jjr.norave.in", "e1upbb5jjr.norave.in", "https://e1upbb5jjr.norave.in"},
		{"https://e1upbb5jjr.norave.in/", "e1upbb5jjr.norave.in", "https://e1upbb5jjr.norave.in"},
		{"http://localhost:3200", "localhost", "http://localhost:3200"},
	}
	for _, tt := range tests {
		t.Run(tt.base, func(t *testing.T) {
			rp, err := relyingParty(tt.base)
			if err != nil {
				t.Fatal(err)
			}
			if rp.Config.RPID != tt.id || len(rp.Config.RPOrigins) != 1 || rp.Config.RPOrigins[0] != tt.origin {
				t.Fatalf("got %q %v, want %q [%q]", rp.Config.RPID, rp.Config.RPOrigins, tt.id, tt.origin)
			}
			if rp.Config.AuthenticatorSelection.UserVerification != "required" || rp.Config.AuthenticatorSelection.ResidentKey != "required" {
				t.Fatalf("every passkey must need the device check and live on the device: %+v", rp.Config.AuthenticatorSelection)
			}
		})
	}
	for _, bad := range []string{"", "localhost:3200", "ftp://norave.in", "https://"} {
		if _, err := relyingParty(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestPasskeyName(t *testing.T) {
	tests := map[string]string{
		"Safari on iPhone":         "Safari on iPhone",
		"  Chrome on Mac \n":       "Chrome on Mac",
		"Bell\u0007 and\u0000 nul": "Bell and nul",
		"":                         "Passkey",
		"   ":                      "Passkey",
		"\xff\xfe":                 "Passkey",
		strings.Repeat("é", 70):    strings.Repeat("é", 60),
	}
	for in, want := range tests {
		if got := passkeyName(in); got != want {
			t.Errorf("passkeyName(%q) = %q, want %q", in, got, want)
		}
	}
}
