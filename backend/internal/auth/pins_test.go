package auth

import (
	"errors"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func TestCheckPins(t *testing.T) {
	for _, c := range []struct {
		pins []string
		ok   bool
	}{
		{[]string{}, true},
		{[]string{"/expenses", "/invoices/seller", "/site#menu", "/"}, true},
		{[]string{"/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h"}, true},
		{[]string{"/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h", "/i"}, false},
		{[]string{"/expenses", "/expenses"}, false},
		{[]string{"expenses"}, false},
		{[]string{"https://evil.example"}, false},
		{[]string{"//evil.example"}, false},
		{[]string{"//evil"}, false},
		{[]string{"/Expenses"}, false},
		{[]string{"/<script>"}, false},
	} {
		err := checkPins(c.pins)
		var pr *httpapi.Problem
		if c.ok != (err == nil) || (err != nil && (!errors.As(err, &pr) || pr.Status != 400)) {
			t.Errorf("checkPins(%q) = %v, want ok %v", c.pins, err, c.ok)
		}
	}
}
