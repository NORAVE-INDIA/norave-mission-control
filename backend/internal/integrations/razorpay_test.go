package integrations

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRazorpayMode(t *testing.T) {
	for id, want := range map[string]string{"rzp_test_abc": "test", "rzp_live_abc": "live", "rzp_abc": "", "": "", "RZP_TEST_abc": ""} {
		if got := RazorpayMode(id); got != want {
			t.Errorf("RazorpayMode(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestRazorpayTester(t *testing.T) {
	var gotUser, gotPass string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotPass, _ = r.BasicAuth()
		if r.Method != http.MethodGet {
			t.Errorf("method %s, the test must only read", r.Method)
		}
		if gotPass != "right" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"BAD_REQUEST_ERROR","description":"Authentication failed"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"entity":"collection","count":0,"items":[]}`))
	}))
	defer srv.Close()
	tester := RazorpayTester{URL: srv.URL}
	cases := []struct {
		name     string
		values   map[string]string
		ok, sure bool
		say      string
	}{
		{"nothing saved", map[string]string{}, false, false, "Save the key ID"},
		{"odd key", map[string]string{"key_id": "abc", "key_secret": "right"}, false, true, "should start with rzp_test_"},
		{"wrong secret", map[string]string{"key_id": "rzp_test_1", "key_secret": "wrong"}, false, true, "is wrong"},
		{"test keys", map[string]string{"key_id": "rzp_test_1", "key_secret": "right", "webhook_secret": "w"}, true, true, "test keys"},
		{"live keys", map[string]string{"key_id": "rzp_live_1", "key_secret": "right", "webhook_secret": "w"}, true, true, "live keys"},
		{"no webhook secret", map[string]string{"key_id": "rzp_test_1", "key_secret": "right"}, true, true, "Add the webhook secret"},
	}
	for _, c := range cases {
		out, err := tester.Test(context.Background(), c.values)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if out.OK != c.ok || out.Conclusive != c.sure || !strings.Contains(out.Message, c.say) {
			t.Errorf("%s: got %+v", c.name, out)
		}
	}
	if gotUser != "rzp_test_1" {
		t.Errorf("the key ID is the user name, got %q", gotUser)
	}
}

func TestRazorpayUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer srv.Close()
	for _, url := range []string{srv.URL, "http://127.0.0.1:1"} {
		out, err := RazorpayTester{URL: url}.Test(context.Background(), map[string]string{"key_id": "rzp_test_1", "key_secret": "x"})
		if err != nil || out.Conclusive || out.OK {
			t.Errorf("%s: no answer must not be a verdict, got %+v %v", url, out, err)
		}
	}
}
