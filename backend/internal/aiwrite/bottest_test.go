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

func TestFillUsesTheTrialThenTheUsualValues(t *testing.T) {
	got := fill("At most {max} letters, {max} again. {other}", Trial{Vars: map[string]string{"max": "40"}}, map[string]string{"max": "300", "other": "x"})
	if got != "At most 40 letters, 40 again. x" {
		t.Fatalf("got %q", got)
	}
}

func TestEveryBotHasAnActionAndVariables(t *testing.T) {
	for key := range builtins {
		if key == CampaignBot || key == ShopSearchBot || key == WearWithBot || key == LookPiecesBot {
			continue // tried from a campaign, the store's search, a product or a look, never on the test panel: no variables
		}
		if len(varsOf(key)) == 0 || actionOf(key) == "" {
			t.Errorf("%s: no variables or action", key)
		}
	}
	if actionOf("words_brief") != ActionBrief || actionOf("shorter") != ActionShorter || actionOf("collection_seo") != ActionWrite {
		t.Error("bots map to the wrong actions")
	}
}

// A test run sends the words in the box, with the variables tried, instead of the saved words.
func TestATrialSendsTheUnsavedWords(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		content, _ := json.Marshal(map[string]string{"text": "Made by hand."})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(content)}}}})
	}))
	defer srv.Close()
	w := Writer{Key: func(context.Context) (string, error) { return "k", nil }, Groq: Groq{URL: srv.URL}}
	d, err := w.text(context.Background(), Fields["site.footer.note"], ActionBrief, "Every piece is made by hand.", Trial{Prompt: "Say it in {max} letters or fewer, like a whisper.", Vars: map[string]string{"max": "25"}})
	if err != nil || d.Text != "Made by hand." {
		t.Fatalf("draft %+v, err %v", d, err)
	}
	if !strings.Contains(sent, "Say it in 25 letters or fewer, like a whisper.") {
		t.Errorf("the trial words were not sent: %s", sent)
	}
}
