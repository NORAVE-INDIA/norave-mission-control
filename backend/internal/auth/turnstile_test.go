package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCloudflareTurnstile(t *testing.T) {
	var gotForm map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotForm = map[string]string{"secret": r.Form.Get("secret"), "response": r.Form.Get("response"), "remoteip": r.Form.Get("remoteip")}
		switch r.Form.Get("response") {
		case "good":
			_, _ = w.Write([]byte(`{"success":true}`))
		case "bad":
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
		case "garbage":
			_, _ = w.Write([]byte(`not json`))
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	c := Cloudflare{Secret: "s3", URL: srv.URL}

	tests := []struct {
		token   string
		want    bool
		wantErr bool
	}{
		{"good", true, false},
		{"bad", false, false},
		{"garbage", false, true},
		{"down", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.token, func(t *testing.T) {
			got, err := c.Verify(context.Background(), tt.token, "203.0.113.5")
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Fatalf("Verify = %v, %v", got, err)
			}
		})
	}
	if gotForm["secret"] != "s3" || gotForm["remoteip"] != "203.0.113.5" {
		t.Fatalf("form fields wrong: %v", gotForm)
	}
	if _, err := (Cloudflare{Secret: "s", URL: "http://127.0.0.1:1"}).Verify(context.Background(), "x", ""); err == nil {
		t.Fatal("an unreachable endpoint must be an error, not a pass")
	}
}

// Production refuses Cloudflare's test secrets wherever they come from, and a token solved on another site fails.
func TestCloudflareRefusesTestSecretsAndOtherSites(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_ = r.ParseForm()
		host := "mc.example.com"
		if r.Form.Get("response") == "elsewhere" {
			host = "evil.example"
		}
		if r.Form.Get("secret") == "test" {
			host = "example.com" // what Cloudflare's test secrets always answer
		}
		_, _ = w.Write([]byte(`{"success":true,"hostname":"` + host + `"}`))
	}))
	defer srv.Close()
	isTest := func(s string) bool { return s == "test" }
	ctx := context.Background()

	vault := func(context.Context) (string, error) { return "test", nil }
	prod := Cloudflare{Secret: "real", SecretFunc: vault, URL: srv.URL, RefuseTests: true, IsTest: isTest, Hostname: "mc.example.com"}
	if ok, err := prod.Verify(ctx, "good", ""); ok || err == nil || calls != 0 {
		t.Fatalf("a test secret saved in the Vault must fail closed in production: %v %v (calls %d)", ok, err, calls)
	}

	site := Cloudflare{Secret: "real", URL: srv.URL, IsTest: isTest, Hostname: "MC.example.com"}
	if ok, err := site.Verify(ctx, "good", ""); !ok || err != nil {
		t.Fatalf("a token from our own site: %v %v", ok, err)
	}
	if ok, err := site.Verify(ctx, "elsewhere", ""); ok || err != nil {
		t.Fatalf("a token from another site must fail: %v %v", ok, err)
	}
	local := Cloudflare{Secret: "test", URL: srv.URL, IsTest: isTest, Hostname: "localhost"}
	if ok, err := local.Verify(ctx, "good", ""); !ok || err != nil {
		t.Fatalf("a local run on the test secret still signs in: %v %v", ok, err)
	}
}

func TestLockedProblemMessage(t *testing.T) {
	now := mustTime(t, "2026-11-12T09:00:00Z") // 2:30 PM IST
	p := lockedProblem(now.Add(15*60*1e9), now)
	if p.Status != 429 || p.Code != "ACCOUNT_LOCKED" || p.RetryAfter.Minutes() != 15 {
		t.Fatalf("%+v", p)
	}
	if want := "Too many wrong attempts. Please try again after 2:45 PM."; p.Message != want {
		t.Fatalf("message = %q, want %q", p.Message, want)
	}
}

func TestCloudflareUsesTheVaultSecretWhenThereIsOne(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = r.Form.Get("secret")
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()
	vaultValue := ""
	c := Cloudflare{Secret: "from-env", URL: srv.URL, SecretFunc: func(context.Context) (string, error) { return vaultValue, nil }}
	if _, err := c.Verify(context.Background(), "t", ""); err != nil || got != "from-env" {
		t.Fatalf("nothing in the Vault must fall back to the environment, used %q (%v)", got, err)
	}
	vaultValue = "from-vault"
	if _, err := c.Verify(context.Background(), "t", ""); err != nil || got != "from-vault" {
		t.Fatalf("the Vault secret must win, used %q (%v)", got, err)
	}
}

func TestCloudflareFailsClosedWhenTheSavedSecretCannotBeRead(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()
	c := Cloudflare{Secret: "from-env", URL: srv.URL, SecretFunc: func(context.Context) (string, error) {
		return "", errors.New("unreadable")
	}}
	ok, err := c.Verify(context.Background(), "t", "")
	if err == nil || ok || called {
		t.Fatalf("an unreadable saved secret must stop the check, not use the environment (ok=%v err=%v called=%v)", ok, err, called)
	}
}
