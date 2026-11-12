package integrations

import (
	"context"
	"errors"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/amazon"
)

// AmazonTester checks the four Amazon values: it swaps the refresh token for an access token and reads one
// listing. Nothing on Amazon changes.
type AmazonTester struct {
	// TokenURL and APIBase point at a fake Amazon in tests; empty uses Amazon's real addresses.
	TokenURL, APIBase string
}

// Test implements Tester.
func (t AmazonTester) Test(ctx context.Context, values map[string]string) (Outcome, error) {
	creds := AmazonCredentials(values)
	if !creds.Complete() {
		return Outcome{Message: "Save all four values first: client ID, client secret, refresh token and merchant token."}, nil
	}
	c := amazon.NewClient(creds)
	if t.TokenURL != "" {
		c.TokenURL = t.TokenURL
	}
	if t.APIBase != "" {
		c.APIBase = t.APIBase
	}
	err := c.Ping(ctx)
	switch {
	case err == nil:
		return Outcome{OK: true, Message: "Amazon accepted the keys and listings can be read.", Conclusive: true}, nil
	case errors.Is(err, amazon.ErrNotAuthorized):
		return Outcome{Message: amazon.ErrNotAuthorized.Error(), Conclusive: true}, nil
	case errors.Is(err, amazon.ErrRateLimited):
		return Outcome{Message: amazon.ErrRateLimited.Error()}, nil
	}
	return Outcome{Message: amazon.ErrUnreachable.Error()}, nil
}

// AmazonCredentials picks the four values out of an integration's settings.
func AmazonCredentials(values map[string]string) amazon.Credentials {
	return amazon.Credentials{ClientID: values["client_id"], ClientSecret: values["client_secret"],
		RefreshToken: values["refresh_token"], SellerID: values["seller_id"]}
}
