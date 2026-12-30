package site

import (
	"strconv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// The Home Screen app card (HOME-SCREEN-APP-PLAN.md): the small card on the store that offers to add NORAVÉ to a
// phone's Home Screen or a computer, its steps for each device, and the footer link to them. Off until someone shows
// it. Every word is plain text and optional: the store has its defaults (store frontend src/lib/app-words.ts, the same
// as appWords here; TestDefaultsMatchTheStore compares them).

// App is the card as the editor shows it and saves it: whether the store offers it, and the words by key.
type App struct {
	On    bool              `json:"on"`
	Words map[string]string `json:"words"`
}

// appWord is one word of the card: its key, its longest length and the store's own words.
type appWord struct {
	key  string
	max  int
	text string
}

// appWords is every word of the card, in the order of the editor. To add one: a line here, its label in
// publish.SiteFields, and the same line in the store's app-words.ts and the editor's app-form.ts.
var appWords = []appWord{
	// The card and the footer link.
	{"title", 40, "Keep NORAVÉ close"},
	{"line_phone", 120, "Add the store to your Home Screen and open it in one tap."},
	{"line_computer", 120, "Place the house on your desktop and step in with one click."},
	{"show", 24, "Show me how"},
	{"add", 24, "Add"},
	{"later", 24, "Not now"},
	{"added", 30, "I have added it"},
	{"close", 24, "Close"},
	{"link_phone", 40, "Add to your Home Screen"},
	{"link_computer", 40, "Keep NORAVÉ on your desktop"},
	// The steps on an iPhone or iPad. They name the phone's own buttons.
	{"steps_phone", 50, "Add NORAVÉ in a few taps"},
	{"recall_menu", 60, "Menu, Share, Add to Home Screen"},
	{"recall_share", 60, "Share, Add to Home Screen"},
	{"menu_27", 120, "Tap the menu button beside the address"},
	{"menu_26", 120, "Tap the three dots beside the address"},
	{"menu_tip", 120, "If you see Share in the bar, tap it"},
	{"share", 120, "Tap Share"},
	{"more", 120, "Tap View More, or scroll down"},
	{"add_row", 120, "Tap Add to Home Screen"},
	{"web_app", 120, "Keep Open as Web App on"},
	{"confirm", 120, "Tap Add"},
	{"help_missing", 120, "Not in the list? Scroll to the end and tap Edit Actions."},
	{"help_safari", 120, "Cannot find it? Open this page in Safari."},
	// The steps everywhere else.
	{"steps_computer", 50, "Add NORAVÉ in a few clicks"},
	{"other_browser", 120, "Open your browser's share menu"},
	{"in_app", 120, "Tap the three dots, then open this page in your browser"},
	{"open_safari", 120, "Copy the address of this page and open it in Safari"},
	{"android", 120, "Open the browser menu, then tap Add to Home screen"},
	{"samsung", 120, "Open the menu, tap Add page to, then Home screen"},
	{"mac", 120, "In Safari, open File, then Add to Dock. Needs macOS Sonoma or later."},
	{"computer", 120, "Use the install button in the address bar"},
	{"trademark", 120, "Apple, iPhone, iPad and Safari are trademarks of Apple."},
	// Inside the app, for someone not signed in there.
	{"signin_line", 120, "Sign in once to see your orders here."},
	{"signin_button", 24, "Sign in"},
}

// defaultApp is the store's own words, as Restore default puts them back. Off, as the card starts.
func defaultApp() App {
	words := make(map[string]string, len(appWords))
	for _, w := range appWords {
		words[w.key] = w.text
	}
	return App{Words: words}
}

// checkApp validates the card and returns it as the payload stores it: nil when it is off with nothing written, else
// whether it is on and only the words that are written.
func checkApp(in App) (any, map[string]string) {
	bad := map[string]string{}
	words := map[string]any{}
	known := make(map[string]bool, len(appWords))
	for _, w := range appWords {
		known[w.key] = true
		text, ok := catalog.CleanText(in.Words[w.key], false)
		switch {
		case !ok:
			bad["app."+w.key] = "Remove the special characters."
		case len([]rune(text)) > w.max:
			bad["app."+w.key] = "Keep this to " + strconv.Itoa(w.max) + " characters or fewer."
		case text != "":
			words[w.key] = text
		}
	}
	for k := range in.Words {
		if !known[k] {
			bad["app"] = "The Home Screen app has no words called that. Reload the page and try again."
		}
	}
	if len(bad) > 0 || (!in.On && len(words) == 0) {
		return nil, bad
	}
	return map[string]any{"on": in.On, "words": words}, bad
}

// appOf reads the card of a payload as the editor shows it, with every key. A site from before it reads off and empty.
func appOf(payload map[string]any) App {
	a, _ := payload["app"].(map[string]any)
	on, _ := a["on"].(bool)
	stored, _ := a["words"].(map[string]any)
	words := make(map[string]string, len(appWords))
	for _, w := range appWords {
		words[w.key] = str(stored[w.key])
	}
	return App{On: on, Words: words}
}

// appKeys are the readable fields of the card in the history and the diff.
func appKeys() []string {
	out := []string{"app_shown"}
	for _, w := range appWords {
		out = append(out, "app_"+w.key)
	}
	return out
}

// appFlat adds the card as readable fields for the history and the diff.
func appFlat(a App, out map[string]any) {
	out["app_shown"] = "Hidden"
	if a.On {
		out["app_shown"] = "Shown"
	}
	for k, v := range a.Words {
		out["app_"+k] = v
	}
}
