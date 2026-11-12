package integrations

import (
	"context"
	"errors"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/leads"
)

// GooglePlacesTester checks the key with one small search. Nothing is saved.
type GooglePlacesTester struct {
	// URL points at a fake Google in tests; empty uses the real address.
	URL string
}

// Test implements Tester.
func (t GooglePlacesTester) Test(ctx context.Context, values map[string]string) (Outcome, error) {
	key := strings.TrimSpace(values["api_key"])
	if key == "" {
		return Outcome{Message: "Save the API key first."}, nil
	}
	c := leads.NewClient(key)
	if t.URL != "" {
		c.URL = t.URL
	}
	err := c.Ping(ctx)
	switch {
	case err == nil:
		return Outcome{OK: true, Message: "Google accepted the key and places can be searched.", Conclusive: true}, nil
	case errors.Is(err, leads.ErrNotAuthorized):
		return Outcome{Message: leads.ErrNotAuthorized.Error(), Conclusive: true}, nil
	case errors.Is(err, leads.ErrQuota):
		return Outcome{Message: leads.ErrQuota.Error()}, nil
	}
	return Outcome{Message: leads.ErrUnreachable.Error()}, nil
}
