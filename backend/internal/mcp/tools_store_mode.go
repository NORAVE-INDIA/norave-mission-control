package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Opening and closing the store (owner, 9 Dec 2026): owners only, the closed page's headline and message chosen by
// the person, saved and published in one confirmed step. update_site refuses the mode part and publish_site refuses
// a draft that changes it for anyone else, so no other path opens or closes the store from a connected app.

// storeModeWords are the states as the preview says them.
var storeModeWords = map[string]string{
	"open":        "open the store, so shoppers see the whole store again",
	"coming_soon": "close the store, so shoppers see only the opening soon page",
	"maintenance": "close the store, so shoppers see only the back shortly page",
}

type storeMode struct {
	State string `json:"state"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// wantedMode checks set_store_mode's inputs against the site now and returns the site, the mode to publish and the
// preview's words. It refuses before anything changes: closing without the person's words, other unpublished
// changes waiting in the draft (they would go live with it), and a store already as asked.
func wantedMode(ctx context.Context, s *Server, args map[string]any) (map[string]json.RawMessage, storeMode, string, error) {
	want := storeMode{State: argString(args, "state"), Title: strings.TrimSpace(argString(args, "title")), Body: strings.TrimSpace(argString(args, "body"))}
	words, ok := storeModeWords[want.State]
	if !ok {
		return nil, want, "", plainError("state must be open, coming_soon or maintenance.")
	}
	if want.State != "open" && (want.Title == "" || want.Body == "") {
		return nil, want, "", plainError("Closing the store needs the headline and the message shoppers see. Read get_site part mode, show the person the words there, ask which headline and message to use, then call again with them as title and body. Nothing changed.")
	}
	view, err := siteView(ctx, s)
	if err != nil {
		return nil, want, "", err
	}
	var now storeMode
	if err := json.Unmarshal(view["mode"], &now); err != nil {
		return nil, want, "", err
	}
	if want.State == "open" { // the closed page's words are kept for the next closure, as the screen does
		want.Title, want.Body = now.Title, now.Body
	}
	changes, err := siteDiff(ctx, s)
	if err != nil {
		return nil, want, "", err
	}
	modeDrafted := slices.ContainsFunc(changes, isModeChange)
	if others := slices.DeleteFunc(changes, isModeChange); len(others) > 0 {
		return nil, want, "", plainError("The site's draft holds other unpublished changes (" + labelsWords(others) + "), and they would go live with this. Ask the person to publish or discard them first. Nothing changed.")
	}
	if !modeDrafted && now == want {
		return nil, want, "", plainError("The store is already like that, with these words. Nothing changed.")
	}
	if want.State != "open" {
		words += ", with the headline \"" + want.Title + "\" and the message \"" + want.Body + "\""
	}
	return view, want, words, nil
}

var setStoreModeCard = Card{
	Name: "set_store_mode", Title: "Open or close the store", Part: "Store content", Kind: Confirm, Perm: auth.PermStoreMode,
	Does:    "Opens the store to shoppers, or closes it behind a closed page (coming_soon for opening soon, maintenance for back shortly) with a headline and a message, and publishes it straight away.",
	When:    "Use it when the person asks to open, close or pause the store. Before closing, read get_site part mode, show the person the headline and message there and ask which words they want; send the words they choose as title and body.",
	Returns: "whether the store is open or closed now, the live version and when shoppers see it.",
	Rules:   "Headline and message are Markdown; run check_words on them first. It refuses while the site's draft holds other unpublished changes, so nothing else goes live with it.",
	Next:    "Say whether the store is open or closed now, and the words shoppers see.",
	Screen:  "Site content, Store mode, choose, Save draft, Publish.",
	Input: object([]string{"state"}, map[string]any{
		"state": map[string]any{"type": "string", "enum": []string{"open", "coming_soon", "maintenance"}, "description": "open, coming_soon (an opening soon page) or maintenance (a back shortly page)."},
		"title": text("Closing only: the closed page's headline, as the person chose it.", 200),
		"body":  text("Closing only: the closed page's message, as the person chose it.", 600),
	}),
	Covers: []string{"GET /site", "GET /site/diff", "PUT /site/draft", "POST /site/publish"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		_, _, words, err := wantedMode(ctx, s, args)
		if err != nil {
			return "", err
		}
		return strings.ToUpper(words[:1]) + words[1:] + ". It goes live at once.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		view, want, _, err := wantedMode(ctx, s, args) // checked again: the site may have changed since the preview
		if err != nil {
			return nil, err
		}
		raw, err := s.call(ctx, http.MethodPut, "/site/draft", nil, map[string]any{"mode": want, "revision": draftRevision(view)})
		if err != nil {
			return nil, err
		}
		var saved struct {
			Revision *int `json:"draft_revision"`
		}
		if err := json.Unmarshal(raw, &saved); err != nil || saved.Revision == nil {
			return nil, plainError("The store mode was saved as a draft but not published. Use publish_site to make it live.")
		}
		store, note := "open", "Store opened"
		if want.State != "open" {
			store, note = "closed", "Store closed"
		}
		// Publishing this revision is refused as out of date if anyone saved the draft in between, never taking their change live.
		raw, err = s.call(ctx, http.MethodPost, "/site/publish", nil, map[string]any{"revision": *saved.Revision, "note": note})
		if err != nil {
			return nil, err
		}
		var v struct {
			Version *int `json:"published_version"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return map[string]any{"store": store, "mode": want, "live_version": v.Version, "shoppers_see_it": "within a minute"}, nil
	},
}
