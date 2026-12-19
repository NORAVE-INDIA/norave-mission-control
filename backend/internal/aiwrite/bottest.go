package aiwrite

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// The AI bots workbench (Phase D, Df): each bot's variables, and a test that runs a bot with the words in the box,
// saved or not, on a real product, collection or field. Nothing is saved and nothing reaches the store.

// digits is a variable's value: a number, as every variable now is a limit.
var digits = regexp.MustCompile(`^[0-9]{1,5}$`)

// BotVar is a variable a bot's words may hold, as {name}.
type BotVar struct {
	Name    string `json:"name"`
	Meaning string `json:"meaning"`
	// Usual is the value it takes on a normal call.
	Usual string `json:"usual"`
}

var (
	seoVars = []BotVar{
		{"title_max", "The most letters a search title may have before the store adds its name", "51"},
		{"description_max", "The most letters a search description may have", fmt.Sprint(MaxDescription)},
	}
	wordVars    = []BotVar{{"max", "The most letters the field being written may have", "300"}}
	codeBotVars = []BotVar{
		{"gives", "What the code gives, from question 1 and 2 of New code", "15% off each piece it covers"},
		{"codes", "One code or a batch, from question 3 of New code", "one code that everyone types"},
		{"max", "The most letters a code may have: 24, or 15 for how a batch starts", "24"},
	}
)

// varsOf are a bot's variables.
func varsOf(key string) []BotVar {
	if key == CampaignBot || key == ShopSearchBot || key == WearWithBot || key == LookPiecesBot {
		return []BotVar{}
	}
	if key == CodeBot {
		return codeBotVars
	}
	if strings.HasPrefix(key, "words_") {
		return wordVars
	}
	return seoVars
}

// actionOf is the action a bot is called for: Write for the two search bots, else its own.
func actionOf(key string) string {
	for action, bot := range textActions {
		if bot == key {
			return action
		}
	}
	for action, bot := range botKeyOf {
		if bot == key {
			return action
		}
	}
	return ActionWrite // collection_seo
}

// TestResult is a bot test's answer: a search draft or reworked words, with the house rules still broken.
type TestResult struct {
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	Text        string   `json:"text,omitempty"`
	Problems    []string `json:"problems"`
}

// BotTestRoutes registers POST /ai/bots/{key}/test for owners and admins (ai.manage). products and collections read a
// product's or collection's facts for the search bots.
func BotTestRoutes(r chi.Router, w Writer, products, collections FactsOf) {
	r.With(auth.Require(auth.PermAIManage), aiLimit).Post("/ai/bots/{key}/test", func(rw http.ResponseWriter, r *http.Request) {
		key := chi.URLParam(r, "key")
		if _, ok := builtins[key]; !ok {
			httpapi.Error(rw, r, http.StatusNotFound, "NOT_FOUND", "There is no such bot.", nil)
			return
		}
		if key == CampaignBot {
			httpapi.Error(rw, r, http.StatusBadRequest, "TRY_FROM_CAMPAIGN", "Try this bot from a campaign: open Campaigns and press Write the image prompt.", nil)
			return
		}
		if key == CodeBot {
			httpapi.Error(rw, r, http.StatusBadRequest, "TRY_FROM_DISCOUNTS", "Try this bot from Discounts: start a new code and say what it is for.", nil)
			return
		}
		if key == WearWithBot {
			httpapi.Error(rw, r, http.StatusBadRequest, "TRY_FROM_PRODUCT", "Try this bot from a product: open it and press Suggest with AI under Wear it with.", nil)
			return
		}
		if key == LookPiecesBot {
			httpapi.Error(rw, r, http.StatusBadRequest, "TRY_FROM_LOOKBOOK", "Try this bot from the Lookbook: open a look and press Find pieces.", nil)
			return
		}
		if key == ShopSearchBot {
			httpapi.Error(rw, r, http.StatusBadRequest, "TRY_FROM_STORE", "Try this bot in the store's search: type or say a long search, like black boots for a wedding in size 9.", nil)
			return
		}
		var in struct {
			Prompt       string            `json:"prompt"`
			Vars         map[string]string `json:"vars"`
			ProductID    string            `json:"product_id"`
			CollectionID string            `json:"collection_id"`
			Field        string            `json:"field"`
			Text         string            `json:"text"`
		}
		r.Body = http.MaxBytesReader(rw, r.Body, 128<<10)
		if !httpapi.Decode(rw, r, &in) {
			return
		}
		bad := map[string]string{}
		prompt := strings.TrimSpace(in.Prompt)
		if prompt == "" || utf8.RuneCountInString(prompt) > maxPrompt {
			bad["prompt"] = fmt.Sprintf("Write the bot's instructions, up to %d letters.", maxPrompt)
		}
		known := map[string]bool{}
		for _, v := range varsOf(key) {
			known[v.Name] = true
		}
		vars := map[string]string{}
		for name, v := range in.Vars {
			v = strings.TrimSpace(v)
			switch {
			case !known[name]:
				bad["vars"] = "That is not a variable of this bot."
			case v == "": // empty: the real value is used
			case !digits.MatchString(v):
				bad["vars"] = "Give each variable a number, up to 5 digits."
			default:
				vars[name] = v
			}
		}
		words := strings.HasPrefix(key, "words_")
		f, fieldOK := Fields[in.Field]
		switch {
		case words && !fieldOK:
			bad["field"] = "Choose a field to try the words on."
		case words && (strings.TrimSpace(in.Text) == "" || utf8.RuneCountInString(in.Text) > maxText):
			bad["text"] = "Write the words to try the bot on."
		case !words && (in.ProductID == "") == (in.CollectionID == ""):
			bad["sample"] = "Choose one product or one collection to try the bot on."
		case key == "collection_seo" && in.CollectionID == "":
			bad["sample"] = "Choose a collection: this bot writes for collections."
		case key == "product_seo" && in.ProductID == "":
			bad["sample"] = "Choose a product: this bot writes for products."
		}
		if len(bad) > 0 {
			httpapi.Error(rw, r, http.StatusBadRequest, "VALIDATION", "Please check the highlighted fields.", bad)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 52*time.Second)
		defer cancel()
		trial := Trial{Prompt: prompt, Vars: vars}
		var out TestResult
		var err error
		if words {
			var d TextDraft
			d, err = w.text(ctx, f, actionOf(key), in.Text, trial)
			out = TestResult{Text: d.Text, Problems: d.Problems}
		} else {
			var facts Facts
			if in.CollectionID != "" {
				facts, err = collections(ctx, in.CollectionID)
			} else {
				facts, err = products(ctx, in.ProductID)
			}
			if err == nil {
				var d Draft
				d, err = w.productSEO(ctx, facts, actionOf(key), trial)
				out = TestResult{Title: d.Title, Description: d.Description, Problems: d.Problems}
			}
		}
		if out.Problems == nil {
			out.Problems = []string{}
		}
		switch {
		case errors.Is(err, context.Canceled):
			rw.WriteHeader(499) // the person left before the answer: nothing to send
		case errors.Is(err, ErrNoKey), errors.Is(err, ErrRefusedKey):
			httpapi.Error(rw, r, http.StatusConflict, "AI_NOT_READY", sentence(err), nil)
		case errors.Is(err, ErrBusy), errors.Is(err, context.DeadlineExceeded):
			httpapi.Error(rw, r, http.StatusServiceUnavailable, "AI_BUSY", sentence(ErrBusy), nil)
		case errors.Is(err, ErrBadAnswer):
			httpapi.Error(rw, r, http.StatusBadGateway, "AI_BAD_ANSWER", sentence(ErrBadAnswer), nil)
		case err != nil:
			httpapi.Fail(rw, r, err)
		default:
			httpapi.JSON(rw, http.StatusOK, out)
		}
	})
}

// FieldInfo is a field with word help, for the word bots' Test.
type FieldInfo struct {
	Key  string `json:"key"`
	What string `json:"what"`
	Max  int    `json:"max"`
}

// fieldList is every field with word help, by key.
func fieldList() []FieldInfo {
	out := make([]FieldInfo, 0, len(Fields))
	for k, f := range Fields {
		out = append(out, FieldInfo{Key: k, What: f.What, Max: f.Max})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
