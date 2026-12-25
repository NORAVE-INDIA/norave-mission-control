package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/googlesearch"
)

// GoogleSearchTester checks the key with one small question about a day last week. Nothing is saved.
type GoogleSearchTester struct {
	// TokenURL and BaseURL point at a fake Google in tests; empty uses the real addresses.
	TokenURL, BaseURL string
}

// Test implements Tester.
func (t GoogleSearchTester) Test(ctx context.Context, values map[string]string) (Outcome, error) {
	if values["service_account_key"] == "" {
		return Outcome{Message: "Save the service account key first."}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	key, err := googlesearch.ParseKey(values["service_account_key"])
	if err == nil {
		day := time.Now().AddDate(0, 0, -7).Format("2006-01-02")
		_, err = (&googlesearch.Client{Key: key, TokenURL: t.TokenURL, BaseURL: t.BaseURL}).Query(ctx, day, day, "", "date")
	}
	if err == nil {
		return Outcome{OK: true, Conclusive: true, Message: "Google accepted the key. The Google search page fills within half an hour."}, nil
	}
	words, ok := googlesearch.Explain(err, key.Email)
	if !ok {
		return Outcome{}, err
	}
	return Outcome{Conclusive: googlesearch.Settled(err), Message: words}, nil
}

// isKeyFile reports whether a pasted value is a service account key file.
func isKeyFile(v string) bool {
	_, err := googlesearch.ParseKey(v)
	return err == nil
}

// oneLine puts a pasted key file on one line, so its line breaks are not refused. Anything else is left as typed.
func oneLine(raw string) string {
	var out bytes.Buffer
	if json.Compact(&out, []byte(raw)) != nil {
		return raw
	}
	return out.String()
}
