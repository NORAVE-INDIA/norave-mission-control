package catalog

import (
	"errors"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func TestCleanRail(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   RailInput
		bad  string // the field refused, or "" when it passes
	}{
		{"plain words", RailInput{Enabled: true, Eyebrow: " Trending ", Heading: "On the rail this week"}, ""},
		{"no eyebrow is fine", RailInput{Heading: "Picked by the house"}, ""},
		{"heading needed", RailInput{Eyebrow: "Trending", Heading: "   "}, "heading"},
		{"heading too long", RailInput{Heading: strings.Repeat("a", maxRailHeadingLen+1)}, "heading"},
		{"eyebrow too long", RailInput{Eyebrow: strings.Repeat("b", maxRailEyebrowLen+1), Heading: "Fine"}, "eyebrow"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := cleanRail(tc.in)
			if tc.bad == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if got.Eyebrow != strings.TrimSpace(tc.in.Eyebrow) || got.Enabled != tc.in.Enabled {
					t.Fatalf("cleaned: %+v", got)
				}
				return
			}
			var p *httpapi.Problem
			if !errors.As(err, &p) || p.Fields[tc.bad] == "" {
				t.Fatalf("want a message on %s, got %v", tc.bad, err)
			}
		})
	}
}
