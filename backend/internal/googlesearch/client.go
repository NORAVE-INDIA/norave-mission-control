// Package googlesearch reads what Google Search Console knows about norave.in (searches, clicks, times shown and the
// average place) into Mission Control's own tables, once a day. Read only towards Google.
// Plan: norave-workspace/08-strategy/tech/REACH-PLAN.md, R8b.
package googlesearch

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// Property is the store's Domain property in Search Console, verified by DNS on 18 Nov 2026.
	Property = "sc-domain:norave.in"

	defaultTokenURL = "https://oauth2.googleapis.com/token" //nolint:gosec // Google's public address, not a credential
	defaultBaseURL  = "https://www.googleapis.com/webmasters/v3"
	readScope       = "https://www.googleapis.com/auth/webmasters.readonly"
	pageRows        = 25000 // the most Google gives in one answer
	maxPages        = 8     // far beyond a small store's days; stops a loop that never ends
	maxBody         = 32 << 20
)

// Google's answers that mean something to a person.
var (
	ErrBadKey      = errors.New("not a service account key")
	ErrRefused     = errors.New("google refused the key")
	ErrNotOn       = errors.New("the search console api is not switched on")
	ErrNoAccess    = errors.New("the service account may not read the site")
	ErrQuota       = errors.New("google asked for fewer reads")
	ErrUnreachable = errors.New("google could not be reached")
	errBadRequest  = errors.New("google did not understand the question")
)

// Key is a Google service account's key, as read from the file Google downloads.
type Key struct {
	Email   string
	private *rsa.PrivateKey
}

// ParseKey reads the key file. Its errors never repeat any of it.
func ParseKey(file string) (Key, error) {
	var in struct {
		Type       string `json:"type"`
		Email      string `json:"client_email"`
		PrivateKey string `json:"private_key"`
	}
	if json.Unmarshal([]byte(file), &in) != nil || in.Type != "service_account" || in.Email == "" {
		return Key{}, ErrBadKey
	}
	block, _ := pem.Decode([]byte(in.PrivateKey))
	if block == nil {
		return Key{}, ErrBadKey
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return Key{}, ErrBadKey
	}
	private, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return Key{}, ErrBadKey
	}
	return Key{Email: in.Email, private: private}, nil
}

// Client asks Search Console with one key.
type Client struct {
	Key Key
	// TokenURL and BaseURL point at a fake Google in tests; empty uses the real addresses. The key file's own token
	// address is never used, so a changed file cannot send the signature elsewhere.
	TokenURL string
	BaseURL  string
	Now      func() time.Time

	token string
}

// Row is one line of an answer: the values of the asked dimensions, then the numbers.
type Row struct {
	Keys   []string `json:"keys"`
	Clicks float64  `json:"clicks"`
	Shown  float64  `json:"impressions"`
	Place  float64  `json:"position"`
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// signIn trades a signed note from the service account for a read only pass that lasts an hour.
func (c *Client) signIn(ctx context.Context) error {
	tokenURL, now := c.TokenURL, time.Now
	if tokenURL == "" {
		tokenURL = defaultTokenURL
	}
	if c.Now != nil {
		now = c.Now
	}
	claims, err := json.Marshal(map[string]any{
		"iss": c.Key.Email, "scope": readScope, "aud": defaultTokenURL, "iat": now().Unix(), "exp": now().Add(time.Hour).Unix(),
	})
	if err != nil {
		return fmt.Errorf("write the google claims: %w", err)
	}
	note := b64([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + b64(claims)
	sum := sha256.Sum256([]byte(note))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.Key.private, crypto.SHA256, sum[:])
	if err != nil {
		return ErrBadKey
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {note + "." + b64(sig)}}
	status, body, err := send(ctx, tokenURL, "application/x-www-form-urlencoded", "", []byte(form.Encode()))
	if err != nil {
		return err
	}
	if status == http.StatusBadRequest || status == http.StatusUnauthorized {
		return ErrRefused
	}
	var out struct {
		Token string `json:"access_token"`
	}
	if status != http.StatusOK || json.Unmarshal(body, &out) != nil || out.Token == "" {
		return ErrUnreachable
	}
	c.token = out.Token
	return nil
}

// web gives each call to Google its own limit, inside the job's.
var web = &http.Client{Timeout: 20 * time.Second}

// send posts a body and reads the answer. The error never holds the request.
func send(ctx context.Context, to, kind, token string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to, bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("build the google request: %w", err)
	}
	req.Header.Set("Content-Type", kind)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := web.Do(req)
	if err != nil {
		return 0, nil, ErrUnreachable
	}
	defer func() { _ = res.Body.Close() }()
	out, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return 0, nil, ErrUnreachable
	}
	return res.StatusCode, out, nil
}

// Query reads every row between two days (Google's days, both included) split by the dimensions. scope is "" for all
// of Google search, or "generativeAi" for its AI answers alone.
func (c *Client) Query(ctx context.Context, from, to, scope string, dimensions ...string) ([]Row, error) {
	if c.token == "" {
		if err := c.signIn(ctx); err != nil {
			return nil, err
		}
	}
	base := c.BaseURL
	if base == "" {
		base = defaultBaseURL
	}
	address := base + "/sites/" + url.PathEscape(Property) + "/searchAnalytics/query"
	var all []Row
	for page := range maxPages {
		ask := map[string]any{"startDate": from, "endDate": to, "dimensions": dimensions, "dataState": "final", "rowLimit": pageRows, "startRow": page * pageRows}
		if scope != "" {
			ask["scope"] = scope
		}
		body, err := json.Marshal(ask)
		if err != nil {
			return nil, fmt.Errorf("write the google question: %w", err)
		}
		status, answer, err := send(ctx, address, "application/json", c.token, body)
		if err != nil {
			return nil, err
		}
		if err := problemIn(status, answer); err != nil {
			return nil, err
		}
		var out struct {
			Rows []Row `json:"rows"`
		}
		if json.Unmarshal(answer, &out) != nil {
			return nil, ErrUnreachable
		}
		for _, r := range out.Rows {
			if len(r.Keys) == len(dimensions) {
				all = append(all, r)
			}
		}
		if len(out.Rows) < pageRows {
			break
		}
	}
	return all, nil
}

// problemIn turns Google's refusal into the one step a person has to take.
func problemIn(status int, body []byte) error {
	switch status {
	case http.StatusOK:
		return nil
	case http.StatusBadRequest:
		return errBadRequest
	case http.StatusUnauthorized:
		return ErrRefused
	case http.StatusTooManyRequests:
		return ErrQuota
	case http.StatusForbidden:
		text := string(body)
		switch {
		case strings.Contains(text, "accessNotConfigured"), strings.Contains(text, "SERVICE_DISABLED"):
			return ErrNotOn
		case strings.Contains(text, "quotaExceeded"), strings.Contains(text, "ateLimitExceeded"):
			return ErrQuota
		}
		return ErrNoAccess
	case http.StatusNotFound:
		return ErrNoAccess
	}
	return ErrUnreachable
}

// Explain says a problem in plain words, with the step that fixes it. ok is false for one that is not Google's.
func Explain(err error, email string) (words string, ok bool) {
	switch {
	case errors.Is(err, ErrBadKey):
		return "This is not a service account key. Open the file Google downloaded, copy everything in it and save it again in Integrations.", true
	case errors.Is(err, ErrRefused):
		return "Google refused the saved key. Make a new key for the service account and save it in Integrations.", true
	case errors.Is(err, ErrNotOn):
		return "The Search Console API is not switched on yet. Switch it on in the Google Cloud project the key comes from.", true
	case errors.Is(err, ErrNoAccess):
		return "Google does not let " + email + " read the numbers yet. In Search Console, open Settings, then Users and permissions, and add it as a restricted user.", true
	case errors.Is(err, ErrQuota):
		return "Google asked for a pause. It is read again on its own.", true
	case errors.Is(err, ErrUnreachable), errors.Is(err, errBadRequest):
		return "Google could not be reached. It is read again on its own.", true
	}
	return "", false
}

// Settled reports whether a problem is Google's verdict on the setup, rather than a pause or no answer.
func Settled(err error) bool {
	return errors.Is(err, ErrBadKey) || errors.Is(err, ErrRefused) || errors.Is(err, ErrNotOn) || errors.Is(err, ErrNoAccess)
}
