// Package live sends short change notes to the live rooms (S12g), so open Mission Control screens update the moment
// something changes. A note says only what kind of thing changed (orders, complaints, stock, batches), never any data;
// the screen then reloads that part through the normal API with the person's own role. Sending never fails a save: the
// answer is sent first, then the note within a short time limit, and a lost note is only logged.
package live

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// sendTimeout is short: the note goes while the request is still open (Cloud Run gives CPU only then), after the
// answer has already reached the person.
const sendTimeout = 2 * time.Second

// Notifier posts notes to norave-live. A nil Notifier sends nothing (local runs and tests without the settings).
type Notifier struct {
	url, secret string
	client      *http.Client
}

// New is a Notifier for the rooms at url (the /notify address of norave-live), or nil when either setting is empty.
func New(url, secret string) *Notifier {
	if url == "" || secret == "" {
		return nil
	}
	return &Notifier{url: url, secret: secret, client: &http.Client{Timeout: sendTimeout}}
}

// Send posts one note and waits for it at most sendTimeout. ctx gives the request's logging fields; its end does not
// stop the send.
func (n *Notifier) Send(ctx context.Context, room, topic, ref string) {
	if n == nil {
		return
	}
	body, _ := json.Marshal(map[string]string{"room": room, "topic": topic, "ref": ref})
	c, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(c, http.MethodPost, n.url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+n.secret)
	req.Header.Set("Content-Type", "application/json")
	res, err := n.client.Do(req)
	if err != nil {
		slog.WarnContext(c, "A live update note did not arrive; open screens catch up when they reconnect", "topic", topic, "error", err)
		return
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		slog.WarnContext(c, "The live rooms refused a note", "topic", topic, "status", res.StatusCode)
	}
}

// topicOf is the kind of change a successful write to path makes, or "" when no open screen needs telling.
func topicOf(path string) string {
	p := strings.TrimPrefix(path, "/v1")
	switch {
	case strings.HasPrefix(p, "/orders"), strings.HasPrefix(p, "/finance/invoices"), strings.HasPrefix(p, "/returns"), strings.HasPrefix(p, "/delivery"):
		return "orders"
	case strings.HasPrefix(p, "/complaints"):
		return "complaints"
	case strings.HasPrefix(p, "/batches"):
		return "batches"
	case strings.HasPrefix(p, "/products"), strings.HasPrefix(p, "/variants"), strings.HasPrefix(p, "/prices"), strings.HasPrefix(p, "/stock"):
		return "stock"
	}
	return ""
}

// orderRoom is the room of the one order a path changes ("/v1/orders/<id>/pack" is "order-<id>"), or "". The
// shopper's open order page listens there (S12g-2b); orders changed in a group (pack-many) reach it through the
// store's own order events instead.
func orderRoom(path string) string {
	rest, ok := strings.CutPrefix(path, "/v1/orders/")
	if !ok {
		return ""
	}
	id, _, _ := strings.Cut(rest, "/")
	if !uuidPattern.MatchString(id) {
		return ""
	}
	return "order-" + id
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// After is the step that, after any successful change (not a read) under a known path, tells the Mission Control room,
// and for one order also that order's room. One place for every order, complaint, stock and batch action, so a new
// action is covered without remembering to.
func (n *Notifier) After(next http.Handler) http.Handler {
	if n == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		rec := &status{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rec, r)
		if topic := topicOf(r.URL.Path); topic != "" && rec.code < 300 {
			// The answer goes to the person first, so they never wait on the note.
			_ = http.NewResponseController(w).Flush()
			n.Send(r.Context(), "mc", topic, "")
			if room := orderRoom(r.URL.Path); room != "" {
				n.Send(r.Context(), room, "orders", "")
			}
		}
	})
}

type status struct {
	http.ResponseWriter
	code int
}

func (s *status) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the real writer (flush, deadlines) through this one.
func (s *status) Unwrap() http.ResponseWriter { return s.ResponseWriter }
