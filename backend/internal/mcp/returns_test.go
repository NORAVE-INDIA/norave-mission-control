package mcp

import (
	"errors"
	"strings"
	"testing"
)

// The return tools (5b6) send only a request they can name, a pickup booked by hand with its courier and tracking,
// and a check the screen would accept: fine needs nothing more, not fine needs why, and something else needs words.
func TestReturnToolArgs(t *testing.T) {
	const id = "0193c2a4-1111-7000-8000-000000000001"
	const line = "0193c2a4-2222-7000-8000-000000000002"
	for name, c := range map[string]struct {
		args map[string]any
		ok   bool
	}{
		"shiprocket":           {map[string]any{"id": id, "number": "r-1001", "how": "shiprocket"}, true},
		"again":                {map[string]any{"id": id, "number": "R-1001", "how": "again"}, true},
		"by hand":              {map[string]any{"id": id, "number": "R-1001", "how": "by_hand", "courier": "Delhivery", "tracking": "DL 1234 56", "pickup_on": "2026-12-14"}, true},
		"by hand, no tracking": {map[string]any{"id": id, "number": "R-1001", "how": "by_hand", "courier": "Delhivery"}, false},
		"by hand, odd day":     {map[string]any{"id": id, "number": "R-1001", "how": "by_hand", "courier": "Delhivery", "tracking": "DL123", "pickup_on": "14 Dec"}, false},
		"another way":          {map[string]any{"id": id, "number": "R-1001", "how": "courier"}, false},
		"no number":            {map[string]any{"id": id, "how": "shiprocket"}, false},
		"not an order's id":    {map[string]any{"id": "NRV-1001", "number": "R-1001", "how": "shiprocket"}, false},
	} {
		_, number, _, hand, err := bookReturnArgs(c.args)
		if (err == nil) != c.ok {
			t.Errorf("pickup %s: err %v", name, err)
		}
		if pe := plainError(""); err != nil && !errors.As(err, &pe) {
			t.Errorf("pickup %s: %T is not in words an app passes on", name, err)
		}
		if err == nil && number != "R-1001" {
			t.Errorf("pickup %s: number %q", name, number)
		}
		if strings.Contains(hand.Tracking, " ") {
			t.Errorf("pickup %s: the preview would show tracking %q, not as it is saved", name, hand.Tracking)
		}
	}
	for name, c := range map[string]struct {
		args map[string]any
		ok   bool
	}{
		"fine":                     {map[string]any{"id": id, "number": "R-1001", "line": line, "outcome": "fine", "quantity": float64(1)}, true},
		"fine drops why":           {map[string]any{"id": id, "number": "R-1001", "line": line, "outcome": "fine", "quantity": float64(2), "why": "worn", "note": "x"}, true},
		"not fine with why":        {map[string]any{"id": id, "number": "R-1001", "line": line, "outcome": "not_fine", "quantity": float64(1), "why": "tags_off"}, true},
		"not fine without why":     {map[string]any{"id": id, "number": "R-1001", "line": line, "outcome": "not_fine", "quantity": float64(1)}, false},
		"something else, no words": {map[string]any{"id": id, "number": "R-1001", "line": line, "outcome": "not_fine", "quantity": float64(1), "why": "other"}, false},
		"a long note":              {map[string]any{"id": id, "number": "R-1001", "line": line, "outcome": "not_fine", "quantity": float64(1), "why": "damaged", "note": strings.Repeat("a", 301)}, false},
		"none":                     {map[string]any{"id": id, "number": "R-1001", "line": line, "outcome": "fine", "quantity": float64(0)}, false},
		"too many":                 {map[string]any{"id": id, "number": "R-1001", "line": line, "outcome": "fine", "quantity": float64(11)}, false},
		"no line":                  {map[string]any{"id": id, "number": "R-1001", "outcome": "fine", "quantity": float64(1)}, false},
		"another outcome":          {map[string]any{"id": id, "number": "R-1001", "line": line, "outcome": "refund", "quantity": float64(1)}, false},
	} {
		_, _, in, err := checkReturnArgs(c.args)
		if (err == nil) != c.ok {
			t.Errorf("check %s: err %v", name, err)
		}
		if err == nil && in.Outcome == "fine" && (in.Why != "" || in.Note != "") {
			t.Errorf("check %s: a fine piece kept why %q and note %q", name, in.Why, in.Note)
		}
	}
}
