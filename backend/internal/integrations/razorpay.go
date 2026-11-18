package integrations

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// RazorpayKey is the registry key of the Razorpay connection. The store reads its keys as razorpay_key_id,
// razorpay_key_secret and razorpay_webhook_secret.
const RazorpayKey = "razorpay"

// RazorpayOrdersURL lists orders. Asking for one is the cheapest call that needs valid keys and changes nothing.
const RazorpayOrdersURL = "https://api.razorpay.com/v1/orders?count=1"

// Key ID starts, which tell test keys from live ones.
const (
	razorpayTestPrefix = "rzp_test_"
	razorpayLivePrefix = "rzp_live_"
)

// RazorpayMode is "test" or "live" from the start of a key ID, "" for a key that is neither.
func RazorpayMode(keyID string) string {
	switch {
	case strings.HasPrefix(keyID, razorpayTestPrefix):
		return "test"
	case strings.HasPrefix(keyID, razorpayLivePrefix):
		return "live"
	}
	return ""
}

// RazorpayTester checks the key ID and secret by listing one order. It never creates or changes anything.
type RazorpayTester struct {
	URL    string       // RazorpayOrdersURL unless a test points it elsewhere
	Client *http.Client // nil uses a client with a 10 second timeout
}

// Test implements Tester.
func (t RazorpayTester) Test(ctx context.Context, values map[string]string) (Outcome, error) {
	id, secret := values["key_id"], values["key_secret"]
	if id == "" || secret == "" {
		return Outcome{Message: "Save the key ID and the key secret first."}, nil
	}
	mode := RazorpayMode(id)
	if mode == "" {
		return Outcome{Message: "The key ID should start with rzp_test_ or rzp_live_.", Conclusive: true}, nil
	}
	endpoint := t.URL
	if endpoint == "" {
		endpoint = RazorpayOrdersURL
	}
	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Outcome{}, fmt.Errorf("build razorpay test: %w", err)
	}
	req.SetBasicAuth(id, secret)
	resp, err := client.Do(req)
	if err != nil {
		return razorpayUnreachable(), nil //nolint:nilerr // an unreachable Razorpay is a plain answer, not a server error
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	switch resp.StatusCode {
	case http.StatusOK:
		msg := "Razorpay accepted these test keys. Payments made with them are not real."
		if mode == "live" {
			msg = "Razorpay accepted these live keys. Real payments start only when the owner turns them on."
		}
		if values["webhook_secret"] == "" {
			msg += " Add the webhook secret too, so the store hears about every payment."
		}
		return Outcome{OK: true, Conclusive: true, Message: msg}, nil
	case http.StatusUnauthorized:
		return Outcome{Message: "Razorpay says the key ID or the key secret is wrong.", Conclusive: true}, nil
	}
	return razorpayUnreachable(), nil
}

func razorpayUnreachable() Outcome {
	return Outcome{Message: "We could not get an answer from Razorpay. Please try again in a moment."}
}
