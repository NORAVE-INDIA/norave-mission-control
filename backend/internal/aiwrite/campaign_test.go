package aiwrite

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckImagePrompt(t *testing.T) {
	good := "A photorealistic 16:9 photo on a 50mm lens of a tan leather belt on a weathered barn door in low morning sun. No text, letters or logos anywhere."
	cases := []struct{ name, prompt, want string }{
		{"fine", good, ""},
		{"empty", "  ", "empty"},
		{"no no text line", "A tan leather belt on a barn door.", "no text"},
		{"a place", good + " Shot in Punjab.", "names a place"},
		{"a dash", strings.Replace(good, " of a", " — a", 1), "dash"},
		{"an address", good + " See norave.com.", "web address"},
		{"too long", good + strings.Repeat(" warm", MaxImagePrompt/5), "a prompt takes"},
	}
	for _, c := range cases {
		got := strings.Join(CheckImagePrompt(c.prompt), " ")
		if (c.want == "") != (got == "") || (c.want != "" && !strings.Contains(got, c.want)) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestCampaignImagePromptRetriesOnce: the campaign goes out as data under the bot's words; an answer without the
// "no text" line is sent back once, and the second answer is used.
func TestCampaignImagePromptRetriesOnce(t *testing.T) {
	answers := []string{"A tan belt on a barn door at dawn.", "A tan belt on a barn door at dawn, 35mm lens. No text or logos anywhere."}
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, string(b))
		content, _ := json.Marshal(map[string]string{"text": answers[min(len(sent)-1, len(answers)-1)]})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(content)}}}})
	}))
	defer srv.Close()
	w := Writer{Key: func(context.Context) (string, error) { return "k", nil }, Groq: Groq{URL: srv.URL}}
	d, err := w.CampaignImagePrompt(context.Background(), CampaignFacts{Title: "Winter Barn", Pieces: []Facts{{Kind: "product", Name: "Ranch belt", Colours: []string{"Tan"}}}})
	if err != nil || d.Text != answers[1] || len(d.Problems) != 0 || len(sent) != 2 {
		t.Fatalf("prompt %+v, err %v, calls %d", d, err, len(sent))
	}
	if !strings.Contains(sent[0], "Winter Barn") || !strings.Contains(sent[0], "Ranch belt") || !strings.Contains(sent[0], builtins[CampaignBot].prompt[:30]) {
		t.Errorf("the ask: %s", sent[0])
	}
	if !strings.Contains(sent[1], `no text`) {
		t.Errorf("the retry does not name the rule: %s", sent[1])
	}
	if !strings.Contains(sent[0], "Direction for this one: Shot: ") {
		t.Errorf("no direction in the ask: %s", sent[0])
	}
}

// TestCampaignImagePromptIdea: the person's own idea goes out with the campaign, as data.
func TestCampaignImagePromptIdea(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		content, _ := json.Marshal(map[string]string{"text": "A close up of a girl blowing out birthday candles, 85mm lens. No text anywhere."})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(content)}}}})
	}))
	defer srv.Close()
	w := Writer{Key: func(context.Context) (string, error) { return "k", nil }, Groq: Groq{URL: srv.URL}}
	if _, err := w.CampaignImagePrompt(context.Background(), CampaignFacts{Title: "Birthday", Idea: "a girl blowing out candles on a cake, close up"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sent, `subject of this photo (data): \"a girl blowing out candles on a cake, close up\"`) {
		t.Errorf("the idea does not lead the ask: %s", sent)
	}
	if strings.Contains(sent, "Shot: ") || strings.Contains(sent, `\"idea\"`) {
		t.Errorf("a random shot or a second copy of the idea goes with it: %s", sent)
	}
}

// TestDirection: each pick names one shot, one light and one place, different picks differ, and a person's own idea
// keeps its own shot.
func TestDirection(t *testing.T) {
	first := Direction(func(int) int { return 0 }, false)
	last := Direction(func(n int) int { return n - 1 }, false)
	if first == last || !strings.Contains(first, shots[0]) || !strings.Contains(last, settings[len(settings)-1]) {
		t.Fatalf("first %q, last %q", first, last)
	}
	if own := Direction(func(int) int { return 0 }, true); strings.Contains(own, "Shot:") || !strings.Contains(own, lights[0]) {
		t.Fatalf("with an idea: %q", own)
	}
}
