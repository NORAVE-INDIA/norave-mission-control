package catalog

import (
	"strings"
	"testing"
	"time"
)

func TestMakeSlug(t *testing.T) {
	long := strings.Repeat("abcdefghi ", 30) // 300 characters
	tests := []struct{ name, in, want string }{
		{"plain", "Classic felt hat", "classic-felt-hat"},
		{"accents", "Café Crème Brûlée Ñandú", "cafe-creme-brulee-nandu"},
		{"german and symbols", "Straße & Größe!!", "strasse-grosse"},
		{"extra spaces and hyphens", "  Wide   --  brim  ", "wide-brim"},
		{"digits", "Belt 32 mm", "belt-32-mm"},
		{"nothing usable", "!!! ???", "item"},
		{"other scripts", "टोपी", "item"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MakeSlug(tt.in); got != tt.want {
				t.Errorf("MakeSlug(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
	got := MakeSlug(long)
	if len(got) > MaxSlugLen || !ValidSlug(got) {
		t.Errorf("long slug is %d characters or invalid: %q", len(got), got)
	}
}

func TestSlugSuffix(t *testing.T) {
	if got := withSuffix("hat", 1); got != "hat" {
		t.Errorf("first try = %q", got)
	}
	if got := withSuffix("hat", 3); got != "hat-3" {
		t.Errorf("third try = %q", got)
	}
	base := strings.Repeat("a", MaxSlugLen)
	if got := withSuffix(base, 12); len(got) != MaxSlugLen || !strings.HasSuffix(got, "-12") || !ValidSlug(got) {
		t.Errorf("suffix on a full length slug = %q (%d)", got, len(got))
	}
}

func TestValidSlug(t *testing.T) {
	for _, s := range []string{"hat", "classic-felt-hat", "a1-b2"} {
		if !ValidSlug(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	for _, s := range []string{"", "Hat", "-hat", "hat-", "a--b", "a b", "ha_t", strings.Repeat("a", 121)} {
		if ValidSlug(s) {
			t.Errorf("%q should be invalid", s)
		}
	}
}

func TestSuggestSKU(t *testing.T) {
	tests := []struct {
		name, prefix, size, colour, want string
		ok                               bool
	}{
		{"size and colour", "NRV-HAT", "M", "Tan", "NRV-HAT-M-TAN", true},
		{"size only", "NRV-BELT", "32", "", "NRV-BELT-32", true},
		{"colour only", "NRV-WAL", "", "Black", "NRV-WAL-BLACK", true},
		{"neither", "NRV-WAL", "", "", "NRV-WAL", true},
		{"symbols collapse", "nrv hat", "XL / Tall", "Dark  Brown", "NRV-HAT-XL-TALL-DARK-BROWN", true},
		{"colour cut first", "NRV-CHELSEA-BOOT", "UK 10", "Burgundy Brown Leather Premium", "NRV-CHELSEA-BOOT-UK-10-BURGUNDY-BROWN-LE", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := SuggestSKU(tt.prefix, tt.size, tt.colour)
			if ok != tt.ok || got != tt.want {
				t.Errorf("SuggestSKU = %q, %v; want %q, %v", got, ok, tt.want, tt.ok)
			}
			if ok && len(got) > MaxSKULen {
				t.Errorf("%q is longer than %d", got, MaxSKULen)
			}
		})
	}
	// With the size and colour cut as far as allowed and the prefix still too long, the person types one.
	if got, ok := SuggestSKU(strings.Repeat("A", 40), "M", "Tan"); ok {
		t.Errorf("a 40 character prefix cannot fit a size and colour, got %q", got)
	}
	// Exactly 40 characters is fine.
	if got, ok := SuggestSKU(strings.Repeat("A", 20), "SIZE1234567", "COLOUR12345678"); !ok || len(got) != 40 {
		t.Errorf("40 characters should pass, got %q (%d), %v", got, len(got), ok)
	}
}

func TestParseASIN(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"B0ABCDE123", "B0ABCDE123", true},
		{"b0abcde123", "B0ABCDE123", true},
		{"  B0ABCDE123  ", "B0ABCDE123", true},
		{"https://www.amazon.in/dp/B0ABCDE123", "B0ABCDE123", true},
		{"https://www.amazon.in/dp/b0abcde123?ref=sr_1_2&th=1", "B0ABCDE123", true},
		{"amazon.in/dp/B0ABCDE123", "B0ABCDE123", true},
		{"https://www.amazon.in/Classic-Felt-Hat/dp/B0ABCDE123/ref=sr_1_1", "B0ABCDE123", true},
		{"https://www.amazon.in/gp/product/B0ABCDE123", "B0ABCDE123", true},
		{"B0ABCDE1", "", false},
		{"B0ABCDE12345", "", false},
		{"B0ABCDE12!", "", false},
		{"https://www.amazon.com/dp/B0ABCDE123", "", false},
		{"https://example.com/dp/B0ABCDE123", "", false},
		{"https://www.amazon.in/s?k=hat", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		got, ok := ParseASIN(tt.in)
		if ok != tt.ok || got != tt.want {
			t.Errorf("ParseASIN(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestHSNAndGST(t *testing.T) {
	for _, s := range []string{"6506", "650610", "65061000"} {
		if !ValidHSN(s) {
			t.Errorf("HSN %q should be valid", s)
		}
	}
	for _, s := range []string{"", "650", "65061", "6506100", "650610000", "65a6", "6506 "} {
		if ValidHSN(s) {
			t.Errorf("HSN %q should be invalid", s)
		}
	}
	for _, p := range []int{0, 3, 5, 12, 18, 28} {
		if bp, ok := GSTRateBP(p); !ok || bp != p*100 {
			t.Errorf("rate %d = %d, %v", p, bp, ok)
		}
	}
	for _, p := range []int{1, 2, 4, 6, 10, 15, 20, -5, 100} {
		if _, ok := GSTRateBP(p); ok {
			t.Errorf("rate %d should be refused", p)
		}
	}
}

func TestCheckGSTBand(t *testing.T) {
	five, eighteen, limit, zero := 5, 18, int64(250000), int64(0)
	tests := []struct {
		name       string
		rate, over *int
		limit      *int64
		bad        []string
	}{
		{"no band", &five, nil, nil, nil},
		{"full band", &five, &eighteen, &limit, nil},
		{"rate only", nil, nil, nil, nil},
		{"over without limit", &five, &eighteen, nil, []string{"gst_over_rate_percent", "gst_band_limit_paise"}},
		{"limit without over", &five, nil, &limit, []string{"gst_over_rate_percent", "gst_band_limit_paise"}},
		{"band without base rate", nil, &eighteen, &limit, []string{"gst_rate_percent"}},
		{"zero limit", &five, &eighteen, &zero, []string{"gst_band_limit_paise"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CheckGSTBand(tt.rate, tt.over, tt.limit)
			if len(got) != len(tt.bad) {
				t.Fatalf("problems = %v, want fields %v", got, tt.bad)
			}
			for _, f := range tt.bad {
				if got[f] == "" {
					t.Errorf("no problem on %s: %v", f, got)
				}
			}
		})
	}
}

func TestPhoneEmailMonthMaker(t *testing.T) {
	for _, s := range []string{"+91 98765 43210", "9876543210", "01612345678", "+911234567"} {
		if _, ok := NormalizePhone(s); !ok {
			t.Errorf("phone %q should pass", s)
		}
	}
	for _, s := range []string{"98765abc10", "1234567", "+1234567890123456", "98-76-54-32-10", "++919876543210", "98765 43210+"} {
		if _, ok := NormalizePhone(s); ok {
			t.Errorf("phone %q should fail", s)
		}
	}
	for _, s := range []string{"care@norave.in", "a.b+c@mail.example.com"} {
		if !ValidEmail(s) {
			t.Errorf("email %q should pass", s)
		}
	}
	for _, s := range []string{"", "care", "care@", "@norave.in", "care@norave", "Care <care@norave.in>", "a b@norave.in"} {
		if ValidEmail(s) {
			t.Errorf("email %q should fail", s)
		}
	}

	now := time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)
	for _, s := range []string{"2000-01", "2026-03", "2026-11", "2026-12"} {
		if _, ok := ParseMadeMonth(s, now); !ok {
			t.Errorf("month %q should pass", s)
		}
	}
	for _, s := range []string{"1999-12", "2027-01", "2026-13", "2026-3", "march", ""} {
		if _, ok := ParseMadeMonth(s, now); ok {
			t.Errorf("month %q should fail", s)
		}
	}
	pairs := []struct {
		maker, made string
		ok          bool
	}{
		{"importer", "import", true}, {"manufacturer", "manufacture", true}, {"packer", "manufacture", true},
		{"importer", "manufacture", false}, {"manufacturer", "import", false}, {"packer", "import", false},
		{"", "import", true}, {"importer", "", true}, {"", "", true},
	}
	for _, p := range pairs {
		if got := MakerMatchesDate(p.maker, p.made); got != p.ok {
			t.Errorf("MakerMatchesDate(%q, %q) = %v", p.maker, p.made, got)
		}
	}
}

func TestCleanText(t *testing.T) {
	if got, ok := CleanText("  hello  ", false); !ok || got != "hello" {
		t.Errorf("trim: %q %v", got, ok)
	}
	if _, ok := CleanText("a\x00b", false); ok {
		t.Error("NUL must be refused")
	}
	if _, ok := CleanText("a\nb", false); ok {
		t.Error("a line break must be refused in a single line field")
	}
	if got, ok := CleanText("a\nb\tc", true); !ok || got != "a\nb\tc" {
		t.Errorf("multiline: %q %v", got, ok)
	}
	if _, ok := CleanText("a\x07b", true); ok {
		t.Error("a bell must be refused even in a multiline field")
	}
}
