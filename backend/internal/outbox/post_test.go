package outbox_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
)

// Post signs the exact path and body the store checks, with a fresh UUID as the event id.
func TestPostSignsPathAndBody(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		want := outbox.Sign(key, outbox.Canonical(r.Method, r.URL.Path, r.Header.Get("X-Norave-Key-Id"), r.Header.Get("X-Norave-Timestamp"), r.Header.Get("X-Norave-Nonce"), body))
		if r.Header.Get("X-Norave-Signature") != want || r.URL.Path != "/internal/v1/orders/o1/refund" || !uuid.MatchString(r.Header.Get("X-Norave-Event-Id")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"status":"processed"}`))
	}))
	defer srv.Close()
	c, err := outbox.NewClient(srv.URL, []outbox.Key{{ID: "k1", Key: key}}, nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	code, reply, err := c.Post(context.Background(), "/internal/v1/orders/o1/refund", []byte(`{"reason":"asked"}`))
	if err != nil || code != http.StatusOK || string(reply) != `{"status":"processed"}` {
		t.Fatalf("Post = %d %q %v, want 200 with the store's answer", code, reply, err)
	}
}
