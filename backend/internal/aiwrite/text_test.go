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

func TestCheckText(t *testing.T) {
	line := Fields["site.announcement"]
	cases := []struct {
		name, before, after, want string
	}{
		{"fine", "Made in small batches.", "Made in small batches, each one numbered.", ""},
		{"too long", "x", strings.Repeat("a", 101), "this field takes 100"},
		{"a new link", "See [refunds](/pages/refunds).", "See [refunds](/pages/refunds) and [more](https://x.example).", "changes the links"},
		{"a bare address", "Made by hand.", "Made by hand. See example.com/offer.", "changes the links"},
		{"a dropped link", "See [refunds](/pages/refunds).", "Refunds are simple.", "changes the links"},
		{"two lines on a one line field", "Made by hand.", "Made by hand.\nIn small batches.", "more than one line"},
		{"a kept link", "See [refunds](/pages/refunds).", "Read [how refunds work](/pages/refunds).", ""},
		{"a place", "Made by hand.", "Made by hand in Punjab.", "names a place"},
		{"empty", "Words", "  ", "empty"},
		{"an email kept from the words", "Write to hello@norave.in.", "Write to us at hello@norave.in.", ""},
		{"an email added", "Made by hand.", "Made by hand. Write to hello@norave.in.", "email"},
	}
	for _, c := range cases {
		got := strings.Join(CheckText(line, c.before, c.after), " ")
		if (c.want == "") != (got == "") || (c.want != "" && !strings.Contains(got, c.want)) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// A link's address does not count towards the letters a shopper reads.
	if p := CheckText(line, "[a](/pages/a-very-long-address-that-is-not-read-by-anyone-at-all-really-truly-not)", "[a](/pages/a-very-long-address-that-is-not-read-by-anyone-at-all-really-truly-not)"); len(p) > 0 {
		t.Errorf("a link's address counted: %v", p)
	}
	if p := CheckText(Fields["seller.footer"], "Thank you.", "Thank you.\nMade by hand."); len(p) == 0 {
		t.Error("a second line on a one line field passed")
	}
	if p := CheckText(Fields["site.footer.note"], "Made by hand.", "Made by hand.\n\nIn small batches."); len(p) != 0 {
		t.Errorf("a paragraph field refused two lines: %v", p)
	}
	// A plain field counts every letter, underscores and stars included.
	if p := CheckText(Fields["site.notify.button"], "x", strings.Repeat("_", 31)); len(p) == 0 {
		t.Error("31 underscores passed a 30 letter plain field")
	}
}

// TestTextReworksAndRetriesOnce: the words go out as data with the field's limit; an answer that breaks a rule is sent
// back once, and the second answer is used.
func TestTextReworksAndRetriesOnce(t *testing.T) {
	answers := []string{"Made in Punjab, by hand.", "Made by hand, in small numbers."}
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, string(b))
		content, _ := json.Marshal(map[string]string{"text": answers[min(len(sent)-1, len(answers)-1)]})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(content)}}}})
	}))
	defer srv.Close()
	w := Writer{Key: func(context.Context) (string, error) { return "k", nil }, Groq: Groq{URL: srv.URL}}
	d, err := w.Text(context.Background(), Fields["site.footer.note"], ActionShorter, "Every piece is made by hand, in small numbered batches.")
	if err != nil || d.Text != "Made by hand, in small numbers." || len(d.Problems) != 0 || len(sent) != 2 {
		t.Fatalf("draft %+v, err %v, calls %d", d, err, len(sent))
	}
	if !strings.Contains(sent[0], "At most 300 letters") || !strings.Contains(sent[0], `(data):\n{\"text\":`) || !strings.Contains(sent[1], "names a place") {
		t.Errorf("the asks: %s", sent[0])
	}
	if _, err := (Writer{Key: func(context.Context) (string, error) { return "", nil }}).Text(context.Background(), Fields["site.footer.note"], ActionBrief, "x"); !errors.Is(err, ErrNoKey) {
		t.Errorf("no key: %v", err)
	}
}

func TestEveryTextActionHasABot(t *testing.T) {
	for action, bot := range textActions {
		if _, ok := builtins[bot]; !ok {
			t.Errorf("%s uses %s, which is not a built-in bot", action, bot)
		}
		if !strings.Contains(builtins[bot].prompt, "{max}") {
			t.Errorf("%s does not say the limit", bot)
		}
	}
}
