// Package groq holds what every AI job shares about Groq (Phase D, step Da): its addresses, the live list of models a
// person chooses from in Settings, AI bots, and how to tell that a chosen model is gone, so a job falls back to its
// default instead of breaking. Each job keeps its own call and its own default model.
package groq

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Groq's addresses.
const (
	ChatURL   = "https://api.groq.com/openai/v1/chat/completions"
	ModelsURL = "https://api.groq.com/openai/v1/models"
)

// Model is one model Groq offers, as Settings shows it.
type Model struct {
	ID string `json:"id"`
	// Maker is who made it (Groq's owned_by), for example "OpenAI".
	Maker string `json:"maker"`
	// Context is how many tokens it reads at once; the screen says it in words.
	Context int `json:"context"`
	// Added is when Groq added it.
	Added time.Time `json:"added"`
}

// ErrGone means Groq does not offer the model tried (a model chosen in Settings is tried before it is saved).
var ErrGone = errors.New("this model is not offered by Groq")

// ErrRefusedKey means Groq did not accept the key.
var ErrRefusedKey = errors.New("the saved key was not accepted by Groq")

// accountIDs are Groq organisation and key ids a message may name; they are hidden before a person sees it.
var accountIDs = regexp.MustCompile(`\b(org|gsk|proj)_[A-Za-z0-9]+`)

// maxList is the most of the list read: Groq's list is a few kilobytes.
const maxList = 1 << 20

// Models lists the models Groq offers now (active ones only), by maker then id. url "" is Groq's address.
func Models(ctx context.Context, client *http.Client, url, key string) ([]Model, error) {
	if url == "" {
		url = ModelsURL
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build the Groq models call: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("reach Groq: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, ErrRefusedKey
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("groq answered %d", res.StatusCode)
	}
	var out struct {
		Data []struct {
			ID      string `json:"id"`
			OwnedBy string `json:"owned_by"`
			Active  *bool  `json:"active"`
			Context int    `json:"context_window"`
			Created int64  `json:"created"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxList)).Decode(&out); err != nil {
		return nil, fmt.Errorf("read the Groq models: %w", err)
	}
	list := make([]Model, 0, len(out.Data))
	for _, m := range out.Data {
		if m.ID == "" || (m.Active != nil && !*m.Active) {
			continue
		}
		var added time.Time // zero when Groq does not say
		if m.Created > 0 {
			added = time.Unix(m.Created, 0).UTC()
		}
		list = append(list, Model{ID: m.ID, Maker: m.OwnedBy, Context: m.Context, Added: added})
	}
	sort.Slice(list, func(i, j int) bool {
		if a, b := strings.ToLower(list[i].Maker), strings.ToLower(list[j].Maker); a != b {
			return a < b
		}
		return list[i].ID < list[j].ID
	})
	return list, nil
}

// Gone says whether Groq's answer means the model asked for no longer exists or was withdrawn: 404, or a 400 naming
// model_not_found or model_decommissioned. body is the start of the answer.
func Gone(status int, body []byte) bool {
	if status == http.StatusNotFound {
		return true
	}
	return status == http.StatusBadRequest && (bytes.Contains(body, []byte("model_decommissioned")) || bytes.Contains(body, []byte("model_not_found")))
}

// Refused is Groq refusing a call it understood (any other 400): the model cannot do what was asked. Reason is Groq's
// own words, cut short, so a person choosing a model sees why. It counts as Base for the job's own error checks.
type Refused struct {
	Status int
	Reason string
	Base   error
}

func (e *Refused) Error() string {
	return fmt.Sprintf("%v (Groq answered %d: %s)", e.Base, e.Status, e.Reason)
}

// Unwrap lets errors.Is(err, Base) hold.
func (e *Refused) Unwrap() error { return e.Base }

// Reason is Groq's error message from the start of its answer, cut to 200 letters; "" when there is none.
func Reason(head []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(head, &e)
	msg := strings.TrimSpace(accountIDs.ReplaceAllString(e.Error.Message, "(hidden)"))
	if r := []rune(msg); len(r) > 200 {
		msg = string(r[:200])
	}
	return msg
}
