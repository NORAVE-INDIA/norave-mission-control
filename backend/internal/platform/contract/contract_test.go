package contract

import (
	"strings"
	"testing"
)

func TestQualifyType(t *testing.T) {
	tests := []struct{ formatted, schema, want string }{
		{"text", "pg_catalog", "text"},
		{"citext", "public", "public.citext"},
		{"public.citext", "public", "public.citext"},
		{"timestamp with time zone", "pg_catalog", "timestamp with time zone"},
	}
	for _, tc := range tests {
		if got := qualifyType(tc.formatted, tc.schema); got != tc.want {
			t.Errorf("qualifyType(%q, %q) = %q, want %q", tc.formatted, tc.schema, got, tc.want)
		}
	}
}

func TestRenderIsSortedAndStable(t *testing.T) {
	rels := map[string]*relation{
		"b.zeta":  {schema: "b", name: "zeta", columns: []column{{"id", "uuid"}}},
		"a.alpha": {schema: "a", name: "alpha", columns: []column{{"x", "text"}, {"y", "integer"}}},
	}
	got, err := render(rels, []string{"b", "a"}, "Header line\n\nSecond")
	if err != nil {
		t.Fatal(err)
	}
	want := "-- Header line\n--\n-- Second\n\nCREATE SCHEMA a;\nCREATE SCHEMA b;\n\n" +
		"CREATE TABLE a.alpha (\n  x text,\n  y integer\n);\n\n" +
		"CREATE TABLE b.zeta (\n  id uuid\n);\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if _, err := render(map[string]*relation{}, nil, ""); err == nil || !strings.Contains(err.Error(), "no readable") {
		t.Fatalf("empty input should fail, got %v", err)
	}
}
