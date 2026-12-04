package aiwrite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Model is the Groq model that writes. Set in one place, so a model Groq retires is changed here.
const Model = "openai/gpt-oss-120b"

// Errors a person can act on.
var (
	ErrNoKey      = errors.New("the AI button needs the Groq key in Integrations")
	ErrRefusedKey = errors.New("Groq did not accept the saved key")
	ErrBusy       = errors.New("Groq is busy or the free allowance for now is used up; try again in a minute")
	ErrBadAnswer  = errors.New("Groq sent an answer that could not be read; try again")
)

// Groq talks to Groq's OpenAI compatible chat API, asking for an answer in a fixed JSON shape.
type Groq struct {
	URL    string // empty uses Groq's address; tests point it at a fake
	Client *http.Client
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// draftSchema is the shape every answer must have, so the fields always come back.
var draftSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"title":       map[string]any{"type": "string"},
		"description": map[string]any{"type": "string"},
	},
	"required":             []string{"title", "description"},
	"additionalProperties": false,
}

// complete sends the conversation and returns the answer's title and description.
func (g Groq) complete(ctx context.Context, key string, msgs []message) (Draft, error) {
	url := g.URL
	if url == "" {
		url = "https://api.groq.com/openai/v1/chat/completions"
	}
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 25 * time.Second}
	}
	body, _ := json.Marshal(map[string]any{
		"model": Model, "messages": msgs, "temperature": 0.6,
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "seo", "strict": true, "schema": draftSchema}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return Draft{}, fmt.Errorf("build the Groq call: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Draft{}, ctx.Err() // the person left, or the deadline passed: not Groq's doing
		}
		return Draft{}, ErrBusy
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return Draft{}, ErrRefusedKey
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return Draft{}, ErrBusy
	case res.StatusCode != http.StatusOK:
		return Draft{}, ErrBadAnswer
	}
	var out struct {
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || len(out.Choices) == 0 {
		return Draft{}, ErrBadAnswer
	}
	var d Draft
	if err := json.Unmarshal([]byte(out.Choices[0].Message.Content), &d); err != nil {
		return Draft{}, ErrBadAnswer
	}
	return d, nil
}
