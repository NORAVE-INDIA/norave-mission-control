package site

import (
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// Store mode (S6f): whether shoppers see the store, an opening soon page before launch, or a back shortly page
// during maintenance. The headline and message are the owner's own words in Markdown. While the store is not open
// the store shows only that page and tells search engines not to list it (store frontend site-shell.tsx).

// The store modes.
const (
	modeOpen        = "open"
	modeComingSoon  = "coming_soon"
	modeMaintenance = "maintenance"
)

// Limits of the mode page, in letters a shopper reads.
const (
	maxModeTitle = 80
	maxModeBody  = 300
)

// modeNames are the modes as people read them, for the history and the diff.
var modeNames = map[string]string{modeOpen: "Open", modeComingSoon: "Opening soon", modeMaintenance: "Back shortly"}

// Mode is the store's mode with the page shown while it is not open.
type Mode struct {
	State string `json:"state"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// checkMode validates the mode a person picked. A closed store needs a headline with words a shopper can read
// (Markdown marks alone, like **, do not count) and returns it as the payload stores it. The words are kept when
// the store opens again, so the next closure starts from them.
func checkMode(in Mode) (map[string]any, map[string]string) {
	bad := map[string]string{}
	// The state is always sent: a save that left it out must not quietly reopen a closed store.
	state := in.State
	if _, ok := modeNames[state]; !ok {
		bad["mode.state"] = "Choose open, opening soon or back shortly."
	}
	title, ok := catalog.CleanText(in.Title, false)
	switch {
	case !ok:
		bad["mode.title"] = "Remove the special characters."
	case state != modeOpen && bad["mode.state"] == "" && checkMarkdown(title, mdLine).visible == 0:
		bad["mode.title"] = "Write the headline shoppers see while the store is closed."
	default:
		if msg := markdownField(title, mdLine, "headline", maxModeTitle); msg != "" {
			bad["mode.title"] = msg
		}
	}
	body, ok := catalog.CleanText(in.Body, true)
	if !ok {
		bad["mode.body"] = "Remove the special characters."
	} else if msg := markdownField(body, mdText, "message", maxModeBody); msg != "" {
		bad["mode.body"] = msg
	}
	return map[string]any{"state": state, "title": title, "body": body}, bad
}

// modeOf reads the mode of a payload. A site published before modes existed is open.
func modeOf(payload map[string]any) Mode {
	m, _ := payload["mode"].(map[string]any)
	out := Mode{State: str(m["state"]), Title: str(m["title"]), Body: str(m["body"])}
	if _, ok := modeNames[out.State]; !ok {
		out.State = modeOpen
	}
	return out
}

// modeFlat adds the mode as readable fields for the history and the diff.
func modeFlat(m Mode, out map[string]any) {
	out["mode_state"], out["mode_title"], out["mode_body"] = modeNames[m.State], m.Title, m.Body
}

// modeReadiness warns before publishing a store that shoppers cannot see.
func modeReadiness(m Mode) []Item {
	switch m.State {
	case modeComingSoon:
		return []Item{{"STORE_NOT_OPEN", "The store is set to opening soon, so shoppers see only that page.", "mode", levelWarning}}
	case modeMaintenance:
		return []Item{{"STORE_NOT_OPEN", "The store is set to back shortly, so shoppers see only that page.", "mode", levelWarning}}
	}
	return nil
}
