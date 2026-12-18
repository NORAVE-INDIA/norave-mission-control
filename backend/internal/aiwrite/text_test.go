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

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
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

// E8c: Write it for me fills an empty field from the facts on screen, only on fields that take it.
func TestFillWritesFromFacts(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		content, _ := json.Marshal(map[string]string{"text": "Thank you for wearing the Ranch hat so well."})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(content)}}}})
	}))
	defer srv.Close()
	w := Writer{Key: func(context.Context) (string, error) { return "k", nil }, Groq: Groq{URL: srv.URL}}
	d, err := w.Text(context.Background(), Fields["review.reply"], ActionFill, "Product: Ranch hat\nStars: 5\nReview: Fits perfectly.")
	if err != nil || d.Text == "" || len(d.Problems) != 0 {
		t.Fatalf("draft %+v, err %v", d, err)
	}
	if !strings.Contains(sent, `The facts to write from (data)`) || strings.Contains(sent, `The words (data)`) || !strings.Contains(sent, "Fits perfectly") {
		t.Errorf("the ask names the facts as data: %s", sent)
	}
	for key := range fillable {
		if _, ok := Fields[key]; !ok {
			t.Errorf("%s takes Write it for me but is not a field", key)
		}
	}
}

func TestFillRoute(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		content, _ := json.Marshal(map[string]string{"text": "Thank you, it is made to last."})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(content)}}}})
	}))
	defer srv.Close()
	w := Writer{Key: func(context.Context) (string, error) { return "k", nil }, Groq: Groq{URL: srv.URL}}
	post := func(role, body string) *httptest.ResponseRecorder {
		r := chi.NewRouter()
		TextRoutes(r, w)
		req := httptest.NewRequest(http.MethodPost, "/ai/text", strings.NewReader(body))
		req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{StaffID: "s-" + role, Role: role}))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	if rec := post("owner", `{"field":"site.footer.note","action":"fill","text":"facts"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a field without Write it for me refuses fill: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post("viewer", `{"field":"review.reply","action":"fill","text":"Stars: 5"}`); rec.Code != http.StatusForbidden {
		t.Errorf("a viewer may not fill a reply: %d", rec.Code)
	}
	if rec := post("editor", `{"field":"review.reply","action":"fill","text":"   "}`); rec.Code != http.StatusBadRequest {
		t.Errorf("fill needs facts: %d", rec.Code)
	}
	if rec := post("editor", `{"field":"review.reply","action":"fill","text":"`+strings.Repeat("a", maxFacts+1)+`"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("too many facts are refused: %d", rec.Code)
	}
	if rec := post("editor", `{"field":"review.reply","action":"fill","text":"Stars: 5"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "made to last") {
		t.Errorf("an editor fills a reply: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(sent, "thank them by what they said") {
		t.Errorf("the reply's own way of writing reaches the ask: %s", sent)
	}
	if rec := post("viewer", `{"field":"funnel.read","action":"fill","text":"Visits: 120\nPaid: 3"}`); rec.Code != http.StatusOK {
		t.Errorf("anyone who reads the funnel may have it read: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(sent, "thank them") || !strings.Contains(sent, "where most people stop") {
		t.Errorf("the funnel is read its own way, not as a reply: %s", sent)
	}
	if rec := post("operations", `{"field":"lead.message","action":"fill","text":"Business: Agra Leather Works\nKind: Maker or supplier"}`); rec.Code != http.StatusOK || !strings.Contains(sent, "minimum order") {
		t.Errorf("operations may have a first message to a lead written: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post("admin", `{"field":"audit.read","action":"fill","text":"18 Dec 2026, 10:00 AM, Simran: changed a price"}`); rec.Code != http.StatusOK || !strings.Contains(sent, "a Vault reveal") {
		t.Errorf("an admin may have the audit log read: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post("viewer", `{"field":"audit.read","action":"fill","text":"18 Dec 2026, Simran: changed a price"}`); rec.Code != http.StatusForbidden {
		t.Errorf("a viewer never sees the audit log, so cannot have it read: %d", rec.Code)
	}
	if rec := post("viewer", `{"field":"system.read","action":"fill","text":"Server: online\nEmail: not working"}`); rec.Code != http.StatusOK || !strings.Contains(sent, "never guess a cause") {
		t.Errorf("everyone who sees System may have it read: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post("finance", `{"field":"lead.message","action":"fill","text":"Business: Agra Leather Works"}`); rec.Code != http.StatusForbidden {
		t.Errorf("finance only reads leads, so cannot ask: %d", rec.Code)
	}
}
