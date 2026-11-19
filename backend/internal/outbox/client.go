package outbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// EventsPath is the store's internal route for publish events. Post reaches its other internal routes.
const EventsPath = "/internal/v1/events"

const (
	callTimeout = 5 * time.Second
	// postTimeout is longer: a refund waits for the payment engine behind the store.
	postTimeout  = 25 * time.Second
	maxReplyBody = 64 * 1024
)

// ErrNotSetUp means the store address or the signing keys are missing.
var ErrNotSetUp = errors.New("store calls are not set up yet")

// Client sends signed calls to the store.
type Client struct {
	baseURL string
	keys    []Key
	http    *http.Client
	slow    *http.Client
	now     func() time.Time
}

// NewClient builds a client. It returns ErrNotSetUp when the address or the keys are missing. A nil httpClient
// uses the default transport, which is timed and logged, with no redirects followed.
func NewClient(baseURL string, keys []Key, httpClient *http.Client, now func() time.Time) (*Client, error) {
	if baseURL == "" || len(keys) == 0 {
		return nil, ErrNotSetUp
	}
	if u, err := url.Parse(baseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("STORE_INTERNAL_URL must be an address like https://host")
	}
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	c := *httpClient
	c.Timeout = callTimeout
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if now == nil {
		now = time.Now
	}
	slow := c
	slow.Timeout = postTimeout
	return &Client{baseURL: baseURL, keys: keys, http: &c, slow: &slow, now: now}, nil
}

// callBody is what the store receives. It is built from the row and holds no content text and no secret.
type callBody struct {
	EventID       string   `json:"event_id"`
	Event         string   `json:"event"`
	Entity        string   `json:"entity"`
	EntityID      string   `json:"entity_id"`
	EntityVersion *int32   `json:"entity_version"`
	Tags          []string `json:"tags"`
}

// Body builds the JSON body of a row.
func Body(row dbq.OpsOutbox) ([]byte, error) {
	return json.Marshal(callBody{
		EventID: row.ID, Event: row.Event, Entity: row.Entity, EntityID: row.EntityID, EntityVersion: row.EntityVersion, Tags: row.Tags,
	})
}

// Post makes one signed call to another internal route of the store (for example an order's refund) and returns
// the status and the reply body (at most 64 KB). Each call gets its own event id, timestamp, nonce and signature.
func (c *Client) Post(ctx context.Context, path string, body []byte) (int, []byte, error) {
	id, err := newEventID()
	if err != nil {
		return 0, nil, err
	}
	resp, err := c.do(ctx, c.slow, path, id, body)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	// A status with a body cut short is still the store's answer: the status is returned with the error.
	reply, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyBody))
	return resp.StatusCode, reply, err
}

// newEventID returns a random version 4 UUID, the shape the store checks an event id against.
func newEventID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// do sends one signed POST.
func (c *Client) do(ctx context.Context, hc *http.Client, path, eventID string, body []byte) (*http.Response, error) {
	nonce, err := NewNonce()
	if err != nil {
		return nil, err
	}
	key := c.keys[0]
	ts := strconv.FormatInt(c.now().Unix(), 10)
	sig := Sign(key.Key, Canonical(http.MethodPost, path, key.ID, ts, nonce, body))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Norave-Key-Id", key.ID)
	req.Header.Set("X-Norave-Timestamp", ts)
	req.Header.Set("X-Norave-Nonce", nonce)
	req.Header.Set("X-Norave-Event-Id", eventID)
	req.Header.Set("X-Norave-Signature", sig)
	return hc.Do(req) //nolint:gosec // baseURL is the store address from config, checked in NewClient
}

// Send makes one signed attempt for the row. A new timestamp, nonce and signature are made on every attempt.
// It returns the status the store answered, or an error when there was no answer.
func (c *Client) Send(ctx context.Context, row dbq.OpsOutbox) (int, error) {
	body, err := Body(row)
	if err != nil {
		return 0, err
	}
	resp, err := c.do(ctx, c.http, EventsPath, row.ID, body)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxReplyBody))
	return resp.StatusCode, nil
}
