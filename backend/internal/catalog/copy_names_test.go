package catalog

import (
	"strings"
	"testing"
)

func TestCopyNames(t *testing.T) {
	for _, c := range []struct{ name, slug, side, wantName, wantSlug string }{
		{"Ranch Boot", "ranch-boot", "", "Ranch Boot (copy)", "ranch-boot-copy"},
		{"Ranch Boot", "ranch-boot", "women", "Ranch Boot for women", "ranch-boot-women"},
		{"Ranch Boot for men", "ranch-boot-for-men", "women", "Ranch Boot for women", "ranch-boot-women"},
		{"Ranch Boot For Men", "ranch-boot", "women", "Ranch Boot for women", "ranch-boot-women"},
		{"Blush Boot for women", "blush-boot-women", "men", "Blush Boot for men", "blush-boot-men"},
	} {
		if n, s := copyNames(c.name, c.slug, c.side); n != c.wantName || s != c.wantSlug {
			t.Errorf("copyNames(%q, %q, %q) = %q, %q", c.name, c.slug, c.side, n, s)
		}
	}
	n, s := copyNames(strings.Repeat("é", 200), strings.Repeat("a", MaxSlugLen), "women")
	if len(n) > 200 || len(s) > MaxSlugLen || !ValidSlug(s) {
		t.Errorf("too long: name %d, address %d", len(n), len(s))
	}
}
