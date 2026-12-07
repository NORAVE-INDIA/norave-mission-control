package mcp

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// howtoJSON is the one place for every "do it in Mission Control" step (plan section 6). The frontend's label test
// reads the same file: every page must exist and every quoted button name must be on its screen.
//
//go:embed howto_steps.json
var howtoJSON []byte

// howto is one thing that is not done through a connection, and how to do it on the screen.
type howto struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Keywords  []string `json:"keywords"`
	Why       string   `json:"why"`
	Perms     []string `json:"perms"`
	FreshCode bool     `json:"fresh_code"`
	Page      string   `json:"page"`
	Steps     []string `json:"steps"`
	// Routes are the Mission Control routes this entry answers for instead of a tool (the coverage test).
	Routes []string `json:"routes"`
}

var howtos = func() []howto {
	var out []howto
	if err := json.Unmarshal(howtoJSON, &out); err != nil {
		panic("mcp: howto_steps.json does not read: " + err.Error())
	}
	return out
}()

// matchHowto finds the entries a person's words point to, best first: plain keyword matching, no AI, so the same
// words always get the same steps.
func matchHowto(task string) []howto {
	t := " " + strings.ToLower(task) + " "
	type scored struct {
		h     howto
		score int
	}
	var hits []scored
	for _, h := range howtos {
		n := 0
		for _, k := range h.Keywords {
			if strings.Contains(t, strings.ToLower(k)) {
				n += 1 + strings.Count(k, " ") // a longer phrase is a stronger match
			}
		}
		if n > 0 {
			hits = append(hits, scored{h, n})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := make([]howto, 0, len(hits))
	for _, s := range hits {
		out = append(out, s.h)
	}
	return out
}

// mayAny reports whether the person has any of the entry's permissions (none listed means everyone, for themselves).
func mayAny(p *auth.Principal, perms []string) bool {
	if len(perms) == 0 {
		return true
	}
	for _, perm := range perms {
		if p.May(auth.Permission(perm)) {
			return true
		}
	}
	return false
}

// whoMayAny names who may, across the entry's permissions.
func whoMayAny(perms []string) string {
	if len(perms) == 0 {
		return "Everyone, for their own account."
	}
	if len(perms) == 1 {
		return whoMay(auth.Permission(perms[0]))
	}
	return "The roles of each page."
}

// answer is what how_to_in_mission_control sends back for one entry.
func (s *Server) howtoAnswer(p *auth.Principal, h howto) map[string]any {
	you := "You can do this."
	if !mayAny(p, h.Perms) {
		you = fmt.Sprintf("Your role (%s) cannot do this; ask someone who can.", p.Role)
	}
	steps := make([]string, len(h.Steps))
	for i, st := range h.Steps {
		steps[i] = fmt.Sprintf("%d. %s", i+1, st)
	}
	return map[string]any{
		"what":                  h.Title,
		"not_through_this_app":  "This is not done through the connection. " + h.Why,
		"who_can":               whoMayAny(h.Perms),
		"you":                   you,
		"steps":                 steps,
		"asks_for_a_fresh_code": h.FreshCode,
		"link":                  s.Issuer + h.Page,
	}
}

// genericWords say nothing about which tool is meant ("change the price": price is what counts).
var genericWords = map[string]bool{"the": true, "and": true, "for": true, "with": true, "from": true, "this": true, "that": true, "want": true,
	"please": true, "need": true, "change": true, "make": true, "edit": true, "update": true, "can": true, "how": true, "our": true, "new": true, "set": true}

// taskWords are the words of a person's ask that can point to a tool.
func taskWords(task string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(task), func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }) {
		if len(w) >= 3 && !genericWords[w] {
			out = append(out, w)
		}
	}
	return out
}

// blockedTool finds a tool the person's role or connection cannot use that their words point to, so the answer is
// that tool's own screen steps (plan section 6): "change the belt's price" as an editor lands on schedule_price.
func (s *Server) blockedTool(p *auth.Principal, canChange bool, task string) (Card, bool) {
	words := taskWords(task)
	best, bestScore := Card{}, 0
	for _, c := range s.cards {
		if c.allowedFor(p, canChange) {
			continue
		}
		hay := strings.ToLower(c.Title + " " + strings.ReplaceAll(c.Name, "_", " "))
		n := 0
		for _, w := range words {
			if strings.Contains(hay, w) {
				n++
			}
		}
		if n > bestScore {
			best, bestScore = c, n
		}
	}
	return best, bestScore > 0
}

// blockedAnswer is how_to's answer for a tool this person or connection cannot use: why, who can, and its screen steps.
func (s *Server) blockedAnswer(p *auth.Principal, canChange bool, c Card) map[string]any {
	why := fmt.Sprintf("Your role (%s) cannot do this; ask someone who can.", p.Role)
	if c.Perm == "" || p.May(c.Perm) {
		if !canChange {
			why = "This app is connected as Look only, so it cannot change anything. You can do it on the screen, or connect the app again as Look and change."
		}
	}
	return map[string]any{
		"what":                  c.Title,
		"not_through_this_app":  "This is not done through this connection for you.",
		"who_can":               whoMay(c.Perm),
		"you":                   why,
		"steps":                 []string{"1. In Mission Control: " + c.Screen},
		"asks_for_a_fresh_code": c.Kind == Approval,
		"link":                  s.Issuer,
	}
}
