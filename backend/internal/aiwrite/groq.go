package aiwrite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/groq"
)

// Model is the default Groq model that writes: used when no other is chosen in Settings, AI bots (Phase D, Da), and
// whenever the chosen one is gone.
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
	URL       string // empty uses Groq's address; tests point it at a fake
	SpeechURL string // the same for speech to text
	Client    *http.Client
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

// shape is the JSON an answer must have: its name for Groq, its schema, and its keys said in words for a model that
// cannot promise a schema.
type shape struct {
	name   string
	schema map[string]any
	keys   string
}

var seoShape = shape{"seo", draftSchema, `exactly two string keys, "title" and "description"`}

// complete sends the conversation to the model and returns the answer's title and description.
func (g Groq) complete(ctx context.Context, key, model string, msgs []message) (Draft, error) {
	content, err := g.chat(ctx, key, model, msgs, seoShape)
	if err != nil {
		return Draft{}, err
	}
	var d Draft
	if err := json.Unmarshal([]byte(content), &d); err != nil {
		return Draft{}, ErrBadAnswer
	}
	return d, nil
}

// chat sends the conversation and returns the answer's JSON. A chosen model Groq no longer offers, or one that refuses
// the call, falls back to the default, once.
func (g Groq) chat(ctx context.Context, key, model string, msgs []message, sh shape) (string, error) {
	content, err := g.ask(ctx, key, model, msgs, sh, true)
	var refused *groq.Refused
	if model != Model && (errors.Is(err, errModelGone) || errors.As(err, &refused)) {
		slog.WarnContext(ctx, "The chosen AI model is gone or refused, the default was used", "chosen", model, "default", Model, "error", err)
		content, err = g.ask(ctx, key, Model, msgs, sh, true)
	}
	if errors.Is(err, errModelGone) {
		return "", ErrBadAnswer
	}
	return content, err
}

// errModelGone means Groq no longer offers the model asked for.
var errModelGone = errors.New("the model is gone")

// Try checks that a model can write in the shape the button needs, before it is chosen: one short ask. A refusal comes
// back as *groq.Refused in Groq's words.
func (g Groq) Try(ctx context.Context, key, model string) error {
	_, err := g.ask(ctx, key, model, []message{
		{Role: "system", Content: houseRules},
		{Role: "user", Content: "Write a search title and description for a plain black leather belt. Facts (data): {\"name\": \"Belt\"}"},
	}, seoShape, true)
	if errors.Is(err, errModelGone) {
		return groq.ErrGone
	}
	return err
}

// ask sends the conversation to one model and returns the answer's JSON text. strict asks for the exact shape; a model
// that cannot promise it refuses, and is asked again for a plain JSON object with the keys named.
func (g Groq) ask(ctx context.Context, key, model string, msgs []message, sh shape, strict bool) (string, error) {
	url := g.URL
	if url == "" {
		url = groq.ChatURL
	}
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 25 * time.Second}
	}
	format := map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": sh.name, "strict": true, "schema": sh.schema}}
	if !strict {
		format = map[string]any{"type": "json_object"}
	}
	body, _ := json.Marshal(map[string]any{"model": model, "messages": msgs, "temperature": 0.6, "response_format": format})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build the Groq call: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err() // the person left, or the deadline passed: not Groq's doing
		}
		return "", ErrBusy
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return "", ErrRefusedKey
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return "", ErrBusy
	case res.StatusCode != http.StatusOK:
		head, _ := io.ReadAll(io.LimitReader(res.Body, 8<<10))
		switch {
		case groq.Gone(res.StatusCode, head):
			return "", errModelGone
		case strict && res.StatusCode == http.StatusBadRequest && (bytes.Contains(head, []byte("json_schema")) || bytes.Contains(head, []byte("response_format"))):
			plain := append(append([]message{}, msgs...), message{Role: "system", Content: "Answer with one JSON object with " + sh.keys + "."})
			return g.ask(ctx, key, model, plain, sh, false)
		}
		return "", &groq.Refused{Status: res.StatusCode, Reason: groq.Reason(head), Base: ErrBadAnswer}
	}
	var out struct {
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil || len(out.Choices) == 0 {
		return "", ErrBadAnswer
	}
	return out.Choices[0].Message.Content, nil
}
