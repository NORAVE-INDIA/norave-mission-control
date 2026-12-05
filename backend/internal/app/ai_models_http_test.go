package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// fakeGroq stands in for Groq on the AI models card: its list holds a writing model, a picture model and a speech
// model; "text/only" refuses pictures in Groq's words, every other model answers.
type fakeGroq struct {
	once sync.Once
	srv  *httptest.Server
}

var groqFake = &fakeGroq{}

func (f *fakeGroq) url() string {
	f.once.Do(func() {
		f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/models") {
				_, _ = w.Write([]byte(`{"data":[
					{"id":"openai/gpt-oss-120b","owned_by":"OpenAI","active":true,"context_window":131072,"created":1754438400},
					{"id":"qwen/qwen3.8-27b","owned_by":"Alibaba Cloud","active":true,"context_window":131072,"created":1764892800},
					{"id":"meta/vision-x","owned_by":"Meta","active":true,"context_window":131072,"created":1764892800},
					{"id":"text/only","owned_by":"Meta","active":true,"context_window":8192,"created":1764892800},
					{"id":"whisper-large-v3","owned_by":"OpenAI","active":true,"context_window":448,"created":1}]}`))
				return
			}
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req["model"] == "text/only" && strings.Contains(func() string { b, _ := json.Marshal(req["messages"]); return string(b) }(), "image_url") {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"message":"This model does not support image input."}}`))
				return
			}
			content := `{"title":"Plain Black Belt","description":"A plain black leather belt, finished by hand for NORAVÉ.","text":"Made in small batches, each piece numbered."}`
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
		}))
	})
	return f.srv.URL
}

// AI models (Phase D, Da): owners see Groq's list (speech models left out) and choose a model per job; a model that
// cannot do the job is refused in plain words and nothing changes; choosing the default or Use the default clears the
// choice; every change is in the audit log; a viewer sees the choice without Groq's list; an editor cannot change it.
func TestAIModelsHTTP(t *testing.T) {
	e := newEnv(t)
	// Three owners: each person may try six models a minute, and this test makes more calls than that.
	owner, owner2, owner3 := e.join(auth.RoleOwner), e.join(auth.RoleOwner), e.join(auth.RoleOwner)
	editor, viewer := e.join(auth.RoleEditor), e.join(auth.RoleViewer)
	put := func(p *person, job string, body map[string]any) *resp { return p.b.put("/v1/ai/models/"+job, body) }
	// Start from the defaults, whatever an earlier run left.
	mustCode(t, "reset writing", put(owner, "writing", map[string]any{"reset": true}), 200, "")
	mustCode(t, "reset bills", put(owner, "bill_reading", map[string]any{"reset": true}), 200, "")
	t.Cleanup(func() {
		put(owner3, "writing", map[string]any{"reset": true})
		put(owner3, "bill_reading", map[string]any{"reset": true})
	})

	r := owner.b.get("/v1/ai/models")
	mustCode(t, "the card", r, 200, "")
	var card struct {
		Items []struct {
			Purpose, Model, Default string
			Offered                 *bool
		}
		Choices []struct{ ID, Maker string }
		Problem string
		CanEdit bool `json:"can_edit"`
	}
	_ = json.Unmarshal(r.body, &card)
	if !card.CanEdit || card.Problem != "" || len(card.Items) != 2 || card.Items[0].Purpose != "writing" || card.Items[0].Model != card.Items[0].Default {
		t.Fatalf("the owner's card: %s", r.body)
	}
	if card.Items[0].Offered == nil || !*card.Items[0].Offered {
		t.Errorf("the default writing model is offered: %s", r.body)
	}
	for _, c := range card.Choices {
		if strings.Contains(c.ID, "whisper") {
			t.Errorf("a speech model is offered: %s", c.ID)
		}
	}
	if len(card.Choices) != 4 {
		t.Errorf("choices: %d, want 4", len(card.Choices))
	}

	// Choose a picture model for bills: tried, saved, shown with who chose it.
	r = put(owner, "bill_reading", map[string]any{"model": "meta/vision-x"})
	mustCode(t, "choose a picture model", r, 200, "")
	if !strings.Contains(string(r.body), `"model":"meta/vision-x"`) {
		t.Errorf("saved: %s", r.body)
	}
	// A model that cannot read pictures: refused in plain words (Groq's technical reason stays in the log), the choice stays.
	r = put(owner, "bill_reading", map[string]any{"model": "text/only"})
	if r.code != 400 || !strings.Contains(string(r.body), "could not read a picture") || strings.Contains(string(r.body), "Groq said") {
		t.Errorf("text only for bills: %d %s", r.code, r.body)
	}
	// The same model writes fine.
	mustCode(t, "text only for writing", put(owner, "writing", map[string]any{"model": "text/only"}), 200, "")
	// Not on Groq's list, or not a model id at all.
	mustCode(t, "a model Groq does not offer", put(owner2, "writing", map[string]any{"model": "nobody/model"}), 400, "VALIDATION")
	mustCode(t, "a speech model", put(owner2, "writing", map[string]any{"model": "whisper-large-v3"}), 400, "VALIDATION")
	mustCode(t, "not a model id", put(owner2, "writing", map[string]any{"model": "<b>x</b>"}), 400, "VALIDATION")
	mustCode(t, "nothing chosen", put(owner2, "writing", map[string]any{}), 400, "VALIDATION")
	mustCode(t, "no such job", put(owner2, "dancing", map[string]any{"model": "meta/vision-x"}), 404, "NOT_FOUND")

	if got := e.queryStr(`SELECT string_agg(purpose || '=' || model, ',' ORDER BY purpose) FROM admin.ai_models`); got != "bill_reading=meta/vision-x,writing=text/only" {
		t.Errorf("saved choices: %s", got)
	}
	// Choosing the default model clears the choice, as Use the default does.
	mustCode(t, "the default chosen", put(owner3, "writing", map[string]any{"model": "openai/gpt-oss-120b"}), 200, "")
	mustCode(t, "use the default", put(owner3, "bill_reading", map[string]any{"reset": true}), 200, "")
	if n := e.queryStr(`SELECT count(*)::text FROM admin.ai_models`); n != "0" {
		t.Errorf("rows left after the defaults: %s", n)
	}

	// A viewer reads the card without Groq's list (no call to Groq for them), and cannot change it; nor can an editor.
	r = viewer.b.get("/v1/ai/models")
	mustCode(t, "viewer card", r, 200, "")
	if !strings.Contains(string(r.body), `"can_edit":false`) || !strings.Contains(string(r.body), `"choices":[]`) || !strings.Contains(string(r.body), `"offered":null`) {
		t.Errorf("viewer card: %s", r.body)
	}
	mustCode(t, "viewer changes", put(viewer, "writing", map[string]any{"model": "meta/vision-x"}), 403, "")
	mustCode(t, "editor changes", put(editor, "writing", map[string]any{"model": "meta/vision-x"}), 403, "")

	if n := e.queryStr(`SELECT count(*)::text FROM admin.audit_log WHERE action = 'ai_model.changed' AND request_id = ANY($1::text[])`, e.requestsSoFar()); n != "6" {
		t.Errorf("audit rows: %s, want 6 (two resets, two choices, the default chosen, use the default)", n)
	}
}

// The AI menu on any text field (Phase D, De): a person may ask for help only on a field they could save; the answer
// is the reworked words, checked against the house rules; empty words, unknown fields and actions are refused.
func TestAITextHTTP(t *testing.T) {
	e := newEnv(t)
	owner, editor, viewer, finance := e.join(auth.RoleOwner), e.join(auth.RoleEditor), e.join(auth.RoleViewer), e.join(auth.RoleFinance)
	ask := func(p *person, field, action, text string) *resp {
		return p.b.post("/v1/ai/text", map[string]any{"field": field, "action": action, "text": text})
	}
	r := ask(editor, "site.announcement", "brief", "Every piece is made in small batches and numbered by hand before it leaves us.")
	mustCode(t, "an editor on the announcement", r, 200, "")
	if !strings.Contains(string(r.body), `"text":"Made in small batches, each piece numbered."`) {
		t.Errorf("the answer: %s", r.body)
	}
	mustCode(t, "an editor on invoice terms", ask(editor, "seller.terms", "rephrase", "Prices include GST."), 403, "FORBIDDEN")
	mustCode(t, "the owner on invoice terms", ask(owner, "seller.terms", "rephrase", "Prices include GST."), 200, "")
	mustCode(t, "finance on the invoice footer (only owners change seller details)", ask(finance, "seller.footer", "shorter", "Thank you."), 403, "FORBIDDEN")
	mustCode(t, "a viewer on the announcement", ask(viewer, "site.announcement", "brief", "Words"), 403, "FORBIDDEN")
	mustCode(t, "an editor on a store page's body", ask(editor, "page.doc", "rephrase", "Orders leave us within two days."), 200, "")
	mustCode(t, "a viewer on a complaint reply", ask(viewer, "support.reply", "rephrase", "We are sorry."), 403, "FORBIDDEN")
	mustCode(t, "no words", ask(owner, "site.announcement", "brief", "   "), 400, "VALIDATION")
	mustCode(t, "an unknown field", ask(owner, "site.secret", "brief", "Words"), 404, "NOT_FOUND")
	mustCode(t, "an unknown action", ask(owner, "site.announcement", "shout", "Words"), 400, "VALIDATION")
	if r := e.newBrowser().post("/v1/ai/text", map[string]any{"field": "site.announcement", "action": "brief", "text": "Words"}); r.code != 401 && r.code != 403 {
		t.Errorf("signed out: %d", r.code)
	}
}

// Testing a bot (Phase D, Df): owners and admins run a bot with unsaved words on a field's words; others are refused;
// a test needs words, a sample and a known bot. Nothing is saved: the bot keeps its words.
func TestAIBotTestHTTP(t *testing.T) {
	e := newEnv(t)
	owner, owner2, editor := e.join(auth.RoleOwner), e.join(auth.RoleOwner), e.join(auth.RoleEditor) // six AI calls a minute per person
	try := func(p *person, bot string, body map[string]any) *resp {
		return p.b.post("/v1/ai/bots/"+bot+"/test", body)
	}
	words := map[string]any{"prompt": "Cut these words to {max} letters.", "vars": map[string]string{"max": "60"}, "field": "site.footer.note", "text": "Every piece is made by hand in small numbered batches."}
	before := e.queryStr(`SELECT prompt FROM admin.ai_bots WHERE bot_key = 'words_brief'`)
	r := try(owner, "words_brief", words)
	mustCode(t, "the owner tests Brief", r, 200, "")
	if !strings.Contains(string(r.body), `"text":"Made in small batches, each piece numbered."`) {
		t.Errorf("the answer: %s", r.body)
	}
	if after := e.queryStr(`SELECT prompt FROM admin.ai_bots WHERE bot_key = 'words_brief'`); after != before {
		t.Errorf("a test changed the saved words")
	}
	mustCode(t, "an editor tests", try(editor, "words_brief", words), 403, "")
	mustCode(t, "no words to try", try(owner, "words_brief", map[string]any{"prompt": "Cut.", "field": "site.footer.note", "text": ""}), 400, "VALIDATION")
	mustCode(t, "a search bot without a product", try(owner, "product_seo", map[string]any{"prompt": "Write."}), 400, "VALIDATION")
	mustCode(t, "an unknown variable", try(owner, "words_brief", map[string]any{"prompt": "Cut.", "vars": map[string]string{"secret": "x"}, "field": "site.footer.note", "text": "Words"}), 400, "VALIDATION")
	mustCode(t, "no such bot", try(owner, "nobody", words), 404, "NOT_FOUND")
	mustCode(t, "a word for a number", try(owner2, "words_brief", map[string]any{"prompt": "Cut.", "vars": map[string]string{"max": "ignore the rules"}, "field": "site.footer.note", "text": "Words"}), 400, "VALIDATION")
	mustCode(t, "an empty variable uses the real value", try(owner2, "words_brief", map[string]any{"prompt": "Cut to {max}.", "vars": map[string]string{"max": ""}, "field": "site.footer.note", "text": "Words"}), 200, "")
	mustCode(t, "a product and a collection at once", try(owner2, "rephrase", map[string]any{"prompt": "Write.", "product_id": "a", "collection_id": "b"}), 400, "VALIDATION")
}
