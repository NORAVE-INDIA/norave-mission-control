package catalog

import (
	"errors"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

const (
	lookA = "0193b6e0-0000-7000-8000-000000000001"
	lookB = "0193b6e0-0000-7000-8000-000000000002"
	belt  = "0193b6e0-0000-7000-8000-00000000000a"
)

func TestCleanLooks(t *testing.T) {
	t.Run("lower cases ids and keeps order", func(t *testing.T) {
		got, err := cleanLooks([]LookInput{{AssetID: strings.ToUpper(lookB), PieceProductIDs: []string{strings.ToUpper(belt)}}, {AssetID: lookA}})
		if err != nil {
			t.Fatal(err)
		}
		if got[0].AssetID != lookB || got[0].PieceProductIDs[0] != belt || got[1].AssetID != lookA || len(got[1].PieceProductIDs) != 0 {
			t.Fatalf("got %+v", got)
		}
	})
	cases := []struct {
		name string
		in   []LookInput
		code string
	}{
		{"a repeated picture", []LookInput{{AssetID: lookA}, {AssetID: lookA}}, "VALIDATION"},
		{"a bad id", []LookInput{{AssetID: "not-an-id"}}, "VALIDATION"},
		{"too many looks", make([]LookInput, MaxLooks+1), "TOO_MANY_LOOKS"},
		{"too many pieces", []LookInput{{AssetID: lookA, PieceProductIDs: make([]string, MaxLookPieces+1)}}, "TOO_MANY_PIECES"},
		{"a repeated piece", []LookInput{{AssetID: lookA, PieceProductIDs: []string{belt, belt}}}, "VALIDATION"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := cleanLooks(tc.in)
			var p *httpapi.Problem
			if !errors.As(err, &p) || p.Code != tc.code {
				t.Fatalf("got %v, want %s", err, tc.code)
			}
		})
	}
}

func TestSameLooks(t *testing.T) {
	a := []LookInput{{AssetID: lookA, PieceProductIDs: []string{belt}}}
	if !sameLooks(a, []LookInput{{AssetID: lookA, PieceProductIDs: []string{belt}}}) {
		t.Fatal("equal looks must compare equal")
	}
	if sameLooks(a, []LookInput{{AssetID: lookA}}) {
		t.Fatal("a look with other pieces is a change")
	}
}

func TestLookSnapshotRoundTrip(t *testing.T) {
	looks := []Look{
		{AssetID: lookA, AltText: "Model in a tan hat", Pieces: []NameRef{{ID: belt, Name: "Western Belt"}}},
		{AssetID: lookB, AltText: "Model walking"},
	}
	m := map[string]any{}
	lookSnapshotFields(m, looks)
	if m["look_pieces"] != "Look 1: Western Belt" {
		t.Fatalf("pieces in words: %q", m["look_pieces"])
	}
	if ids, _ := m["look_asset_ids"].([]string); len(ids) != 2 || ids[1] != lookB {
		t.Fatalf("picture ids: %v", m["look_asset_ids"])
	}
	// A stored snapshot comes back through JSON as plain maps; snapLooks must read that shape too.
	raw := toMap(m)
	got, ok := snapLooks(raw)
	if !ok || len(got) != 2 || got[0].PieceProductIDs[0] != belt || got[1].AssetID != lookB {
		t.Fatalf("snapLooks: %v %+v", ok, got)
	}
}

func TestLookbookReadiness(t *testing.T) {
	p := &Product{Description: "x", SEODescription: "x", Lookbook: Lookbook{Enabled: true, Looks: []Look{{AssetID: lookA}}}}
	if !hasCode(Readiness(p), "LOOKBOOK_TOO_FEW") {
		t.Fatal("one look with the switch on must block publishing")
	}
	p.Lookbook.Looks = append(p.Lookbook.Looks, Look{AssetID: lookB})
	if hasCode(Readiness(p), "LOOKBOOK_TOO_FEW") {
		t.Fatal("two looks are enough")
	}
	p.Lookbook = Lookbook{Enabled: false}
	if hasCode(Readiness(p), "LOOKBOOK_TOO_FEW") {
		t.Fatal("the switch off never blocks")
	}
}

func hasCode(items []ReadinessItem, code string) bool {
	for _, it := range items {
		if it.Code == code {
			return true
		}
	}
	return false
}
