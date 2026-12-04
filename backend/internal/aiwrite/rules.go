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
	checks := []struct {
		re  *regexp.Regexp
		why string
	}{
		{dashes, "It uses a long dash or a double dash."},
		{plain, "It writes the brand without the accent: it is NORAVÉ."},
		{places, "It names a place."},
		{web, "It has a web address."},
		{email, "It has an email address."},
		{handle, "It has an @ handle."},
		{phone, "It has a phone number."},
		{boasts, `It claims "best" or "cheapest".`},
		{currency, "It names a price; search results show the live price on their own."},
	}
	for _, c := range checks {
		if c.re.MatchString(both) {
			add(c.why)
		}
	}
	return out
}
