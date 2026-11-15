package catalog

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
)

const (
	pinA = "01a1d2b9-012e-7a06-91e1-2592a0c627df"
	pinB = "01a1d2b9-012e-7a06-91e1-2592a0c627e0"
)

func TestLookReason(t *testing.T) {
	for _, tc := range []struct {
		name     string
		photo    bool
		pieces   int
		live     int
		visible  bool
		can      bool
		contains string
	}{
		{"ready", true, 2, 2, false, true, ""},
		{"no photo", false, 2, 2, false, false, "photo"},
		{"no pieces", true, 0, 0, false, false, "Tag at least one"},
		{"shown but nothing live", true, 1, 0, true, true, "do not see"},
		{"hidden and nothing live can still be switched on", true, 1, 0, false, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			can, reason := lookReason(tc.photo, tc.pieces, tc.live, tc.visible)
			if can != tc.can || !strings.Contains(reason, tc.contains) || (tc.contains == "" && reason != "") {
				t.Fatalf("got %v %q", can, reason)
			}
		})
	}
}

func TestCleanLookTitle(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
		bad            bool
	}{
		{"trims", "  Summer ride ", "Summer ride", false},
		{"empty is fine", "   ", "", false},
		{"eighty is fine", strings.Repeat("é", 80), strings.Repeat("é", 80), false},
		{"eighty one is not", strings.Repeat("a", 81), "", true},
		{"one line", "two\nlines", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := cleanLookTitle(tc.in)
			var p *httpapi.Problem
			if tc.bad {
				if !errors.As(err, &p) || p.Fields["title"] == "" {
					t.Fatalf("want a message on title, got %v", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q %v", got, err)
			}
		})
	}
}

func TestCleanPins(t *testing.T) {
	var nine []PinInput
	for i := range 9 {
		nine = append(nine, PinInput{ProductID: "01a1d2b9-012e-7a06-91e1-2592a0c627" + string(rune('a'+i)) + "0", X: 0.5, Y: 0.5})
	}
	for _, tc := range []struct {
		name string
		in   []PinInput
		code string // the problem code, "" when it passes
	}{
		{"none", nil, ""},
		{"two pins", []PinInput{{pinA, 0.5, 0.4}, {pinB, 0.85, 0.2}}, ""},
		{"edges are on the photo", []PinInput{{pinA, 0, 1}}, ""},
		{"nine is too many", nine, "TOO_MANY_PINS"},
		{"left of the photo", []PinInput{{pinA, -0.01, 0.5}}, "VALIDATION"},
		{"below the photo", []PinInput{{pinA, 0.5, 1.0001}}, "VALIDATION"},
		{"same product twice", []PinInput{{pinA, 0.1, 0.1}, {pinA, 0.2, 0.2}}, "VALIDATION"},
		{"same product in other case", []PinInput{{pinA, 0.1, 0.1}, {strings.ToUpper(pinA), 0.2, 0.2}}, "VALIDATION"},
		{"not an id", []PinInput{{"hat", 0.5, 0.5}}, "VALIDATION"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := cleanPins(tc.in)
			if tc.code == "" {
				if err != nil || len(got) != len(tc.in) {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			var p *httpapi.Problem
			if !errors.As(err, &p) || p.Code != tc.code {
				t.Fatalf("want %s, got %v", tc.code, err)
			}
		})
	}
}

func TestCleanPinsRoundsToFourDecimals(t *testing.T) {
	got, err := cleanPins([]PinInput{{pinA, 0.123456, 0.987654}})
	if err != nil || got[0].X != 0.1235 || got[0].Y != 0.9877 {
		t.Fatalf("got %+v %v", got, err)
	}
}

// The store caches the runway under the looks tag and every product page under its own tags, so every looks
// notice must carry them (and the products list, like a product change does).
func TestLooksTagsReachTheStore(t *testing.T) {
	tags := outbox.LooksTags(map[string]string{pinA: "felt-hat", pinB: "leather-belt"})
	for _, want := range []string{"looks", "products", "product:" + pinA, "product:felt-hat", "product:" + pinB, "product:leather-belt"} {
		if !slices.Contains(tags, want) {
			t.Errorf("missing tag %q in %v", want, tags)
		}
	}
	if only := outbox.LooksTags(nil); !slices.Contains(only, "looks") || len(only) != 2 {
		t.Errorf("an order change still clears the runway: %v", only)
	}
}
