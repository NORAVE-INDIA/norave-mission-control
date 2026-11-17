package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TurnstileTester checks a Turnstile secret key with Cloudflare. It sends the
// secret with a dummy answer: Cloudflare says "invalid-input-secret" for a
// wrong secret and "invalid-input-response" for a right one (the dummy answer
// is what it then rejects).
type TurnstileTester struct {
	URL    string       // auth.TurnstileURL unless a test points it elsewhere
	Client *http.Client // nil uses a client with a 10 second timeout on the logged default transport
}

// Test implements Tester.
func (t TurnstileTester) Test(ctx context.Context, values map[string]string) (Outcome, error) {
	secret := values["secret_key"]
	if secret == "" {
		return Outcome{Message: "Save the secret key first.", Conclusive: false}, nil
	}
	endpoint := t.URL
	if endpoint == "" {
		endpoint = auth.TurnstileURL
	}
	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	form := url.Values{"secret": {secret}, "response": {"norave-connection-test"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Outcome{}, fmt.Errorf("build turnstile test: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return unreachable(), nil //nolint:nilerr // an unreachable Cloudflare is a plain answer, not a server error
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return unreachable(), nil
	}
	var out struct {
		Success bool     `json:"success"`
		Errors  []string `json:"error-codes"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return unreachable(), nil //nolint:nilerr // same: not understood means no verdict
	}
	switch {
	case slices.Contains(out.Errors, "invalid-input-secret"), slices.Contains(out.Errors, "missing-input-secret"):
		return Outcome{Message: "Cloudflare says the secret key is wrong.", Conclusive: true}, nil
	case out.Success, slices.Contains(out.Errors, "invalid-input-response"), slices.Contains(out.Errors, "missing-input-response"):
		return Outcome{OK: true, Message: "Cloudflare accepted the secret key.", Conclusive: true}, nil
	}
	return unreachable(), nil
}

func unreachable() Outcome {
	return Outcome{Message: "We could not get an answer from Cloudflare. Please try again in a moment."}
}
