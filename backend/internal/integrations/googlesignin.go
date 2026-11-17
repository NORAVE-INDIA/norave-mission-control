package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// GoogleSignInKey is the integration the store's shopper sign in reads (S8b). The store finds the keys as
// google_signin_client_id and google_signin_client_secret.
const GoogleSignInKey = "google_signin"

// GoogleTokenURL is Google's token address.
const GoogleTokenURL = "https://oauth2.googleapis.com/token" //nolint:gosec // a public Google address, not a credential

// GoogleSignInTester checks the Google sign in keys without signing anyone in. It trades a made up code: Google
// answers "invalid_client" when the client ID or secret is wrong, and "invalid_grant" when they are right (the made
// up code is then what it rejects).
type GoogleSignInTester struct {
	URL    string       // GoogleTokenURL unless a test points it elsewhere
	Client *http.Client // nil uses a client with a 10 second timeout
}

// Test implements Tester.
func (g GoogleSignInTester) Test(ctx context.Context, values map[string]string) (Outcome, error) {
	id, secret := values["client_id"], values["client_secret"]
	if id == "" || secret == "" {
		return Outcome{Message: "Save the client ID and the client secret first."}, nil
	}
	endpoint := g.URL
	if endpoint == "" {
		endpoint = GoogleTokenURL
	}
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {"norave-connection-test"},
		"client_id": {id}, "client_secret": {secret}, "redirect_uri": {"http://localhost:3100/auth/google/callback"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Outcome{}, fmt.Errorf("build google sign in test: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return googleUnreachable(), nil //nolint:nilerr // an unreachable Google is a plain answer, not a server error
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return googleUnreachable(), nil //nolint:nilerr // not understood means no verdict
	}
	switch out.Error {
	case "invalid_client", "unauthorized_client":
		return Outcome{Message: "Google says the client ID or the client secret is wrong.", Conclusive: true}, nil
	case "deleted_client":
		return Outcome{Message: "Google says this sign in client was deleted. Make a new one in the Google Cloud console.", Conclusive: true}, nil
	case "invalid_grant":
		return Outcome{OK: true, Message: "Google accepted the client ID and the client secret.", Conclusive: true}, nil
	case "redirect_uri_mismatch":
		// Google did not say whether the secret is right, so nothing is recorded about the keys.
		return Outcome{Message: "Google did not check the keys because the store's sign in address is not added to this client. Add it in the Google Cloud console and test again."}, nil
	}
	return googleUnreachable(), nil
}

func googleUnreachable() Outcome {
	return Outcome{Message: "We could not get an answer from Google. Please try again in a moment."}
}
