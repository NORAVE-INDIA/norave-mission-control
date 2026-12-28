package site

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/aiwrite"
)

// TestDefaultsPass: every Site content default passes its card's own check and the house rules (Phase D, Dc), so
// Restore default can never be refused on Save or Publish.
func TestDefaultsPass(t *testing.T) {
	d := SiteDefaults
	noProblems := func(part string, bad map[string]string) {
		t.Helper()
		if len(bad) > 0 {
			t.Errorf("%s defaults are refused: %v", part, bad)
		}
	}
	_, bad := checkBrand(d.Brand)
	noProblems("brand", bad)
	_, bad = checkAnnouncement(Announcement{Text: d.Announcement, On: true})
	noProblems("announcement", bad)
	_, bad = checkNotice(d.Notice)
	noProblems("notice", bad)
	_, bad = checkNotify(d.Notify)
	noProblems("notify", bad)
	_, bad = checkCheckout(d.Checkout)
	noProblems("checkout", bad)
	_, bad = checkContact(Contact{Questions: d.Contact.Questions})
	noProblems("contact", bad)
	_, bad = checkFrame(d.Frame)
	noProblems("frame", bad)
	_, bad = checkApp(d.App)
	noProblems("app", bad)
	_, bad = checkSeason(Season{Look: seasonOff, Strength: seasonFull, Words: d.Season})
	noProblems("season", bad)
	_, bad = checkFooter(Footer{Note: d.Footer.Note})
	noProblems("footer", bad)
	_, bad = checkSEO(SEO{Title: d.SEO.Title, TitleTemplate: d.SEO.TitleTemplate, Description: d.SEO.Description})
	noProblems("seo", bad)
	for state, w := range d.Mode {
		_, bad = checkMode(Mode{State: state, Title: w.Title, Body: w.Body})
		noProblems("mode "+state, bad)
		for _, text := range []string{w.Title, w.Body} {
			if p := aiwrite.CheckWords(text); len(p) > 0 {
				t.Errorf("%q breaks a house rule: %v", text, p)
			}
		}
	}
	if len(d.Mode) != 2 {
		t.Errorf("closed page words for %d modes, want opening soon and back shortly", len(d.Mode))
	}
	_, _, bad, err := checkHome(HomeInput{Eyebrow: d.Home.Eyebrow, Headline: d.Home.Headline, Body: d.Home.Body})
	if err != nil {
		t.Fatal(err)
	}
	noProblems("home", bad)

	words := []string{d.Brand.Name, d.Brand.Tagline, d.Announcement, d.Notice.Text, d.Notice.Allow, d.Notice.Day, d.Notify.Button, d.Notify.Line,
		d.Notify.Done, d.Checkout.Lede, d.Checkout.Note1Title, d.Checkout.Note1Line, d.Checkout.Note2Title, d.Checkout.Note2Line,
		d.Checkout.Note3Title, d.Checkout.Note3Line, d.Checkout.PayLine, d.Checkout.GiftLine, d.Checkout.Closing, d.Frame.DockHome, d.Frame.DockOffers, d.Frame.DockBag, d.Frame.SearchLabel, d.Frame.SearchPlaceholder, d.Frame.Promise1, d.Frame.Promise2, d.Frame.Promise3, d.Frame.Promise4, d.Home.Eyebrow, d.Home.Headline, d.Home.Body,
		d.Footer.Note, d.SEO.Title, d.SEO.TitleTemplate, d.SEO.Description}
	for _, w := range appWords {
		words = append(words, w.text)
	}
	for _, w := range []SeasonWords{d.Season.Christmas, d.Season.NewYear} {
		words = append(words, w.Headline, w.Line, w.Button)
	}
	for _, q := range d.Contact.Questions {
		words = append(words, q.Question, q.Answer)
	}
	for _, w := range words {
		if strings.TrimSpace(w) == "" {
			t.Error("a default is empty")
		}
		if p := aiwrite.CheckWords(w); len(p) > 0 {
			t.Errorf("%q breaks a house rule: %v", w, p)
		}
	}
}

// TestDefaultsMatchTheStore: Checkout, Notify me, season and the visit counting notice defaults are the words the store shows
// when a box is empty, so a restored box and an empty one read the same. The store keeps its copy in its own repo,
// beside this one; the test is skipped when it is not there (CI checks out one repo).
func TestDefaultsMatchTheStore(t *testing.T) {
	root := "../../../../norave-store/frontend/src/lib/"
	read := func(file string, blocks ...string) map[string]string {
		t.Helper()
		src, err := os.ReadFile(root + file)
		if err != nil {
			t.Skipf("the store's %s is not beside this repo", file)
		}
		text := string(src)
		for _, block := range blocks {
			i := strings.Index(text, block)
			if i < 0 {
				t.Fatalf("%s has no %s", file, block)
			}
			text = text[i:]
		}
		if len(blocks) > 0 {
			end := blockEnd.FindStringIndex(text)
			if end == nil {
				t.Fatalf("%s: %v does not end", file, blocks)
			}
			text = text[:end[0]]
		}
		out := map[string]string{}
		for _, m := range storeWord.FindAllStringSubmatch(text, -1) {
			out[m[1]] = m[2]
		}
		return out
	}
	same := func(part string, store, ours map[string]string) {
		t.Helper()
		for k, v := range ours {
			if store[k] != v {
				t.Errorf("%s.%s: the store says %q, Mission Control %q", part, k, store[k], v)
			}
		}
	}
	d := SiteDefaults
	same("checkout", read("checkout-words.ts", "CHECKOUT_WORDS"), map[string]string{"lede": d.Checkout.Lede, "note1_title": d.Checkout.Note1Title,
		"note1_line": d.Checkout.Note1Line, "note2_title": d.Checkout.Note2Title, "note2_line": d.Checkout.Note2Line, "note3_title": d.Checkout.Note3Title,
		"note3_line": d.Checkout.Note3Line, "pay_line": d.Checkout.PayLine, "gift_line": d.Checkout.GiftLine, "closing": d.Checkout.Closing})
	same("notify", read("notify-defaults.ts", "NOTIFY_DEFAULTS"), map[string]string{"button": d.Notify.Button, "line": d.Notify.Line, "done": d.Notify.Done,
		"size_button": d.Notify.SizeButton, "size_line": d.Notify.SizeLine, "size_done": d.Notify.SizeDone})
	same("notice", read("analytics/notice-defaults.ts", "NOTICE_DEFAULTS"), map[string]string{"text": d.Notice.Text, "allow": d.Notice.Allow, "day": d.Notice.Day})
	for side, words := range map[string]SeasonWordSet{"HIS_WORDS": d.Season, "HER_WORDS": d.SeasonWomen} {
		for look, w := range map[string]SeasonWords{"christmas: {": words.Christmas, "new_year: {": words.NewYear} {
			same("season "+side+" "+look, read("season-words.ts", side, look), map[string]string{"headline": w.Headline, "line": w.Line, "button": w.Button, "closing": w.Closing, "ribbon": w.Ribbon})
		}
	}
	app := read("app-words.ts", "APP_WORDS")
	same("app", app, d.App.Words)
	if len(app) != len(d.App.Words) {
		t.Errorf("app: the store has %d words, Mission Control %d", len(app), len(d.App.Words))
	}
}

// storeWord reads one `key: "words",` line of the store's defaults files.
var storeWord = regexp.MustCompile(`(?m)^\s+(\w+): "(.*)",$`)

// blockEnd is the line that closes the innermost block of words.
var blockEnd = regexp.MustCompile(`\n\s*\}`)
