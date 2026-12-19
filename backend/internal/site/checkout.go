package site

import (
	"strconv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// The checkout words (checkout redesign, 26 Nov 2026): the line under the Checkout title, the three short
// reassurances beside Pay (a title and a line each), the line under Pay and the closing line under the order. Edited in Mission Control
// and published with the rest of the site. Every part is optional: the store has plain defaults for what is empty.

// Limits of the checkout words.
const (
	maxCheckoutLede    = 200
	maxCheckoutTitle   = 40
	maxCheckoutLine    = 160
	maxCheckoutClosing = 120
)

// Checkout is the checkout words as the editor shows them and saves them. Lede and the three lines are Markdown
// (bold, italic, links); the titles, the line under Pay, the line under This is a gift and the closing line are plain text.
type Checkout struct {
	Lede       string `json:"lede"`
	Note1Title string `json:"note1_title"`
	Note1Line  string `json:"note1_line"`
	Note2Title string `json:"note2_title"`
	Note2Line  string `json:"note2_line"`
	Note3Title string `json:"note3_title"`
	Note3Line  string `json:"note3_line"`
	PayLine    string `json:"pay_line"`
	GiftLine   string `json:"gift_line"`
	Closing    string `json:"closing"`
}

// checkCheckout validates the words a person typed and returns them as the payload stores them: nil when nothing is
// written, else only the parts that have words.
func checkCheckout(in Checkout) (any, map[string]string) {
	bad := map[string]string{}
	out := map[string]any{}
	plain := func(key, val string, limit int) {
		text, ok := catalog.CleanText(val, false)
		switch {
		case !ok:
			bad["checkout."+key] = "Remove the special characters."
		case len([]rune(text)) > limit:
			bad["checkout."+key] = "Keep this to " + strconv.Itoa(limit) + " characters or fewer."
		case text != "":
			out[key] = text
		}
	}
	md := func(key, val string, limit int) {
		text, ok := catalog.CleanText(val, true)
		switch {
		case !ok:
			bad["checkout."+key] = "Remove the special characters."
		case text == "":
		default:
			if msg := markdownField(text, mdText, "line", limit); msg != "" {
				bad["checkout."+key] = msg
			} else {
				out[key] = text
			}
		}
	}
	md("lede", in.Lede, maxCheckoutLede)
	plain("note1_title", in.Note1Title, maxCheckoutTitle)
	md("note1_line", in.Note1Line, maxCheckoutLine)
	plain("note2_title", in.Note2Title, maxCheckoutTitle)
	md("note2_line", in.Note2Line, maxCheckoutLine)
	plain("note3_title", in.Note3Title, maxCheckoutTitle)
	md("note3_line", in.Note3Line, maxCheckoutLine)
	plain("pay_line", in.PayLine, maxCheckoutClosing)
	plain("gift_line", in.GiftLine, maxCheckoutClosing)
	plain("closing", in.Closing, maxCheckoutClosing)
	if len(bad) > 0 || len(out) == 0 {
		return nil, bad
	}
	return out, bad
}

// checkoutOf reads the checkout words of a payload as the editor shows them.
func checkoutOf(payload map[string]any) Checkout {
	c, _ := payload["checkout"].(map[string]any)
	if c == nil {
		return Checkout{}
	}
	return Checkout{Lede: str(c["lede"]), Note1Title: str(c["note1_title"]), Note1Line: str(c["note1_line"]),
		Note2Title: str(c["note2_title"]), Note2Line: str(c["note2_line"]), Note3Title: str(c["note3_title"]),
		Note3Line: str(c["note3_line"]), PayLine: str(c["pay_line"]), GiftLine: str(c["gift_line"]), Closing: str(c["closing"])}
}

// checkoutKeys are the readable fields of the checkout words in the history and the diff.
var checkoutKeys = []string{"checkout_lede", "checkout_note1_title", "checkout_note1_line", "checkout_note2_title",
	"checkout_note2_line", "checkout_note3_title", "checkout_note3_line", "checkout_pay_line", "checkout_gift_line", "checkout_closing"}

// checkoutFlat adds the words as readable fields for the history and the diff, in the order of checkoutKeys.
func checkoutFlat(c Checkout, out map[string]any) {
	for i, v := range []string{c.Lede, c.Note1Title, c.Note1Line, c.Note2Title, c.Note2Line, c.Note3Title, c.Note3Line, c.PayLine, c.GiftLine, c.Closing} {
		out[checkoutKeys[i]] = v
	}
}
