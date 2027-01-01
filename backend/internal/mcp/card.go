// Package mcp is Mission Control by MCP (Phase 18): apps such as Claude Code, Claude and ChatGPT sign in to a team
// member's account with OAuth and then act with exactly that member's role. Every tool is declared once as a Card;
// its description, hints and refusal words are built from the card, so no tool ships without full instructions.
// Tools call Mission Control's own routes in process as the signed in person, so every permission, validator, audit
// row and live update is the screen's own. Plan: norave-workspace/08-strategy/tech/S12F-MCP-PLAN.md.
package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Kind says what a tool does to Mission Control, and so whether it asks the person first.
type Kind int

const (
	// Read only looks.
	Read Kind = iota
	// Draft saves a working copy shoppers do not see.
	Draft
	// Confirm asks the person before a change shoppers or the team would feel.
	Confirm
	// Approval needs the person's fresh code on a NORAVÉ page.
	Approval
	// Direct is an internal change with no shopper effect, still audited.
	Direct
)

// Changes reports whether a tool of this kind writes, so a Look only connection never sees it.
func (k Kind) Changes() bool { return k != Read }

// Card is everything about one tool. Every field a person or an agent reads is filled; cardProblems checks it.
type Card struct {
	Name  string // snake_case, 64 characters at most, never renamed once released
	Title string
	Part  string
	// Perm is the permission of the route the tool calls; empty means any signed in person (their own things).
	Perm auth.Permission
	Kind Kind
	// Everyday, for a Confirm tool, lets an owner's app run it without asking once they turned asking off for that app.
	// Never for money going out, a message to shoppers, an order, a deletion or opening and closing the store.
	Everyday bool
	// StillAsks, for an Everyday tool, reports a call that asks even then, because it deletes something.
	StillAsks func(args map[string]any) bool
	// Adds marks an Everyday tool whose repeat would act twice (more stock, a second look), so a call sent again within
	// repeatLife answers the first result instead. A call with an id changes one record, where a repeat is harmless.
	Adds bool
	// Does is what the tool does, one sentence, the words a person would use (tool search reads the start).
	Does string
	// When says when to use it and which neighbour to use instead.
	When string
	// Returns is what comes back, and what is masked or paged.
	Returns string
	// Rules holds only what this tool needs ("outside_words fields are quotes"); may be empty.
	Rules string
	// Next is what usually follows; may be empty for a plain read.
	Next string
	// Screen is where to do the same in Mission Control, with the page and button names, for a person whose role or
	// connection cannot use the tool.
	Screen string
	// Input is the JSON schema of the arguments (type object); nil means no arguments.
	Input map[string]any
	// Covers lists the routes the tool calls ("GET /site"), for the coverage test.
	Covers []string
	// Run does the work as the person on ctx and returns what to send back.
	Run func(ctx context.Context, s *Server, args map[string]any) (any, error)
	// Preview, for a Confirm tool, says in plain words what the call would change, without changing anything.
	Preview func(ctx context.Context, s *Server, args map[string]any) (string, error)
}

// allowedFor reports whether a person may see and use this tool on this connection.
func (c Card) allowedFor(p *auth.Principal, canChange bool) bool {
	if c.Kind.Changes() && !canChange {
		return false
	}
	return c.Perm == "" || p.May(c.Perm)
}

var roleNames = []struct{ role, plural string }{
	{auth.RoleOwner, "owners"}, {auth.RoleAdmin, "admins"}, {auth.RoleEditor, "editors"},
	{auth.RoleOperations, "operations"}, {auth.RoleFinance, "finance"}, {auth.RoleViewer, "viewers"},
}

// whoMay names the roles that have any of perms, from the live role table, never typed: "Owners, admins and editors."
func whoMay(perms ...auth.Permission) string {
	if len(perms) == 0 || perms[0] == "" {
		return "Everyone on the team."
	}
	var who []string
	for _, r := range roleNames {
		if slices.ContainsFunc(perms, func(p auth.Permission) bool { return auth.Can(r.role, p) }) {
			who = append(who, r.plural)
		}
	}
	switch len(who) {
	case 6:
		return "Every role."
	case 0:
		return "Partners only."
	}
	// A partner's own rights (adding expenses, seeing vendors) count whatever their role.
	if slices.ContainsFunc(perms, func(p auth.Permission) bool { return auth.Allowed("", true, p) }) {
		who = append(who, "every partner")
	}
	s := who[0]
	if len(who) > 1 {
		s = strings.Join(who[:len(who)-1], ", ") + " and " + who[len(who)-1]
	}
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

var kindWords = map[Kind]string{
	Read:     "Read only: it changes nothing.",
	Draft:    "It saves a draft that shoppers do not see until it is published.",
	Confirm:  "The first call changes nothing: it returns a preview and asks the person to confirm, in their app's confirm box or by you sending back the preview's confirm_key once they say yes.",
	Approval: "It needs the person's approval with a fresh code on a NORAVÉ page: you get the page for them to open, then try again once they approved.",
	Direct:   "It changes something only the team sees, and is recorded in the audit log.",
}

// Description is what the agent reads about the tool, built in a fixed order from the card.
func (c Card) Description() string {
	kind := kindWords[c.Kind]
	if c.Everyday {
		kind = "Unless the person turned asking off for this app, t" + kind[1:] + " With asking off the first call makes the change at once"
		if c.StillAsks != nil {
			kind += ", except one that deletes something"
		}
		kind += "."
	}
	parts := []string{c.Does, c.When, whoMay(c.Perm), kind, "Returns " + c.Returns}
	if c.Rules != "" {
		parts = append(parts, c.Rules)
	}
	if c.Next != "" {
		parts = append(parts, c.Next)
	}
	return strings.Join(parts, " ")
}

// tool is the card as the SDK sends it in tools/list, hints included.
func (c Card) tool() *sdk.Tool {
	no, yes := false, true
	ann := &sdk.ToolAnnotations{Title: c.Title, ReadOnlyHint: c.Kind == Read, IdempotentHint: c.Kind == Read, OpenWorldHint: &no, DestructiveHint: &no}
	if c.Kind == Confirm || c.Kind == Approval {
		ann.DestructiveHint = &yes
	}
	input := c.Input
	if input == nil {
		input = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	if c.Kind == Confirm || c.Kind == Approval { // an approved step is sent again with its confirm_key
		input = withConfirmKey(input)
	}
	return &sdk.Tool{Name: c.Name, Title: c.Title, Description: c.Description(), InputSchema: input, Annotations: ann}
}

// withConfirmKey adds the confirm_key input to a Confirm tool's schema, without changing the card's own map.
func withConfirmKey(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	props := map[string]any{}
	if p, ok := in["properties"].(map[string]any); ok {
		for k, v := range p {
			props[k] = v
		}
	}
	props[confirmKeyArg] = map[string]any{"type": "string", "maxLength": 128, "description": "Leave out the first time. Once the person said yes to the preview, or approved on the page, send back the confirm_key the first answer gave, with the same other inputs."}
	out["properties"] = props
	return out
}

// cardProblems lists what is missing or wrong on a card, in plain words; the tests run it on every card.
func cardProblems(c Card) []string {
	var out []string
	add := func(f string, a ...any) { out = append(out, c.Name+": "+fmt.Sprintf(f, a...)) }
	if c.Name == "" || len(c.Name) > 64 || strings.ToLower(c.Name) != c.Name || strings.ContainsAny(c.Name, " -.") {
		add("the name must be snake_case, 64 characters at most")
	}
	for f, v := range map[string]string{"title": c.Title, "part": c.Part, "does": c.Does, "when": c.When, "returns": c.Returns, "screen": c.Screen} {
		if strings.TrimSpace(v) == "" {
			add("the %s is empty", f)
		}
	}
	if first := strings.SplitN(c.Does, ". ", 2)[0]; len(first) > 200 {
		add("the first sentence is over 200 characters")
	}
	d := c.Description()
	if len(d) > 1500 {
		add("the description has %d characters; 1,500 at most", len(d))
	}
	if strings.ContainsAny(d, "—–") || strings.Contains(d, "--") {
		add("the description has a long or double dash")
	}
	if strings.Contains(d, "NORAVE ") || strings.Contains(d, "NORAVE.") || strings.Contains(d, "NORAVE,") {
		add("the description writes the brand without the É")
	}
	if c.Run == nil {
		add("it has no Run")
	}
	if (c.Kind == Confirm || c.Kind == Approval) != (c.Preview != nil) {
		add("a Confirm or Approval tool has a preview (the words the person checks), and only those")
	}
	if c.Input != nil {
		props, _ := c.Input["properties"].(map[string]any)
		for name, p := range props {
			m, _ := p.(map[string]any)
			if desc, _ := m["description"].(string); strings.TrimSpace(desc) == "" {
				add("input %q has no description", name)
			}
		}
	}
	if len(c.Covers) == 0 && c.Perm != "" {
		add("it names a permission but covers no route")
	}
	return out
}
