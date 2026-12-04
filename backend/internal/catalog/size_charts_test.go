package catalog

import (
	"strings"
	"testing"
)

func TestCleanChart(t *testing.T) {
	ok := SizeChartInput{Name: " Hats by head size ", Kind: "hats", Columns: []string{"Hat size", "Head (cm)"},
		Rows: [][]string{{"7", "56"}, {"", ""}, {"7 1/4", "58"}}, Note: "Measure just above the ears."}
	got, bad := cleanChart(ok)
	if len(bad) != 0 || got.Name != "Hats by head size" || len(got.Rows) != 2 {
		t.Fatalf("a good chart: %+v %v (an empty row is dropped, the name trimmed)", got, bad)
	}
	cases := []struct {
		name  string
		edit  func(in *SizeChartInput)
		field string
	}{
		{"no name", func(in *SizeChartInput) { in.Name = "  " }, "name"},
		{"unknown kind", func(in *SizeChartInput) { in.Kind = "gloves" }, "kind"},
		{"no columns", func(in *SizeChartInput) { in.Columns = nil; in.Rows = nil }, "columns"},
		{"too many columns", func(in *SizeChartInput) { in.Columns = make([]string, MaxChartColumns+1) }, "columns"},
		{"a column twice", func(in *SizeChartInput) { in.Columns = []string{"Size", "size"}; in.Rows = nil }, "columns.1"},
		{"an empty column", func(in *SizeChartInput) { in.Columns = []string{"Size", ""}; in.Rows = nil }, "columns.1"},
		{"a short row", func(in *SizeChartInput) { in.Rows = [][]string{{"7"}} }, "rows.0"},
		{"too many rows", func(in *SizeChartInput) { in.Rows = make([][]string, MaxChartRows+1) }, "rows"},
		{"a long cell", func(in *SizeChartInput) { in.Rows = [][]string{{"7", strings.Repeat("x", MaxChartCell+1)}} }, "rows.0.1"},
		{"a long note", func(in *SizeChartInput) { in.Note = strings.Repeat("x", MaxChartNote+1) }, "note"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := ok
			in.Columns = append([]string(nil), ok.Columns...)
			c.edit(&in)
			if _, bad := cleanChart(in); bad[c.field] == "" {
				t.Errorf("want a problem on %s, got %v", c.field, bad)
			}
		})
	}
}

func TestOnlyManagersChangeCharts(t *testing.T) {
	for role, want := range map[string]bool{"owner": true, "admin": true, "editor": true, "operations": false, "finance": false, "viewer": false} {
		if got := canManageCharts(Actor{Role: role}) == nil; got != want {
			t.Errorf("%s may change charts = %v, want %v", role, got, want)
		}
	}
}
