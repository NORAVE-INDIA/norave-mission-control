package logging

import (
	"strings"
	"testing"
)

func TestScrubPatterns(t *testing.T) {
	cases := map[string]string{
		`GET https://oauth2.googleapis.com/tokeninfo?id_token=abc.def.ghi&x=1`:   "abc.def.ghi",
		`postgres://norave:SuperSecretPw@db.example.com:5432/dev`:                "SuperSecretPw",
		`Authorization: Bearer abcdefghijklmnop1234`:                             "abcdefghijklmnop1234",
		`razorpay key rzp_test_ABCDEFGH12345678 rejected`:                        "rzp_test_ABCDEFGH",
		`resend key re_ABCDEFGHIJKLMNOP_12345678abcd bad`:                        "re_ABCDEFGHIJKLMNOP",
		`jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmN`:  "eyJhbGciOiJIUzI1NiJ9",
		`webhook ?signature=deadbeefcafebabe`:                                    "deadbeefcafebabe",
		`Post "http://api/v1/auth/password/reset/Zk3vQ9xT2mLpR7wYaB4nC8dE": EOF`: "Zk3vQ9xT2mLpR7wYaB4nC8dE",
	}
	for in, secret := range cases {
		out := Scrub(in)
		if strings.Contains(out, secret) {
			t.Errorf("secret %q survived: %q", secret, out)
		}
		if !strings.Contains(out, "[redacted]") {
			t.Errorf("no redaction marker: %q", out)
		}
	}
	for _, keep := range []string{"GET /v1/products/brown-belt 200", "Order NRV-1042 paid, ₹2,499 by UPI", "status=ok count=3"} {
		if Scrub(keep) != keep {
			t.Errorf("changed harmless text %q -> %q", keep, Scrub(keep))
		}
	}
}

func TestRegisteredSecretsAreRedacted(t *testing.T) {
	RegisterSecret("plain-looking-vault-value-91")
	RegisterSecret("abc") // too short, ignored
	got := Scrub("could not use plain-looking-vault-value-91 for abc")
	if got != "could not use [redacted] for abc" {
		t.Fatalf("got %q", got)
	}
}
