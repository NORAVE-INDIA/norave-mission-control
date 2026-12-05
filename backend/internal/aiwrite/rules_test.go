package aiwrite

import (
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	good := "Ranch Felt Cowboy Hat, wool felt"
	tests := []struct {
		name, title, desc, want string
	}{
		{"fine", good, "A wide brim felt hat with a pinched crown, shaped by hand for NORAVÉ.", ""},
		{"title too long", strings.Repeat("a", 52), "fine words", "may have 51"},
		{"empty description", good, " ", "description is empty"},
		{"long dash", good, "Felt — shaped by hand.", "long dash"},
		{"double dash", good, "Felt -- shaped by hand.", "double dash"},
		{"plain brand", "NORAVE hat", "fine", "without the accent"},
		{"place", good, "Made in Punjab by hand.", "names a place"},
		{"web", good, "See norave.in for more.", "web address"},
		{"email", good, "Write to care@norave.in today.", "email"},
		{"handle", good, "Follow @norave.india for drops.", "@ handle"},
		{"phone", good, "Call 98765 43210 now.", "phone number"},
		{"boast", "The best felt hat", "fine", "best"},
		{"number one", "The #1 felt hat", "fine", "best"},
		{"price", good, "Yours for ₹1,499.", "price"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Join(Check(tt.title, tt.desc, 51), " | ")
			if tt.want == "" && got != "" {
				t.Fatalf("refused a good draft: %s", got)
			}
			if !strings.Contains(got, tt.want) {
				t.Errorf("got %q, want it to say %q", got, tt.want)
			}
		})
	}
}

func TestCheckWords(t *testing.T) {
	if p := CheckWords("Refunds follow the policy at norave.in/pages/refunds."); len(p) != 0 {
		t.Fatalf("a store address is fine: %v", p)
	}
	for text, want := range map[string]string{
		"Made by NORAVE.":           "accent",
		"Made in Punjab.":           "place",
		"Quiet \u2014 and certain.": "long dash",
		"The best belts.":           "best",
		"Write to x@y.com.":         "email",
		"Write to care@norave.in.":  "email",
		"We are NORAVE.INDIA":       "accent",
		"See norave.in/--":          "long dash",
	} {
		if p := CheckWords(text); len(p) == 0 || !strings.Contains(strings.Join(p, " "), want) {
			t.Errorf("%q: %v, want a problem about %s", text, p, want)
		}
	}
	// An email's domain is not the brand written plain.
	if p := strings.Join(CheckWords("Write to hello@norave.in."), " "); strings.Contains(p, "accent") || !strings.Contains(p, "email") {
		t.Errorf("an email address: %s", p)
	}
}
