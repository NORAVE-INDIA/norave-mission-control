package app_test

import (
	"crypto/hmac"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
)

// testHMACKey is the key the tests sign with: 32 bytes.
const testHMACKey = "0123456789abcdef0123456789abcdef"

// storeCall is one call the fake store accepted.
type storeCall struct {
	EventID       string   `json:"event_id"`
	Event         string   `json:"event"`
	Entity        string   `json:"entity"`
	EntityID      string   `json:"entity_id"`
	EntityVersion *int     `json:"entity_version"`
	Tags          []string `json:"tags"`
}

// fakeStore stands in for the deployed store: an httptest server that checks the signature the way the real one
// does and records what it was told. The tests never call a real store.
type fakeStore struct {
	srv *httptest.Server

	mu       sync.Mutex
	status   int // 0 means answer 200
	calls    []storeCall
	attempts int
	badSig   int
	nonces   map[string]bool
	tickets  []string // the team's ticket steps, path then body
	messages []string // campaign email calls, path then body
	returns  []string // the team's return steps (5b), path then body
}

func newFakeStore(t *testing.T) *fakeStore {
	t.Helper()
	f := &fakeStore{nonces: map[string]bool{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeStore) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 64*1024))
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	canon := outbox.Canonical(r.Method, r.URL.Path, r.Header.Get("X-Norave-Key-Id"), r.Header.Get("X-Norave-Timestamp"), r.Header.Get("X-Norave-Nonce"), body)
	want := outbox.Sign([]byte(testHMACKey), canon)
	got := r.Header.Get("X-Norave-Signature")
	gotMAC, _ := hex.DecodeString(strings.TrimPrefix(got, "v1="))
	wantMAC, _ := hex.DecodeString(strings.TrimPrefix(want, "v1="))
	nonce := r.Header.Get("X-Norave-Nonce")
	ticket := strings.HasPrefix(r.URL.Path, "/internal/v1/tickets/")
	message := r.URL.Path == "/internal/v1/messages/email" || r.URL.Path == "/internal/v1/messages/preview"
	ret := strings.HasPrefix(r.URL.Path, "/internal/v1/orders/") && strings.Contains(r.URL.Path, "/returns/")
	if r.Method != http.MethodPost || (r.URL.Path != outbox.EventsPath && !ticket && !message && !ret) || !hmac.Equal(gotMAC, wantMAC) || f.nonces[nonce] {
		f.badSig++
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.nonces[nonce] = true
	if f.status != 0 && f.status != http.StatusOK {
		w.WriteHeader(f.status)
		return
	}
	if ticket { // the store writes the step down and emails the shopper; here it is only kept
		f.tickets = append(f.tickets, r.URL.Path+" "+string(body))
		_, _ = w.Write([]byte(`{"done":true}`))
		return
	}
	if ret { // the store moves the request and emails the shopper; here the step is only kept
		f.returns = append(f.returns, r.URL.Path+" "+string(body))
		_, _ = w.Write([]byte(`{"done":true}`))
		return
	}
	if message { // the store queues the email or draws its letter; here the call is kept and answered
		f.messages = append(f.messages, r.URL.Path+" "+string(body))
		if strings.HasSuffix(r.URL.Path, "/preview") {
			_, _ = w.Write([]byte(`{"subject":"Preview","html":"<p>Preview</p>","text":"Preview"}`))
			return
		}
		_, _ = w.Write([]byte(`{"queued":1}`))
		return
	}
	var c storeCall
	if err := json.Unmarshal(body, &c); err != nil || c.EventID != r.Header.Get("X-Norave-Event-Id") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	f.calls = append(f.calls, c)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"received":true,"duplicate":false,"purged":0}`))
}

func (f *fakeStore) setStatus(code int) {
	f.mu.Lock()
	f.status = code
	f.mu.Unlock()
}

// told returns the calls about one entity id that the store accepted.
func (f *fakeStore) told(entityID string) []storeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []storeCall
	for _, c := range f.calls {
		if c.EntityID == entityID {
			out = append(out, c)
		}
	}
	return out
}

// returnSteps returns the team's return steps the store took, each its path then its body.
func (f *fakeStore) returnSteps() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.returns...)
}

// ticketSteps returns the team's ticket steps the store took, each its path then its body.
func (f *fakeStore) ticketSteps() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.tickets)
}

// messageCalls returns the campaign email calls the store took, each its path then its body.
func (f *fakeStore) messageCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.messages)
}

func (f *fakeStore) badSignatures() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.badSig
}
