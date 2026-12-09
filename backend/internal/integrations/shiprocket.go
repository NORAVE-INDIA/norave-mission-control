package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/shiprocket"
)

// ShiprocketKey is the registry key of the Shiprocket connection (tracking step T2). The store reads its settings
// as shiprocket_email, shiprocket_password and shiprocket_webhook_token, to follow every parcel and to check the
// scans Shiprocket posts to it.
const ShiprocketKey = "shiprocket"

// ShiprocketLoginURL signs an API user in. Signing in is the cheapest call that needs a valid user and changes
// nothing in the Shiprocket account.
const ShiprocketLoginURL = "https://apiv2.shiprocket.in/v1/external/auth/login"

// ShiprocketTester checks the API user by signing in once.
type ShiprocketTester struct {
	URL    string       // ShiprocketLoginURL unless a test points it elsewhere
	Client *http.Client // nil uses a client with a 10 second timeout
}

// Test implements Tester.
func (t ShiprocketTester) Test(ctx context.Context, values map[string]string) (Outcome, error) {
	email, password := values["email"], values["password"]
	if email == "" || password == "" {
		return Outcome{Message: "Save the API user's email and password first."}, nil
	}
	endpoint := t.URL
	if endpoint == "" {
		endpoint = ShiprocketLoginURL
	}
	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return Outcome{}, fmt.Errorf("build shiprocket test: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return shiprocketUnreachable(), nil //nolint:nilerr // an unreachable Shiprocket is a plain answer, not a server error
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Token string `json:"token"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	switch {
	case resp.StatusCode == http.StatusOK && json.Unmarshal(raw, &out) == nil && out.Token != "":
		msg := "Shiprocket accepted this API user. Parcels are followed from their next scan."
		if values["webhook_token"] == "" {
			msg += " Add the webhook token too, and the same token in Shiprocket's Webhooks, so news arrives the moment a parcel moves."
		}
		return Outcome{OK: true, Conclusive: true, Message: msg}, nil
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusForbidden:
		return Outcome{Message: "Shiprocket says the API user's email or password is wrong. Use the API user from Settings, API, not your own sign in.", Conclusive: true}, nil
	}
	return shiprocketUnreachable(), nil
}

func shiprocketUnreachable() Outcome {
	return Outcome{Message: "We could not get an answer from Shiprocket. Please try again in a moment."}
}

// ShiprocketNow is the Shiprocket client of the API user saved here, read on each use so a changed user takes effect
// at once (Phase 5a). base is the stand-in's address on a local run (development only), empty for Shiprocket itself;
// the stand-in takes any API user, so a local run needs nothing saved.
func ShiprocketNow(ctx context.Context, d dbq.DBTX, master []byte, base string) (*shiprocket.Client, error) {
	if base != "" {
		return shiprocket.For(base, "stand-in@example.invalid", "stand-in"), nil
	}
	in, _ := Find(ShiprocketKey)
	vals, err := Values(ctx, d, master, in)
	if err != nil {
		return nil, err
	}
	if vals["email"] == "" || vals["password"] == "" {
		return nil, shiprocket.ErrNotSetUp
	}
	return shiprocket.For(base, vals["email"], vals["password"]), nil
}
