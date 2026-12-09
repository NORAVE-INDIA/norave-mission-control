package orders

import (
	"slices"
	"testing"
)

func TestLocalProblems(t *testing.T) {
	cases := []struct {
		name                          string
		phone, line1, line2, landmark string
		want                          []string
	}{
		{"a full address", "+919812345670", "House 14, Green Avenue", "Model Town", "", nil},
		{"the number in line 2", "+919812345670", "Green Avenue Road", "Flat 3B", "", nil},
		{"the number only in the landmark", "+919812345670", "Near the old temple road", "", "Opposite gate 2", nil},
		{"no number anywhere", "+919812345670", "Village Rampur Kalan", "Post office Rampur", "", []string{probNoNumber}},
		{"very short", "+919812345670", "H 4", "", "", []string{probShort}},
		{"all the same digit", "+919999999999", "House 14, Green Avenue", "", "", []string{probPhone}},
		{"counting up", "+916789012345", "House 14, Green Avenue", "", "", []string{probPhone}},
		{"counting down", "+919876543210", "House 14, Green Avenue", "", "", []string{probPhone}},
		{"everything", "+917777777777", "Main", "", "", []string{probNoNumber, probShort, probPhone}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := localProblems(c.phone, c.line1, c.line2, c.landmark); !slices.Equal(got, c.want) {
				t.Fatalf("problems = %v, want %v", got, c.want)
			}
		})
	}
}

func TestMadeUpPhone(t *testing.T) {
	for d, want := range map[string]bool{
		"9999999999": true, "6789012345": true, "9876543210": true, "7890123456": true,
		"9812345670": false, "9876543211": false, "9999999998": false, "": false, "12345": false,
	} {
		if got := madeUpPhone(d); got != want {
			t.Errorf("madeUpPhone(%q) = %v, want %v", d, got, want)
		}
	}
}

// Every problem code kept has its words, so the order page never drops one silently.
func TestEveryProblemHasWords(t *testing.T) {
	for _, p := range []string{probNoCourier, probNoNumber, probShort, probPhone} {
		if problemWords[p] == "" {
			t.Errorf("no words for %s", p)
		}
	}
}
