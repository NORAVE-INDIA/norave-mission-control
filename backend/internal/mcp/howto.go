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
