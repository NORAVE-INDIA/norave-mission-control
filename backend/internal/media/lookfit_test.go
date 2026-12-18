package media

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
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

func TestLookSize(t *testing.T) {
	vs := []VariantInfo{
		{Ratio: process.RatioOrig, Width: 2400, Height: 1600, Key: "big"},
		{Ratio: process.RatioOrig, Width: 400, Height: 266, Key: "tiny"},
		{Ratio: "1:1", Width: 800, Height: 800, Key: "square"},
		{Ratio: process.RatioOrig, Width: 1200, Height: 800, Key: "mid"},
	}
	if v, ok := lookSize(vs); !ok || v.Key != "mid" {
		t.Errorf("the smallest whole picture big enough is read: %+v", v)
	}
	if v, _ := lookSize(vs[1:3]); v.Key != "tiny" {
		t.Errorf("with none big enough, the largest whole picture is read: %+v", v)
	}
	if _, ok := lookSize(vs[2:3]); ok {
		t.Error("a crop alone is never the picture described")
	}
}
