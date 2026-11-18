package media

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFittedName(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Confident Sikh Gentleman on Yellow Stool.png", "Confident Sikh Gentleman on Yellow Stool on the look frame.png"},
		{"boot on the look frame.png", "boot on the look frame.png"},
		{"hat", "hat on the look frame.png"},
	} {
		if got := fittedName(tc.in); got != tc.want {
			t.Errorf("fittedName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	long := fittedName(strings.Repeat("é", 300) + ".png")
	if n := utf8.RuneCountInString(long); n > 255 || !strings.HasSuffix(long, " on the look frame.png") {
		t.Fatalf("long name is %d characters: %q", n, long[len(long)-30:])
	}
}
