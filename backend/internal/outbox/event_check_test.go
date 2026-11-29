package outbox

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Every event name Mission Control queues must be allowed by ops.outbox's check in the newest migration that sets it.
// On 2026-11-29 order.address was added in Go but not in the check, and every address change failed on save.
func TestEveryEventIsAllowedByTheOutboxCheck(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "event.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		ast.Inspect(g, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil && strings.Count(s, ".") == 1 {
					names = append(names, s)
				}
			}
			return true
		})
	}
	files, _ := filepath.Glob("../../db/migrations/*.sql")
	sort.Strings(files)
	var check string
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(b), "+goose Down")
		if i := strings.Index(up, "ADD CONSTRAINT outbox_event_check"); i >= 0 {
			check = up[i:]
			check, _, _ = strings.Cut(check, ";")
		}
	}
	if check == "" || len(names) < 10 {
		t.Fatalf("found %d names and check %q", len(names), check)
	}
	for _, n := range names {
		if !strings.Contains(check, "'"+n+"'") {
			t.Errorf("event %q is not in the ops.outbox check; add a migration", n)
		}
	}
}
