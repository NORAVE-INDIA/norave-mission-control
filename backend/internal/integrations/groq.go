package integrations

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// GroqKey is the registry key of the Groq connection (the AI writing button, Phase 2).
const GroqKey = "groq"

// GroqTester checks the key by listing the models, which costs nothing.
type GroqTester struct {
	// URL points at a fake Groq in tests; empty uses the real address.
	URL string
}

// Test implements Tester.
func (t GroqTester) Test(ctx context.Context, values map[string]string) (Outcome, error) {
	key := strings.TrimSpace(values["api_key"])
	if key == "" {
		return Outcome{Message: "Save the API key first."}, nil
	}
	url := t.URL
	if url == "" {
		url = "https://api.groq.com/openai/v1/models"
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Outcome{}, fmt.Errorf("build the Groq check: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return Outcome{Message: "Groq could not be reached. Try again in a moment."}, nil
	}
	defer func() { _ = res.Body.Close() }()
	switch res.StatusCode {
	case http.StatusOK:
		return Outcome{OK: true, Conclusive: true, Message: "Groq accepted the key, so the AI button can write."}, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return Outcome{Conclusive: true, Message: "Groq did not accept this API key."}, nil
	}
	return Outcome{Message: fmt.Sprintf("Groq answered %d. Try again in a moment.", res.StatusCode)}, nil
}
