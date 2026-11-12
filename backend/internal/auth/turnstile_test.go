package auth

import (
	"context"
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

func TestLockedProblemMessage(t *testing.T) {
	now := mustTime(t, "2026-11-12T09:00:00Z") // 2:30 PM India time
	p := lockedProblem(now.Add(15*60*1e9), now)
	if p.Status != 429 || p.Code != "ACCOUNT_LOCKED" || p.RetryAfter.Minutes() != 15 {
		t.Fatalf("%+v", p)
	}
	if want := "Too many wrong attempts. Please try again after 2:45 PM."; p.Message != want {
		t.Fatalf("message = %q, want %q", p.Message, want)
	}
}
