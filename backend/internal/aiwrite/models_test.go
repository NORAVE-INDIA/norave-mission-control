package aiwrite

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/groq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// modelGroq answers by the model asked for: gone models get 404, "plain/only" refuses the strict answer shape,
// "words/only" refuses everything else, any other model answers a good draft. It keeps the models asked for.
func modelGroq(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req struct {
			Model          string         `json:"model"`
			ResponseFormat map[string]any `json:"response_format"`
		}
		_ = json.Unmarshal(b, &req)
		asked = append(asked, req.Model+" "+req.ResponseFormat["type"].(string))
		switch {
		case strings.HasPrefix(req.Model, "gone/"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"message":"The model does not exist","code":"model_not_found"}}`))
			return
		case req.Model == "plain/only" && req.ResponseFormat["type"] == "json_schema":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"json_schema response format is not supported by this model"}}`))
			return
		case req.Model == "words/only":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"This model only takes audio."}}`))
			return
		}
		content, _ := json.Marshal(Draft{Title: "Plain Black Belt", Description: "A plain black leather belt, cut and finished by hand for NORAVÉ."})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(content)}}}})
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

func TestAGoneModelFallsBackToTheDefault(t *testing.T) {
	srv, asked := modelGroq(t)
	d, err := Groq{URL: srv.URL}.complete(context.Background(), "k", "gone/model", []message{{Role: "user", Content: "x"}})
	if err != nil || d.Title == "" {
		t.Fatalf("draft %+v, err %v", d, err)
	}
	if len(*asked) != 2 || !strings.HasPrefix((*asked)[1], Model+" ") {
		t.Fatalf("asked %v, want the gone model then the default", *asked)
	}
}

func TestAChosenModelThatRefusesFallsBackToTheDefault(t *testing.T) {
	srv, asked := modelGroq(t)
	d, err := Groq{URL: srv.URL}.complete(context.Background(), "k", "words/only", []message{{Role: "user", Content: "x"}})
	if err != nil || d.Title == "" || len(*asked) != 2 || !strings.HasPrefix((*asked)[1], Model+" ") {
		t.Fatalf("draft %+v, err %v, asked %v", d, err, *asked)
	}
}

func TestAModelWithoutTheStrictShapeIsAskedForPlainJSON(t *testing.T) {
	srv, asked := modelGroq(t)
	if err := (Groq{URL: srv.URL}).Try(context.Background(), "k", "plain/only"); err != nil {
		t.Fatalf("try: %v", err)
	}
	if len(*asked) != 2 || (*asked)[1] != "plain/only json_object" {
		t.Fatalf("asked %v", *asked)
	}
}

func TestTryNamesGroqsReasonAndGoneModels(t *testing.T) {
	srv, _ := modelGroq(t)
	g := Groq{URL: srv.URL}
	var refused *groq.Refused
	if err := g.Try(context.Background(), "k", "words/only"); !errors.As(err, &refused) || refused.Reason != "This model only takes audio." || !errors.Is(err, ErrBadAnswer) {
		t.Fatalf("refused: %v", err)
	}
	// Trying a gone model never quietly tries the default instead.
	if err := g.Try(context.Background(), "k", "gone/x"); !errors.Is(err, groq.ErrGone) {
		t.Fatalf("gone: %v", err)
	}
}

func TestModelForWithoutADatabaseIsTheDefault(t *testing.T) {
	if ModelFor(context.Background(), nil, PurposeWriting) != Model {
		t.Fatal("writing default")
	}
	if ModelFor(context.Background(), nil, PurposeBillReading) == "" {
		t.Fatal("bill reading default")
	}
}

func TestNotForWords(t *testing.T) {
	for id, hidden := range map[string]bool{"whisper-large-v3": true, "playai-tts": true, "canopylabs/orpheus-v1-english": true,
		"meta-llama/llama-guard-4-12b": true, "openai/gpt-oss-safeguard-20b": true, "openai/gpt-oss-120b": false, "qwen/qwen3.8-27b": false} {
		if notForWords.MatchString(id) != hidden {
			t.Errorf("%s hidden %v", id, !hidden)
		}
	}
}

func TestASlowGroqReadsAsBusy(t *testing.T) {
	srv, _ := modelGroq(t)
	ctx, cancel := context.WithTimeout(context.Background(), -time.Second) // the deadline has passed
	defer cancel()
	err := Models{Writer: Groq{URL: srv.URL}}.try(ctx, PurposeWriting, "k", "any/model")
	var problem *httpapi.Problem
	if !errors.As(err, &problem) || problem.Status != http.StatusServiceUnavailable || problem.Code != "AI_BUSY" {
		t.Fatalf("a passed deadline: %v", err)
	}
}
