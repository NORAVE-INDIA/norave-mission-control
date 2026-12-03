package live

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type rooms struct {
	mu    sync.Mutex
	notes []map[string]string
	auth  []string
}

func (r *rooms) server(t *testing.T) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var n map[string]string
		_ = json.NewDecoder(req.Body).Decode(&n)
		r.mu.Lock()
		r.notes = append(r.notes, n)
		r.auth = append(r.auth, req.Header.Get("Authorization"))
		r.mu.Unlock()
	}))
	t.Cleanup(s.Close)
	return s
}

func (r *rooms) wait(t *testing.T, n int) []map[string]string {
	t.Helper()
	for i := 0; i < 100; i++ {
		r.mu.Lock()
		got := append([]map[string]string(nil), r.notes...)
		r.mu.Unlock()
		if len(got) >= n {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("want %d notes", n)
	return nil
}

func TestAfterTellsTheRoomOnlyAboutSuccessfulChanges(t *testing.T) {
	r := &rooms{}
	n := New(r.server(t).URL, "s3cret-s3cret-s3cret-s3cret-s3cret")
	h := n.After(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/v1/orders/x/pack-fails" {
			w.WriteHeader(http.StatusConflict)
		}
	}))
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/v1/orders"},                    // a read
		{http.MethodPost, "/v1/orders/x/pack-fails"},      // refused
		{http.MethodPost, "/v1/news/seen"},                // no screen to tell
		{http.MethodPost, "/v1/orders/x/pack"},            // tells: orders
		{http.MethodPost, "/v1/complaints/t1/reply"},      // tells: complaints
		{http.MethodPost, "/v1/variants/v1/stock/adjust"}, // tells: stock
	} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(c.method, c.path, nil))
	}
	got := r.wait(t, 3)
	time.Sleep(50 * time.Millisecond)
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.notes) != 3 {
		t.Fatalf("want exactly 3 notes, got %v", r.notes)
	}
	topics := map[string]bool{}
	for _, n := range got {
		if n["room"] != "mc" || n["ref"] != "" {
			t.Fatalf("a note carries only the room and topic: %v", n)
		}
		topics[n["topic"]] = true
	}
	for _, want := range []string{"orders", "complaints", "stock"} {
		if !topics[want] {
			t.Errorf("missing a %s note: %v", want, got)
		}
	}
	for _, a := range r.auth {
		if a != "Bearer s3cret-s3cret-s3cret-s3cret-s3cret" {
			t.Fatalf("every note carries the secret, got %q", a)
		}
	}
}

func TestNoSettingsNoNotes(t *testing.T) {
	if New("", "x") != nil || New("https://live", "") != nil {
		t.Fatal("a missing setting turns live notes off")
	}
	var n *Notifier
	n.Send(context.Background(), "mc", "orders", "")
	called := false
	n.After(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/orders/x/pack", nil))
	if !called {
		t.Fatal("with live notes off, requests still go through")
	}
}

func TestTheAnswerIsSentBeforeTheNote(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(300 * time.Millisecond) }))
	t.Cleanup(slow.Close)
	n := New(slow.URL, "s3cret-s3cret-s3cret-s3cret-s3cret")
	rec := httptest.NewRecorder()
	n.After(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("packed")) })).
		ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/orders/x/pack", nil))
	if !rec.Flushed || rec.Body.String() != "packed" {
		t.Fatal("the answer must be flushed to the person before the note is sent")
	}
}

func TestEveryOrderPlaceIsCovered(t *testing.T) {
	for path, want := range map[string]string{
		"/v1/orders/x/pack": "orders", "/v1/finance/invoices/x/cancel": "orders", "/v1/delivery": "orders",
		"/v1/complaints/t/reply": "complaints", "/v1/batches/b/open": "batches", "/v1/variants/v/stock/adjust": "stock", "/v1/stock/receive": "stock",
		"/v1/news/seen": "", "/v1/team/invite": "",
	} {
		if got := topicOf(path); got != want {
			t.Errorf("topicOf(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestOneOrderAlsoTellsItsOwnRoom(t *testing.T) {
	const id = "3f1c2a9e-8b7d-4c6a-9e2f-1a2b3c4d5e6f"
	for path, want := range map[string]string{
		"/v1/orders/" + id + "/pack":  "order-" + id,
		"/v1/orders/" + id:            "order-" + id,
		"/v1/orders/pack-many":        "", // a group reaches the shopper through the store's order events
		"/v1/orders/NRV-1001/pack":    "", // never a name the rooms refuse
		"/v1/complaints/" + id + "/x": "",
		"/v1/orders/" + id + "x/pack": "",
	} {
		if got := orderRoom(path); got != want {
			t.Errorf("orderRoom(%q) = %q, want %q", path, got, want)
		}
	}
	r := &rooms{}
	h := New(r.server(t).URL, "s3cret-s3cret-s3cret-s3cret-s3cret").After(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/orders/"+id+"/ship", nil))
	got := r.wait(t, 2)
	if got[0]["room"] != "mc" || got[1]["room"] != "order-"+id || got[1]["topic"] != "orders" || got[1]["ref"] != "" {
		t.Fatalf("want the team's note, then the order's own: %v", got)
	}
}
