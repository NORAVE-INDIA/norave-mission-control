package mcp

import (
	"os"
	"sort"
	"strings"
	"testing"
)

// tools.lock is every released tool with its required inputs (plan section 4, layer 1). An app keeps the list it
// loaded until it refreshes, so a released tool is never renamed or removed and never gains a required input: an
// old list keeps working. A new tool is added to the lock in the same change (UPDATE_TOOLS_LOCK=1 go test -run Lock
// writes it; review the diff: only additions belong there).
func TestToolsLockKeepsOldListsWorking(t *testing.T) {
	current := map[string][]string{}
	for _, c := range allCards() {
		req := []string{}
		if c.Input != nil {
			if r, ok := c.Input["required"].([]string); ok {
				req = append(req, r...)
			}
		}
		sort.Strings(req)
		current[c.Name] = req
	}
	if os.Getenv("UPDATE_TOOLS_LOCK") == "1" {
		names := make([]string, 0, len(current))
		for n := range current {
			names = append(names, n)
		}
		sort.Strings(names)
		var b strings.Builder
		b.WriteString("# Released MCP tools and their required inputs. Only ever add lines (see lock_test.go).\n")
		for _, n := range names {
			b.WriteString(n + ": " + strings.Join(current[n], ",") + "\n")
		}
		if err := os.WriteFile("tools.lock", []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile("tools.lock")
	if err != nil {
		t.Fatal(err)
	}
	locked := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, req, _ := strings.Cut(line, ": ")
		locked[name] = true
		now, ok := current[name]
		if !ok {
			t.Errorf("%s was released and is gone: an app holding the old list would fail; keep it, hidden if renamed", name)
			continue
		}
		was := map[string]bool{}
		for _, r := range strings.Split(req, ",") {
			was[r] = true
		}
		for _, r := range now {
			if !was[r] {
				t.Errorf("%s now requires %q: an app holding the old list would fail; make it optional", name, r)
			}
		}
	}
	for n := range current {
		if !locked[n] {
			t.Errorf("%s is new: add it to tools.lock (UPDATE_TOOLS_LOCK=1)", n)
		}
	}
}
