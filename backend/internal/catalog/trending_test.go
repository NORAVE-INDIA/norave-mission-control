package catalog

import (
	"context"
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

func TestCleanRailStyleAndPictures(t *testing.T) {
	if _, err := cleanRail(RailInput{Heading: "Fine", Style: "clothing"}); err != nil {
		t.Fatalf("clothing refused: %v", err)
	}
	if got, err := cleanRail(RailInput{Heading: "Fine"}); err != nil || got.Style != "" {
		t.Fatalf("no style must keep the saved one: %+v %v", got, err)
	}
	var p *httpapi.Problem
	if _, err := cleanRail(RailInput{Heading: "Fine", Style: "ladder"}); !errors.As(err, &p) || p.Fields["style"] == "" {
		t.Fatalf("unknown style: %v", err)
	}
	id := "01a1d2b9-012e-7a06-91e1-2592a0c627df"
	for _, tc := range []struct {
		name string
		in   RailPicturesInput
		bad  string
	}{
		{"nothing is a strap with no pictures", RailPicturesInput{}, ""},
		{"front and hanger", RailPicturesInput{Hang: "hanger", Front: strings.ToUpper(id)}, ""},
		{"back needs a front", RailPicturesInput{Back: id}, "front"},
		{"side needs a front", RailPicturesInput{Side: id}, "front"},
		{"not an id", RailPicturesInput{Front: "photo.png"}, "front"},
		{"unknown hang", RailPicturesInput{Hang: "nail"}, "hang"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := cleanRailPictures(tc.in)
			if tc.bad == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if got.Hang == "" || got.Front != strings.ToLower(tc.in.Front) {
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

func TestStarManyChecksTheCount(t *testing.T) {
	many := make([]string, MaxTrending+1)
	for _, tc := range []struct {
		name string
		ids  []string
	}{{"none", nil}, {"more than the rail holds", many}} {
		t.Run(tc.name, func(t *testing.T) {
			// Refused before any database work, so an empty service is enough.
			err := (&Service{}).StarMany(context.Background(), Actor{}, SideMen, tc.ids)
			var p *httpapi.Problem
			if !errors.As(err, &p) || p.Fields["ids"] == "" {
				t.Fatalf("want a message on ids, got %v", err)
			}
		})
	}
}
