package mail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func fake(t *testing.T, h http.HandlerFunc) *Resend {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	r := NewResend("re_test")
	r.Base = srv.URL
	return r
}

func TestSendPostsTheEmailWithTheAttachment(t *testing.T) {
	var got sendJSON
	r := fake(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/emails" || req.Method != http.MethodPost || req.Header.Get("Authorization") != "Bearer re_test" {
			t.Errorf("request: %s %s %q", req.Method, req.URL.Path, req.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(req.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(`{"id":"em_1"}`))
	})
	id, err := r.Send(context.Background(), Message{From: TestSender, To: "buyer@example.com", ReplyTo: "shop@example.com", Subject: "Invoice",
		Text: "Hello", Attachments: []Attachment{{FileName: "a.pdf", Content: []byte("%PDF-1")}}})
	if err != nil || id != "em_1" {
		t.Fatalf("Send = %q, %v", id, err)
	}
	if len(got.To) != 1 || got.To[0] != "buyer@example.com" || got.ReplyTo[0] != "shop@example.com" || len(got.Attachments) != 1 {
		t.Fatalf("body = %+v", got)
	}
	if b, _ := base64.StdEncoding.DecodeString(got.Attachments[0].Content); string(b) != "%PDF-1" {
		t.Fatalf("attachment = %q", b)
	}
}

func TestSendFailures(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   error
	}{
		{401, `{"name":"missing_api_key","message":"x"}`, ErrNotAuthorized},
		{403, `{"name":"invalid_api_key","message":"x"}`, ErrNotAuthorized},
		{429, `{"name":"rate_limit_exceeded"}`, ErrBusy},
		{500, ``, ErrUnreachable},
	}
	for _, c := range cases {
		r := fake(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		})
		if _, err := r.Send(context.Background(), Message{To: "a@b.co"}); !errors.Is(err, c.want) {
			t.Errorf("%d: err = %v, want %v", c.status, err, c.want)
		}
	}
	r := fake(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"name":"validation_error","message":"The example.com domain is not verified."}`))
	})
	_, err := r.Send(context.Background(), Message{To: "a@b.co"})
	var rej *RejectedError
	if !errors.As(err, &rej) || rej.Reason != "The example.com domain is not verified." {
		t.Fatalf("err = %v", err)
	}
	r = NewResend("k")
	r.Base = "http://127.0.0.1:1"
	if _, err := r.Send(context.Background(), Message{To: "a@b.co"}); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("unreachable: %v", err)
	}
}

func TestCheckAcceptsASendingOnlyKey(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		ok     bool
	}{
		{200, `{"data":[]}`, true},
		{401, `{"name":"restricted_api_key","message":"This API key is restricted to only send emails"}`, true},
		{401, `{"name":"invalid_api_key"}`, false},
	} {
		r := fake(t, func(w http.ResponseWriter, req *http.Request) {
			if req.URL.Path != "/domains" {
				t.Errorf("path %s", req.URL.Path)
			}
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		})
		if err := r.Check(context.Background()); (err == nil) != c.ok {
			t.Errorf("%d %s: err = %v", c.status, c.body, err)
		}
	}
}

// An address on a domain kept for tests (qa-owner@qa.invalid) can never get email: it is refused before anything is
// sent, so a test account never bounces back into the shop's inbox.
func TestNoMailboxOnTestDomains(t *testing.T) {
	r := fake(t, func(w http.ResponseWriter, _ *http.Request) { t.Error("Resend was called for a test address") })
	s := &SMTP{Host: "smtp.test", Port: 587, Dial: func(context.Context, string) (net.Conn, error) {
		t.Error("SMTP was dialled for a test address")
		return nil, errors.New("no")
	}}
	for _, to := range []string{"qa-owner@qa.invalid", "Test <test-ab12@example.invalid>", "a@shop.TEST", "a@x.example", "a@localhost"} {
		for name, send := range map[string]Sender{"resend": r, "smtp": s} {
			if _, err := send.Send(context.Background(), Message{From: TestSender, To: to, Subject: "Hi", Text: "Hi"}); !errors.Is(err, ErrNoMailbox) {
				t.Errorf("%s to %s: %v", name, to, err)
			}
		}
	}
	var rej *RejectedError
	if !errors.As(ErrNoMailbox, &rej) {
		t.Error("screens that show a refusal must be able to read it")
	}
	if NoMailbox("buyer@example.com") || NoMailbox("akash@gmail.com") || NoMailbox("not an address") {
		t.Error("a real or unreadable address is not a test address")
	}
}
