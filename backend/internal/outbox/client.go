package outbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// EventsPath is the one internal route of the store.
const EventsPath = "/internal/v1/events"

const (
	callTimeout  = 5 * time.Second
	maxReplyBody = 64 * 1024
)

// ErrNotSetUp means the store address or the signing keys are missing.
var ErrNotSetUp = errors.New("store calls are not set up yet")

// Client sends signed calls to the store.
type Client struct {
	baseURL string
	keys    []Key
	http    *http.Client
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
	return &Client{baseURL: baseURL, keys: keys, http: &c, now: now}, nil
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

// Send makes one signed attempt for the row. A new timestamp, nonce and signature are made on every attempt.
// It returns the status the store answered, or an error when there was no answer.
func (c *Client) Send(ctx context.Context, row dbq.OpsOutbox) (int, error) {
	body, err := Body(row)
	if err != nil {
		return 0, err
	}
	nonce, err := NewNonce()
	if err != nil {
		return 0, err
	}
	key := c.keys[0]
	ts := strconv.FormatInt(c.now().Unix(), 10)
	sig := Sign(key.Key, Canonical(http.MethodPost, EventsPath, key.ID, ts, nonce, body))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+EventsPath, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Norave-Key-Id", key.ID)
	req.Header.Set("X-Norave-Timestamp", ts)
	req.Header.Set("X-Norave-Nonce", nonce)
	req.Header.Set("X-Norave-Event-Id", row.ID)
	req.Header.Set("X-Norave-Signature", sig)
	resp, err := c.http.Do(req) //nolint:gosec // baseURL is the store address from config, checked in NewClient
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxReplyBody))
	return resp.StatusCode, nil
}
