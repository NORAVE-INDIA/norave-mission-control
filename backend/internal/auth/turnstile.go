package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Turnstile checks the Cloudflare Turnstile widget answer from the sign in page.
type Turnstile interface {
	// Verify returns true when Cloudflare accepts token. An error means the
	// check could not be made (network, Cloudflare down), not that it failed.
	Verify(ctx context.Context, token, remoteIP string) (bool, error)
}

// TurnstileURL is Cloudflare's verification endpoint.
const TurnstileURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// Cloudflare is the real Turnstile check. It uses the default transport, so the
// call shows up in the logs like every outside call.
type Cloudflare struct {
	Secret string
	// SecretFunc, when set, gives the secret saved in the Vault. An empty answer
	// (nothing saved, or Vault off) falls back to Secret. An error (a saved key
	// that cannot be read) stops the check, so sign in fails closed.
	SecretFunc func(ctx context.Context) (string, error)
	URL        string       // TurnstileURL unless a test points it elsewhere
	Client     *http.Client // nil uses a client with a 10 second timeout
	// Refuse, when set, names secrets that must never be used (production refuses Cloudflare's test secrets,
	// which pass every check). A refused secret, from the environment or the Vault, fails the check closed.
	Refuse func(secret string) bool
	// Hostname, when set, is the only site a token may come from (Mission Control's own address). A token
	// solved on another site that uses the same widget is refused. Skipped for secrets Refuse would name
	// (Cloudflare's test secrets always answer example.com), so a local run still signs in.
	Hostname string
	// IsTest names the test secrets, so the hostname check can skip them. Nil means none.
	IsTest func(secret string) bool
}

// Verify posts the secret, the token and the visitor's address to Cloudflare.
func (c Cloudflare) Verify(ctx context.Context, token, remoteIP string) (bool, error) {
	endpoint := c.URL
	if endpoint == "" {
		endpoint = TurnstileURL
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	secret := c.Secret
	if c.SecretFunc != nil {
		v, err := c.SecretFunc(ctx)
		if err != nil {
			return false, fmt.Errorf("read the saved turnstile secret: %w", err)
		}
		if v != "" {
			secret = v
		}
	}
	if c.Refuse != nil && c.Refuse(secret) {
		return false, errors.New("the turnstile secret is a test secret, which is refused here")
	}
	form := url.Values{"secret": {secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return false, fmt.Errorf("build turnstile request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return false, fmt.Errorf("turnstile request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("turnstile answered %d", resp.StatusCode)
	}
	var out struct {
		Success  bool   `json:"success"`
		Hostname string `json:"hostname"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return false, errors.New("turnstile answer was not understood")
	}
	testSecret := c.IsTest != nil && c.IsTest(secret)
	if out.Success && c.Hostname != "" && !testSecret && !strings.EqualFold(out.Hostname, c.Hostname) {
		return false, nil
	}
	return out.Success, nil
}
