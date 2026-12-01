package integrations

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

func TestRegistry(t *testing.T) {
	storeName := regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
	seen := map[string]bool{}
	for _, in := range Registry() {
		if seen[in.Key] {
			t.Fatalf("duplicate integration %s", in.Key)
		}
		seen[in.Key] = true
		if !in.Live() {
			t.Errorf("%s: every integration is live since Shiprocket tracking (2 Dec 2026)", in.Key)
		}
		if in.Live() && in.Tester == nil {
			t.Errorf("%s is live and needs a tester", in.Key)
		}
		if !in.Live() && in.Tester != nil {
			t.Errorf("%s is not live and must not be testable", in.Key)
		}
		for _, f := range in.Fields {
			if f.Store && !storeName.MatchString(in.StoreName(f)) {
				t.Errorf("%s: bad store name %q", in.Key, in.StoreName(f))
			}
			if strings.Contains(in.ItemName(f), "\u2014") || strings.Contains(in.ItemName(f), "--") {
				t.Errorf("item name has a dash: %q", in.ItemName(f))
			}
		}
	}
	for _, key := range []string{"turnstile", GoogleSignInKey, "razorpay", "shiprocket", "resend", "gmail", "amazon", "google_places"} {
		if _, ok := Find(key); !ok {
			t.Errorf("%s missing", key)
		}
	}
	gs, _ := Find(GoogleSignInKey)
	if id, _ := gs.Field("client_id"); gs.StoreName(id) != "google_signin_client_id" || !id.Store || id.Secret {
		t.Fatalf("google sign in client ID field wrong: %+v", id)
	}
	if sec, _ := gs.Field("client_secret"); gs.StoreName(sec) != "google_signin_client_secret" || !sec.Store || !sec.Secret {
		t.Fatalf("google sign in secret field wrong: %+v", sec)
	}
	rp, _ := Find(RazorpayKey)
	for key, name := range map[string]string{"key_id": "razorpay_key_id", "key_secret": "razorpay_key_secret", "webhook_secret": "razorpay_webhook_secret"} {
		// The store reads exactly these names (S9a), so they must never change.
		if f, ok := rp.Field(key); !ok || !f.Store || rp.StoreName(f) != name || f.Secret == (key == "key_id") {
			t.Fatalf("razorpay %s field wrong: %+v", key, f)
		}
	}
	tr, _ := Find("turnstile")
	f, _ := tr.Field("secret_key")
	if !f.Secret || !f.Store || tr.StoreName(f) != "turnstile_secret_key" || tr.ItemKey(f) != "turnstile.secret_key" {
		t.Fatalf("turnstile secret field wrong: %+v", f)
	}
	f, _ = tr.Field("site_key")
	if f.Secret || tr.StoreName(f) != "turnstile_site_key" {
		t.Fatalf("turnstile site field wrong: %+v", f)
	}
}

func TestTurnstileTester(t *testing.T) {
	var secret string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		secret = r.Form.Get("secret")
		switch secret {
		case "wrong":
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-secret"]}`))
		case "right":
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
		case "garbage":
			_, _ = w.Write([]byte(`oops`))
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	tt := TurnstileTester{URL: srv.URL}
	cases := []struct {
		secret     string
		ok         bool
		conclusive bool
		message    string
	}{
		{"wrong", false, true, "Cloudflare says the secret key is wrong."},
		{"right", true, true, "Cloudflare accepted the secret key."},
		{"garbage", false, false, "We could not get an answer from Cloudflare. Please try again in a moment."},
		{"down", false, false, "We could not get an answer from Cloudflare. Please try again in a moment."},
		{"", false, false, "Save the secret key first."},
	}
	for _, c := range cases {
		out, err := tt.Test(context.Background(), map[string]string{"secret_key": c.secret})
		if err != nil || out.OK != c.ok || out.Conclusive != c.conclusive || out.Message != c.message {
			t.Errorf("secret %q: %+v, %v", c.secret, out, err)
		}
	}
	if out, _ := (TurnstileTester{URL: "http://127.0.0.1:1"}).Test(context.Background(), map[string]string{"secret_key": "x"}); out.OK || out.Conclusive {
		t.Fatalf("an unreachable Cloudflare must be inconclusive: %+v", out)
	}
}

func TestCleanValueAndHint(t *testing.T) {
	if v, why := cleanValue("  abc123  ", false); v != "abc123" || why != "" {
		t.Fatalf("trim: %q %q", v, why)
	}
	for _, bad := range []string{"a b", "a\nb", "a\x00b"} {
		if _, why := cleanValue(bad, false); why == "" {
			t.Errorf("%q must be refused", bad)
		}
	}
	// A field that allows spaces keeps them inside, and still refuses line breaks.
	if v, why := cleanValue(" NORAVE <invoices@norave.in> ", true); v != "NORAVE <invoices@norave.in>" || why != "" {
		t.Fatalf("sender with a name: %q %q", v, why)
	}
	for _, bad := range []string{"a\nb", "a\tb", "a\x00b"} {
		if _, why := cleanValue(bad, true); why == "" {
			t.Errorf("%q must be refused even where spaces are allowed", bad)
		}
	}
	if _, why := cleanValue(strings.Repeat("a", 9000), false); why != "TOO_LARGE" {
		t.Fatal("over 8 KB must be flagged")
	}
	if h := hintOf("0x4AAAAAAAAAAAabcd"); h == nil || *h != "abcd" {
		t.Fatalf("hint = %v", h)
	}
	if hintOf("short") != nil {
		t.Fatal("a short secret must show no hint")
	}
}

func TestResendTesterAndMailer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer good" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"name":"restricted_api_key"}`))
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"name":"invalid_api_key"}`))
	}))
	defer srv.Close()
	tester := ResendTester{Base: srv.URL}
	cases := []struct {
		values     map[string]string
		ok, sticks bool
	}{
		{map[string]string{}, false, false},
		{map[string]string{"api_key": "good"}, true, true},
		{map[string]string{"api_key": "good", "from": "NORAVE <invoices@example.com>"}, true, true},
		{map[string]string{"api_key": "good", "from": "not an address"}, false, true},
		{map[string]string{"api_key": "bad"}, false, true},
	}
	for _, c := range cases {
		out, err := tester.Test(context.Background(), c.values)
		if err != nil || out.OK != c.ok || out.Conclusive != c.sticks {
			t.Errorf("%v: %+v %v", c.values, out, err)
		}
	}
	if m := ResendMailer(map[string]string{}); m.Sender != nil {
		t.Fatal("no key must mean no sender")
	}
	if m := ResendMailer(map[string]string{"api_key": "k"}); m.Sender == nil || m.From != mail.TestSender {
		t.Fatalf("no sender address must use the test sender: %+v", m)
	}
	if m := ResendMailer(map[string]string{"api_key": "k", "from": "invoices@example.com"}); m.From != "invoices@example.com" {
		t.Fatalf("from = %q", m.From)
	}
}

// The Shiprocket check signs the API user in once and says plainly when the email or password is wrong.
func TestShiprocketTester(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["email"] == "api@example.invalid" && in["password"] == "right" {
			_, _ = w.Write([]byte(`{"token":"t"}`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	tester := ShiprocketTester{URL: srv.URL}
	ctx := context.Background()
	ok, err := tester.Test(ctx, map[string]string{"email": "api@example.invalid", "password": "right"})
	if err != nil || !ok.OK || !strings.Contains(ok.Message, "webhook token") {
		t.Errorf("accepted user without a webhook token: %+v %v", ok, err)
	}
	full, _ := tester.Test(ctx, map[string]string{"email": "api@example.invalid", "password": "right", "webhook_token": "x"})
	if !full.OK || strings.Contains(full.Message, "webhook token") {
		t.Errorf("accepted user with a token: %+v", full)
	}
	bad, _ := tester.Test(ctx, map[string]string{"email": "api@example.invalid", "password": "wrong"})
	if bad.OK || !bad.Conclusive || !strings.Contains(bad.Message, "wrong") {
		t.Errorf("wrong password: %+v", bad)
	}
	if empty, _ := tester.Test(ctx, map[string]string{}); empty.OK || empty.Conclusive {
		t.Errorf("nothing saved: %+v", empty)
	}
}
