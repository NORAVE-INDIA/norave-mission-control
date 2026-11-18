package integrations

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGoogleSignInTester(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		switch r.Form.Get("client_secret") {
		case "wrong":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client","error_description":"Unauthorized"}`))
		case "right":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"Malformed auth code."}`))
		case "mismatch":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"redirect_uri_mismatch"}`))
		case "deleted":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"deleted_client"}`))
		case "garbage":
			_, _ = w.Write([]byte(`oops`))
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	gt := GoogleSignInTester{URL: srv.URL}
	cases := []struct {
		id, secret string
		ok         bool
		conclusive bool
		message    string
	}{
		{"id", "wrong", false, true, "Google says the client ID or the client secret is wrong."},
		{"id", "right", true, true, "Google accepted the client ID and the client secret."},
		{"id", "deleted", false, true, "Google says this sign in client was deleted. Make a new one in the Google Cloud console."},
		{"id", "mismatch", false, false, "Google did not check the keys because the store's sign in address is not added to this client. Add it in the Google Cloud console and test again."},
		{"id", "garbage", false, false, "We could not get an answer from Google. Please try again in a moment."},
		{"id", "down", false, false, "We could not get an answer from Google. Please try again in a moment."},
		{"", "right", false, false, "Save the client ID and the client secret first."},
		{"id", "", false, false, "Save the client ID and the client secret first."},
	}
	for _, c := range cases {
		out, err := gt.Test(context.Background(), map[string]string{"client_id": c.id, "client_secret": c.secret})
		if err != nil || out.OK != c.ok || out.Conclusive != c.conclusive || out.Message != c.message {
			t.Errorf("%q/%q: %+v, %v", c.id, c.secret, out, err)
		}
	}
	if out, _ := (GoogleSignInTester{URL: "http://127.0.0.1:1"}).Test(context.Background(), map[string]string{"client_id": "x", "client_secret": "y"}); out.OK || out.Conclusive {
		t.Fatalf("an unreachable Google must be inconclusive: %+v", out)
	}
}
