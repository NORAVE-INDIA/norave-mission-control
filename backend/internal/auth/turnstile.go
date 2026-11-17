package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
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
	// IsTest names Cloudflare's test secrets, which pass every check and always answer example.com. Nil means none.
	IsTest func(secret string) bool
	// RefuseTests fails the check closed when the secret in use, from the environment or the Vault, is one IsTest
	// names (production).
	RefuseTests bool
	// Hostname, when set, is the only site a token may come from (Mission Control's own address). A token solved on
	// another site that uses the same widget is refused and logged. Skipped for test secrets, so a local run still
	// signs in.
	Hostname string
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
	testSecret := c.IsTest != nil && c.IsTest(secret)
	if c.RefuseTests && testSecret {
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
	if out.Success && c.Hostname != "" && !testSecret && !strings.EqualFold(out.Hostname, c.Hostname) {
		// Logged so a sign in that keeps failing here (a www address, another domain) can be found.
		slog.WarnContext(ctx, "Sign in robot check came from another site", "want_host", c.Hostname, "got_host", out.Hostname)
		return false, nil
	}
	return out.Success, nil
}
