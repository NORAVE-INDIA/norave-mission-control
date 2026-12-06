// Package csvsafe keeps a downloaded CSV from running anything when it is opened in a spreadsheet. Every cell of
// every download (People lists, leads) goes through Row.
package csvsafe

import (
	"regexp"
	"strings"
)

// phoneLike is a phone number as people write it: an optional + at the start, then digits, spaces, brackets, dots
// and dashes. It cannot call anything, so it is left as typed and dials or imports as it is.
var phoneLike = regexp.MustCompile(`^\+?[0-9][0-9 ().-]*$`)

// plainNumber is an amount like -1500.00: a spreadsheet reads it as a number and it cannot call anything, so a loss
// stays a number the sheet adds up (14a: the profit and loss lost its minus lines to the apostrophe).
var plainNumber = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// Cell stops a spreadsheet from running a cell that starts like a formula. A formula can start with = + - @,
// and a spreadsheet skips leading spaces and line breaks before it looks, so those are looked past too. A phone
// number keeps its leading + untouched.
func Cell(v string) string {
	if v == "" || phoneLike.MatchString(v) || plainNumber.MatchString(v) {
		return v
	}
	if strings.ContainsRune("\t\r\n", rune(v[0])) {
		return "'" + v
	}
	if t := strings.TrimLeft(v, " \v\f"); t != "" && strings.ContainsRune("=+-@", rune(t[0])) {
		return "'" + v
	}
	return v
}

// Row makes every cell of one row safe.
func Row(cells ...string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = Cell(c)
	}
	return out
}
