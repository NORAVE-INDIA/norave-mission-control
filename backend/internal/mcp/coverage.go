package mcp

import (
	"regexp"
	"strings"
)

var coverParam = regexp.MustCompile(`\{[^}]+\}`)

// CoverKey is a route as the coverage test compares it: the method and path with every parameter written {}.
func CoverKey(route string) string {
	return coverParam.ReplaceAllString(strings.TrimSpace(route), "{}")
}

// CoveredRoutes is every route a tool calls or a how to entry answers for, with the tool or entry that covers it, for
// the coverage test (plan section 10, F6c): a screen cannot ship without its tool or its steps.
func CoveredRoutes() map[string]string {
	out := map[string]string{}
	for _, c := range allCards() {
		for _, r := range c.Covers {
			out[CoverKey(r)] = c.Name
		}
	}
	for _, h := range howtos {
		for _, r := range h.Routes {
			out[CoverKey(r)] = "how to: " + h.ID
		}
	}
	return out
}
