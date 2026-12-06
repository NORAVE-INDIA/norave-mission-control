// Package aiwrite is the AI writing button (Phase 2, SEO plan 3c): it drafts a product's search title and
// description from the product's own facts with Groq, and checks every answer against the house rules before a
// person sees it. Only product and brand facts are sent: never a shopper's details, an order or a price.
package aiwrite

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// MaxDescription is the most letters a search description keeps before search engines cut it.
const MaxDescription = 155

var (
	dashes   = regexp.MustCompile(`[\x{2014}\x{2013}]|--`)
	plain    = regexp.MustCompile(`\bNORAVE\b|\b[Nn]orave\b`)
	places   = regexp.MustCompile(`(?i)\b(ludhiana|patiala|punjab|india|indian)\b`)
	web      = regexp.MustCompile(`(?i)https?://|www\.|\b[a-z0-9-]+\.(com|in|net|org|co|io|shop|store)\b`)
	email    = regexp.MustCompile(`[^\s@]+@[^\s@]+\.[^\s@]+`)
	handle   = regexp.MustCompile(`(^|\s)@[A-Za-z0-9_.]{2,}`)
	phone    = regexp.MustCompile(`\d[\d\s-]{7,}\d`)
	boasts   = regexp.MustCompile(`(?i)\b(best|cheapest|number one|no\.? ?1)\b|#1\b`)
	currency = regexp.MustCompile(`₹|\bRs\.?\s?\d|\bINR\b`)
)

// Check returns what breaks the house rules in a drafted title and description, in plain words; empty means fine.
// titleRoom is how many letters the title may have before the store adds its own ending (" | NORAVÉ").
func Check(title, description string, titleRoom int) []string {
	var out []string
	add := func(s string) { out = append(out, s) }
	t, d := strings.TrimSpace(title), strings.TrimSpace(description)
	switch n := utf8.RuneCountInString(t); {
	case n == 0:
		add("The title is empty.")
	case n > titleRoom:
		add(fmt.Sprintf("The title has %d letters; it may have %d before the store adds its name.", n, titleRoom))
	}
	switch n := utf8.RuneCountInString(d); {
	case n == 0:
		add("The description is empty.")
	case n > MaxDescription:
		add(fmt.Sprintf("The description has %d letters; it may have %d.", n, MaxDescription))
	}
	both := t + "\n" + d
	if web.MatchString(both) {
		add("It has a web address.")
	}
	out = append(out, CheckWords(both)...)
	if currency.MatchString(both) {
		add("It names a price; search results show the live price on their own.")
	}
	return out
}

// storeAddress is the store's own address, which may appear in words (a paper pointing to the refunds page).
var storeAddress = regexp.MustCompile(`(?i)(^|[^@\w.])norave\.in\b(/[a-z0-9]+(?:[/-][a-z0-9]+)*)?`)

// wordRules are the house rules every word a person reads keeps, written or default (Phase D): the search words add
// no web address and no price on top.
var wordRules = []struct {
	re  *regexp.Regexp
	why string
}{
	{dashes, "It uses a long dash or a double dash."},
	{plain, "It writes the brand without the accent: it is NORAVÉ."},
	{places, "It names a place."},
	{email, "It has an email address."},
	{handle, "It has an @ handle."},
	{phone, "It has a phone number."},
	{boasts, `It claims "best" or "cheapest".`},
}

// CheckWords returns the house rules the words break, in plain words; empty means fine. A store address
// (norave.in/pages/refunds) is allowed: papers and pages may point to the store.
func CheckWords(text string) []string {
	text = storeAddress.ReplaceAllString(text, "$1") // the domain is written plain by law of the web, not a brand slip
	// An email address is checked whole by its own rule; its parts (care@norave.in) are not a brand or a handle.
	bare := email.ReplaceAllString(text, " ")
	var out []string
	for _, c := range wordRules {
		in := bare
		if c.re == email {
			in = text
		}
		if c.re.MatchString(in) {
			out = append(out, c.why)
		}
	}
	return out
}
