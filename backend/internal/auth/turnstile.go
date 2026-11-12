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
	URL    string       // TurnstileURL unless a test points it elsewhere
	Client *http.Client // nil uses a client with a 10 second timeout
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
	form := url.Values{"secret": {c.Secret}, "response": {token}}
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
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return false, errors.New("turnstile answer was not understood")
	}
	return out.Success, nil
}
