package audit

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseListQuery(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	tests := []struct {
		name    string
		query   string
		wantErr string // field name expected in the error, "" for none
		check   func(t *testing.T, q listQuery)
	}{
		{"defaults", "", "", func(t *testing.T, q listQuery) {
			if q.Page != 1 || q.Size != 20 {
				t.Fatalf("defaults wrong: %+v", q)
			}
		}},
		{"page and size", "page=3&size=50", "", func(t *testing.T, q listQuery) {
			if q.Page != 3 || q.Size != 50 {
				t.Fatalf("%+v", q)
			}
		}},
		{"size not allowed", "size=37", "size", nil},
		{"size 100 allowed", "size=100", "", nil},
		{"page zero", "page=0", "page", nil},
		{"page text", "page=abc", "page", nil},
		{"dates are India time", "from=2026-11-12&to=2026-11-12", "", func(t *testing.T, q listQuery) {
			if want := time.Date(2026, 11, 12, 0, 0, 0, 0, ist); !q.From.Equal(want) {
				t.Fatalf("from = %v, want %v", q.From, want)
			}
			if want := time.Date(2026, 11, 13, 0, 0, 0, 0, ist); !q.To.Equal(want) {
				t.Fatalf("to must be the start of the next day: %v, want %v", q.To, want)
			}
		}},
		{"bad from", "from=12-11-2026", "from", nil},
		{"bad to", "to=tomorrow", "to", nil},
		{"to before from", "from=2026-11-12&to=2026-11-10", "to", nil},
		{"actor uuid", "actor=0190c1a2-0000-7000-8000-000000000001", "", func(t *testing.T, q listQuery) {
			if q.ActorID == nil || q.ActorLabel != nil {
				t.Fatalf("a uuid filters by id: %+v", q)
			}
		}},
		{"actor name with wildcards is escaped", "actor=50%25_off", "", func(t *testing.T, q listQuery) {
			if q.ActorLabel == nil || *q.ActorLabel != `50\%\_off` {
				t.Fatalf("label = %v", q.ActorLabel)
			}
		}},
		{"action and entity", "action=auth.signed_in&entity=session", "", func(t *testing.T, q listQuery) {
			if q.Action == nil || *q.Action != "auth.signed_in" || q.Entity == nil || *q.Entity != "session" {
				t.Fatalf("%+v", q)
			}
		}},
		{"too long action", "action=" + string(make([]byte, 0)) + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "action", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/v1/audit?"+tt.query, nil)
			q, fields := parseListQuery(r)
			if tt.wantErr != "" {
				if fields[tt.wantErr] == "" {
					t.Fatalf("want an error on %q, got %v", tt.wantErr, fields)
				}
				return
			}
			if len(fields) != 0 {
				t.Fatalf("unexpected errors %v", fields)
			}
			if tt.check != nil {
				tt.check(t, q)
			}
		})
	}
}
