package mail

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Customer emails (S6f): wording the owner writes in Mission Control, with details like {customer_name} in
// braces. Nothing here trusts the wording or a detail. The wording is Markdown parsed into a short allow list
// of shapes (paragraphs, bold, italic, links, lists) and every other shape is shown as the characters typed.
// A detail is data: it is put in after parsing, so a buyer called "*Ravi* [x](https://evil)" shows exactly that.
//
// How a detail gets in: every {name} that the email knows is first swapped for one private use character,
// then the wording is parsed, then the character is swapped for the cleaned value while the output is written.
// The wording is therefore never re-read as Markdown with a value in it. A {name} the email does not know is
// left as typed (a save refuses it first, see site/emails.go).

// Detail is one value the wording can use. The order of the list gives each detail its character.
type Detail struct{ Name, Value string }

// CustomerInput is one email to write.
type CustomerInput struct {
	Subject      string   // plain text with {name} details
	Body         string   // Markdown with {name} details
	Details      []Detail // the values, in the order of the email's list
	StoreURL     string   // the store's address, for links to a store page like /products
	Brand        string   // the name in the footer
	ContactEmail string   // shown in the footer when set
	Card         *CodeCard
}

// CodeCard is a code on its own card in the letter, after the opening line, with a button that brings the code to
// the store. Href is made by the caller from the store's address, never from the wording.
type CodeCard struct {
	Label, Code, Offer, Note string
	Button, Href             string
}

// CustomerOutput is the finished email.
type CustomerOutput struct{ Subject, HTML, Text string }

const (
	detailBase   = 0xE000 // the first private use character; detail i is detailBase+i
	maxDetails   = 256
	maxValueRuns = 200 // longest value, in letters, whatever the caller allows
	maxSubject   = 150 // longest finished subject, in letters
)

var detailPattern = regexp.MustCompile(`\{([a-z_]+)\}`)

// FindDetails lists the details found in wording: only {lowercase_and_underscores} counts, any other brace stays
// as typed.
func FindDetails(src string) []string {
	var out []string
	for _, m := range detailPattern.FindAllStringSubmatch(src, -1) {
		out = append(out, m[1])
	}
	return out
}

// isPrivate says whether r is in the private use block the details are written with.
func isPrivate(r rune) bool { return r >= 0xE000 && r <= 0xF8FF }

// Protect swaps every {name} in names for its private use character, and removes any private use character
// the wording already held, so only a real {name} can ever become a value.
func Protect(src string, names []string) string {
	src = strings.Map(func(r rune) rune {
		if isPrivate(r) {
			return -1
		}
		return r
	}, src)
	return detailPattern.ReplaceAllStringFunc(src, func(m string) string {
		name := m[1 : len(m)-1]
		for i, n := range names {
			if n == name && i < maxDetails {
				return string(rune(detailBase + i))
			}
		}
		return m
	})
}

// HasPrivate says whether the wording holds a private use character (a save refuses it).
func HasPrivate(src string) bool { return strings.IndexFunc(src, isPrivate) >= 0 }

// HasBidi says whether the wording holds an invisible mark that flips the reading direction.
func HasBidi(src string) bool { return strings.IndexFunc(src, isBidi) >= 0 }

func isBidi(r rune) bool {
	return r == 0x200E || r == 0x200F || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x061C
}

// CleanDetail makes a value safe to put in an email: line breaks, tabs and other control characters become a
// space, direction marks and private use characters go, spaces are collapsed, and it is cut to max letters.
func CleanDetail(v string, max int) string {
	v = strings.ToValidUTF8(v, "")
	v = strings.Map(func(r rune) rune {
		switch {
		case isBidi(r) || isPrivate(r):
			return -1
		case unicode.IsControl(r):
			return ' '
		}
		return r
	}, v)
	v = strings.Join(strings.Fields(v), " ")
	if max <= 0 || max > maxValueRuns {
		max = maxValueRuns
	}
	if utf8.RuneCountInString(v) > max {
		v = strings.TrimSpace(string([]rune(v)[:max]))
	}
	return v
}

// values cleans the details once, indexed like their characters.
func values(details []Detail) []string {
	out := make([]string, len(details))
	for i, d := range details {
		out[i] = CleanDetail(d.Value, maxValueRuns)
	}
	return out
}

func names(details []Detail) []string {
	out := make([]string, len(details))
	for i, d := range details {
		out[i] = d.Name
	}
	return out
}

// resolve writes the values into protected text. When a value is empty it leaves nothing, and one space next
// to it goes too: the one before , . ! ? : ; and the one that would double up. Used for every output, so the
// HTML and the plain text read the same.
func resolve(s string, vals []string) string {
	rs := []rune(s)
	out := make([]rune, 0, len(rs))
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if !isPrivate(r) {
			out = append(out, r)
			continue
		}
		idx := int(r - detailBase)
		v := ""
		if idx >= 0 && idx < len(vals) {
			v = vals[idx]
		}
		if v != "" {
			out = append(out, []rune(v)...)
			continue
		}
		spaceBefore := len(out) == 0 || out[len(out)-1] == ' '
		if i+1 < len(rs) {
			next := rs[i+1]
			switch {
			case strings.ContainsRune(",.!?:;", next) && len(out) > 0 && out[len(out)-1] == ' ':
				out = out[:len(out)-1]
			case next == ' ' && spaceBefore:
				i++ // two spaces would meet, or the line would start with one
			}
		} else if len(out) > 0 && out[len(out)-1] == ' ' {
			out = out[:len(out)-1] // a value at the end of the line leaves no trailing space
		}
	}
	return string(out)
}

// subjectOf writes the subject: plain text, so nothing is HTML escaped.
func subjectOf(subject string, details []Detail, vals []string) string {
	s := resolve(Protect(subject, names(details)), vals)
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || isBidi(r) {
			return ' '
		}
		return r
	}, s)), " ")
	if utf8.RuneCountInString(s) > maxSubject {
		s = strings.TrimSpace(string([]rune(s)[:maxSubject]))
	}
	return s
}

// MaskEmail hides most of an address for logs and history: harpreet@gmail.com becomes h***@gmail.com.
func MaskEmail(e string) string {
	at := strings.LastIndex(e, "@")
	if at < 1 {
		return "***"
	}
	return e[:1] + "***" + e[at:]
}
