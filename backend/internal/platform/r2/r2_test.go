package r2

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNewNeedsCredentials(t *testing.T) {
	if _, err := New(Config{AccountID: "a", AccessKeyID: "k"}); err == nil {
		t.Fatal("a missing secret must be refused")
	}
}

func TestPresignSignsTypeAndLength(t *testing.T) {
	c, err := New(Config{AccountID: "acct", AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)
	up, err := c.PresignPut(context.Background(), "norave-private", "quarantine/abc", "image/png", 1234, 5*time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(up.URL)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "acct.r2.cloudflarestorage.com" || u.Path != "/norave-private/quarantine/abc" {
		t.Fatalf("path style address expected, got %s%s", u.Host, u.Path)
	}
	signed := u.Query().Get("X-Amz-SignedHeaders")
	for _, h := range []string{"content-type", "content-length", "host"} {
		if !strings.Contains(signed, h) {
			t.Errorf("%s is not signed (signed headers: %s)", h, signed)
		}
	}
	if u.Query().Get("X-Amz-Expires") != "300" {
		t.Errorf("expiry %q, want 300", u.Query().Get("X-Amz-Expires"))
	}
	if up.Headers["Content-Type"] != "image/png" || !up.Expires.Equal(now.Add(5*time.Minute)) {
		t.Fatalf("upload %+v", up)
	}
	if !strings.Contains(up.URL, "X-Amz-Signature=") || strings.Contains(up.URL, "SecretAccessKey") || strings.Contains(up.URL, "=secret") {
		t.Fatal("the address must carry a signature and never the secret key")
	}
}

func TestObjectCalls(t *testing.T) {
	objects := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			objects[r.URL.Path] = b
			w.WriteHeader(http.StatusOK)
		case http.MethodGet, http.MethodHead:
			b, ok := objects[r.URL.Path]
			if !ok {
				w.Header().Set("Content-Type", "application/xml")
				w.WriteHeader(http.StatusNotFound)
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(w, `<?xml version="1.0"?><Error><Code>NoSuchKey</Code><Message>missing</Message></Error>`)
				}
				return
			}
			w.Header().Set("Content-Type", "image/webp")
			w.Header().Set("Content-Length", strconv.Itoa(len(b)))
			if r.Method == http.MethodGet {
				_, _ = w.Write(b)
			}
		case http.MethodDelete:
			delete(objects, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	c, err := New(Config{AccountID: "acct", AccessKeyID: "k", SecretAccessKey: "s", Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if _, err := c.Head(ctx, "b", "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("head of a missing object: %v", err)
	}
	if _, err := c.Get(ctx, "b", "nope", 100); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get of a missing object: %v", err)
	}
	if err := c.Put(ctx, "b", "k", []byte("hello"), "image/webp", "public, max-age=1"); err != nil {
		t.Fatal(err)
	}
	info, err := c.Head(ctx, "b", "k")
	if err != nil || info.Size != 5 || info.ContentType != "image/webp" {
		t.Fatalf("head: %+v %v", info, err)
	}
	if got, err := c.Get(ctx, "b", "k", 5); err != nil || string(got) != "hello" {
		t.Fatalf("get: %q %v", got, err)
	}
	if _, err := c.Get(ctx, "b", "k", 4); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("a larger object must be refused: %v", err)
	}
	if err := c.Delete(ctx, "b", "k"); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, "b", "k"); err != nil {
		t.Fatalf("deleting a missing object is not an error: %v", err)
	}
	if _, err := c.Head(ctx, "b", "k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}
