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
)

// fakeGroq answers each call with the next reply, and keeps what it was sent.
func fakeGroq(t *testing.T, status int, replies ...Draft) (*httptest.Server, *[]string) {
	t.Helper()
	var sent []string
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, string(b))
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		d := replies[min(n, len(replies)-1)]
		n++
		content, _ := json.Marshal(d)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": string(content)}}}})
	}))
	t.Cleanup(srv.Close)
	return srv, &sent
}

func writer(url, key string) Writer {
	return Writer{
		Key:       func(context.Context) (string, error) { return key, nil },
		TitleRoom: func(context.Context) int { return 51 },
		Groq:      Groq{URL: url},
	}
}

var hat = Facts{Name: "Ranch Felt Cowboy Hat", Description: "Wool felt, pinched crown.", Sizes: []string{"M", "L"}, Details: map[string]string{"Material": "Wool felt"}}

func TestWritesAGoodDraft(t *testing.T) {
	good := Draft{Title: "Ranch Felt Cowboy Hat, wool felt", Description: "A wide brim hat with a pinched crown, shaped by hand for NORAVÉ."}
	srv, sent := fakeGroq(t, http.StatusOK, good)
	d, err := writer(srv.URL, "k").ProductSEO(context.Background(), hat, ActionWrite)
	if err != nil || d.Title != good.Title || len(d.Problems) != 0 || len(*sent) != 1 {
		t.Fatalf("draft %+v, err %v, calls %d", d, err, len(*sent))
	}
	// Only product facts go out: no price or shopper field exists to send, and the house rules are in the prompt.
	body := (*sent)[0]
	var req struct {
		Messages []message `json:"messages"`
	}
	_ = json.Unmarshal([]byte(body), &req)
	_, facts, _ := strings.Cut(req.Messages[len(req.Messages)-1].Content, "(data):")
	for _, banned := range []string{"price", "paise", "mrp", "email", "phone", "order"} {
		if strings.Contains(strings.ToLower(facts), banned) {
			t.Errorf("the product facts carry %q", banned)
		}
	}
	if !strings.Contains(body, "json_schema") || !strings.Contains(body, Model) {
		t.Error("the request must ask for the fixed JSON shape from the set model")
	}
}

func TestRetriesOnceThenNamesTheProblem(t *testing.T) {
	bad := Draft{Title: "The best NORAVE hat", Description: "Shop now at norave.in"}
	good := Draft{Title: "Ranch Felt Cowboy Hat", Description: "Wool felt, shaped by hand."}
	srv, sent := fakeGroq(t, http.StatusOK, bad, good)
	d, err := writer(srv.URL, "k").ProductSEO(context.Background(), hat, ActionRephrase)
	if err != nil || d.Title != good.Title || len(d.Problems) != 0 || len(*sent) != 2 {
		t.Fatalf("a fixed retry should be clean: %+v %v calls %d", d, err, len(*sent))
	}
	if !strings.Contains((*sent)[1], "breaks these rules") {
		t.Error("the retry must name the broken rules")
	}
	srv2, _ := fakeGroq(t, http.StatusOK, bad, bad)
	d, err = writer(srv2.URL, "k").ProductSEO(context.Background(), hat, ActionWrite)
	if err != nil || len(d.Problems) == 0 {
		t.Fatalf("a draft that still breaks a rule comes back with the problem named: %+v %v", d, err)
	}
}

func TestErrorsAPersonCanActOn(t *testing.T) {
	if _, err := writer("http://unused", "").ProductSEO(context.Background(), hat, ActionWrite); !errors.Is(err, ErrNoKey) {
		t.Errorf("no key: %v", err)
	}
	for status, want := range map[int]error{http.StatusUnauthorized: ErrRefusedKey, http.StatusTooManyRequests: ErrBusy, http.StatusBadGateway: ErrBusy, http.StatusBadRequest: ErrBadAnswer} {
		srv, _ := fakeGroq(t, status)
		if _, err := writer(srv.URL, "k").ProductSEO(context.Background(), hat, ActionWrite); !errors.Is(err, want) {
			t.Errorf("status %d: got %v, want %v", status, err, want)
		}
	}
	garbled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"not json"}}]}`))
	}))
	defer garbled.Close()
	if _, err := writer(garbled.URL, "k").ProductSEO(context.Background(), hat, ActionWrite); !errors.Is(err, ErrBadAnswer) {
		t.Errorf("garbled: %v", err)
	}
}

func TestKeepsTheFirstDraftWhenTheRetryFails(t *testing.T) {
	bad := Draft{Title: "The best felt hat", Description: "Wool felt, shaped by hand."}
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n++
		if n > 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		content, _ := json.Marshal(bad)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(content)}}}})
	}))
	defer srv.Close()
	d, err := writer(srv.URL, "k").ProductSEO(context.Background(), hat, ActionWrite)
	if err != nil || d.Title != bad.Title || len(d.Problems) == 0 {
		t.Fatalf("the first draft comes back with its problem: %+v %v", d, err)
	}
}

func TestBotWordsFillTheLimits(t *testing.T) {
	w := writer("http://unused", "k") // no database: the built-in words
	got := w.instruction(context.Background(), ActionShorter, "product", 47, Trial{})
	if c := w.instruction(context.Background(), ActionWrite, "collection", 47, Trial{}); !strings.Contains(c, "collection") {
		t.Errorf("a collection's Write uses the Collection SEO bot: %q", c)
	}
	if !strings.Contains(got, "shorter") || !strings.Contains(got, "at most 47 letters") || !strings.Contains(got, "at most 155 letters") {
		t.Errorf("instruction = %q", got)
	}
	for action, key := range botKeyOf {
		if builtins[key].prompt == "" {
			t.Errorf("action %s has no built-in bot", action)
		}
	}
}
