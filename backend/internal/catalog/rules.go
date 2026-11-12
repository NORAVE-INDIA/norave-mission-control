// Package catalog is catalog editing: products, variants, options, images,
// prices, stock, collections and sub brands. S5a stops at drafts: nothing here
// publishes, and nothing here edits the live columns the store reads (except the
// very first regular price of a variant, see prices.go).
//
// Where to change what:
//   - field limits and formats: rules.go (small functions, one per rule)
//   - which product fields exist and can be patched: patch.go (one list)
//   - price rules: price_rules.go. Stock rules: stock_rules.go.
//   - what blocks publishing: readiness.go (one list)
package catalog

import (
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits.
const (
	MaxSlugLen        = 120
	MaxSKULen         = 40
	MaxImages         = 10
	MaxVariants       = 60
	MaxOptionValues   = 12
	MaxPriceInPaise   = 100_000_000 // Rs 10,00,000
	maxDescription    = 5000
	maxCollectionSize = 500
)

var (
	slugPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	skuPattern   = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{1,39}$`)
	prefixRegexp = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{1,19}$`)
	hsnPattern   = regexp.MustCompile(`^[0-9]{4}([0-9]{2}([0-9]{2})?)?$`)
	asinPattern  = regexp.MustCompile(`^[A-Z0-9]{10}$`)
	asinInPath   = regexp.MustCompile(`/(?:dp|gp/product)/([A-Za-z0-9]{10})(?:[/?#]|$)`)
	nonAlnum     = regexp.MustCompile(`[^a-z0-9]+`)
	nonSKUChar   = regexp.MustCompile(`[^A-Z0-9]+`)
)

// gstRates are the rates a product may carry, in percent.
var gstRates = []int{0, 3, 5, 12, 18, 28}

// foldTable turns the accented letters people type into plain ones for web addresses.
var foldTable = map[rune]string{
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'ä': "a", 'å': "a", 'ā': "a", 'æ': "ae",
	'ç': "c", 'č': "c", 'ď': "d", 'đ': "d", 'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ě': "e",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ī': "i", 'ł': "l", 'ñ': "n", 'ń': "n", 'ň': "n",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ö': "o", 'ø': "o", 'ō': "o", 'œ': "oe",
	'ř': "r", 'š': "s", 'ś': "s", 'ß': "ss", 'ť': "t", 'ù': "u", 'ú': "u", 'û': "u", 'ü': "u", 'ū': "u", 'ů': "u",
	'ý': "y", 'ÿ': "y", 'ž': "z", 'ź': "z", 'ż': "z",
}

// MakeSlug turns a name into a web address: ASCII, lower case, hyphens, at most 120 characters.
func MakeSlug(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if f, ok := foldTable[r]; ok {
			b.WriteString(f)
		} else if r < unicode.MaxASCII {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(nonAlnum.ReplaceAllString(b.String(), "-"), "-")
	if len(slug) > MaxSlugLen {
		slug = strings.Trim(slug[:MaxSlugLen], "-")
	}
	if slug == "" {
		return "item"
	}
	return slug
}

// ValidSlug reports whether s is a web address the database accepts.
func ValidSlug(s string) bool { return len(s) <= MaxSlugLen && slugPattern.MatchString(s) }

// withSuffix puts -2, -3 and so on after base, shortening base so the whole stays within the limit.
func withSuffix(base string, n int) string {
	if n <= 1 {
		return base
	}
	suffix := "-" + strconv.Itoa(n)
	if len(base)+len(suffix) > MaxSlugLen {
		base = strings.Trim(base[:MaxSlugLen-len(suffix)], "-")
	}
	return base + suffix
}

// cleanSKUPart upper cases s and turns every run of other characters into one hyphen.
func cleanSKUPart(s string) string {
	return strings.Trim(nonSKUChar.ReplaceAllString(strings.ToUpper(s), "-"), "-")
}

// SuggestSKU makes <prefix>-<SIZE>-<COLOUR>. When it is longer than 40 characters the colour part is cut
// first (down to 3 characters), then the size part (down to 2). It returns false when it is still too long,
// and the person then types the SKU.
func SuggestSKU(prefix, size, colour string) (string, bool) {
	parts := []string{cleanSKUPart(prefix), cleanSKUPart(size), cleanSKUPart(colour)}
	join := func() string {
		out := make([]string, 0, 3)
		for _, p := range parts {
			if p != "" {
				out = append(out, p)
			}
		}
		return strings.Join(out, "-")
	}
	for _, cut := range []struct{ idx, min int }{{2, 3}, {1, 2}} {
		if over := len(join()) - MaxSKULen; over > 0 {
			keep := max(len(parts[cut.idx])-over, cut.min)
			if keep < len(parts[cut.idx]) {
				parts[cut.idx] = strings.Trim(parts[cut.idx][:keep], "-")
			}
		}
	}
	sku := join()
	if len(sku) > MaxSKULen || !skuPattern.MatchString(sku) {
		return "", false
	}
	return sku, true
}

// ValidSKU reports whether s is a SKU the database accepts.
func ValidSKU(s string) bool { return skuPattern.MatchString(s) }

// ValidSKUPrefix reports whether s is an acceptable SKU prefix.
func ValidSKUPrefix(s string) bool { return prefixRegexp.MatchString(s) }

// ParseASIN accepts a 10 character ASIN in any case, or an amazon.in product link, and returns the ASIN.
func ParseASIN(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if asinPattern.MatchString(strings.ToUpper(raw)) && !strings.ContainsAny(raw, "/.:") {
		return strings.ToUpper(raw), true
	}
	link := raw
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	u, err := url.Parse(link)
	if err != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host != "amazon.in" && host != "www.amazon.in" {
		return "", false
	}
	m := asinInPath.FindStringSubmatch(u.Path + "/")
	if m == nil {
		return "", false
	}
	return strings.ToUpper(m[1]), true
}

// AmazonURL is the store page of an ASIN.
func AmazonURL(asin string) string { return "https://www.amazon.in/dp/" + asin }

// ValidHSN reports whether s is a 4, 6 or 8 digit HSN code.
func ValidHSN(s string) bool { return hsnPattern.MatchString(s) }

// GSTRateBP converts a percent from the list of allowed rates to basis points.
func GSTRateBP(percent int) (int, bool) {
	for _, r := range gstRates {
		if r == percent {
			return r * 100, true
		}
	}
	return 0, false
}

// CheckGSTBand checks the two band fields: both or neither, and the higher rate needs a base rate.
// It returns the problem per field name, or nil.
func CheckGSTBand(rate, over *int, limit *int64) map[string]string {
	switch {
	case (over == nil) != (limit == nil):
		return map[string]string{"gst_over_rate_percent": "Set the higher rate and the price limit together.", "gst_band_limit_paise": "Set the higher rate and the price limit together."}
	case over != nil && rate == nil:
		return map[string]string{"gst_rate_percent": "Choose the rate up to the limit first."}
	case limit != nil && *limit < 1:
		return map[string]string{"gst_band_limit_paise": "The limit must be above zero."}
	}
	return nil
}

// NormalizePhone accepts digits and spaces with an optional leading plus, 8 to 15 digits.
func NormalizePhone(raw string) (string, bool) {
	p := strings.TrimSpace(raw)
	digits := 0
	for i, r := range p {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == ' ':
		case r == '+' && i == 0:
		default:
			return "", false
		}
	}
	if digits < 8 || digits > 15 || len(p) > 20 {
		return "", false
	}
	return p, true
}

// ValidEmail accepts a plain address of at most 254 characters.
func ValidEmail(s string) bool {
	if len(s) > 254 {
		return false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || a.Name != "" {
		return false
	}
	_, domain, _ := strings.Cut(s, "@")
	return strings.Contains(domain, ".") && !strings.HasSuffix(domain, ".")
}

// ParseMadeMonth reads "2026-03". The month may not be later than next month or before January 2000.
func ParseMadeMonth(s string, now time.Time) (time.Time, bool) {
	t, err := time.Parse("2006-01", s)
	if err != nil || t.Year() < 2000 {
		return time.Time{}, false
	}
	nextMonth := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	return t, !t.After(nextMonth)
}

// MakerMatchesDate reports whether the kinds fit: an importer pairs with import, a manufacturer or packer with manufacture.
// It is only checked when both are set.
func MakerMatchesDate(makerKind, madeKind string) bool {
	if makerKind == "" || madeKind == "" {
		return true
	}
	return (makerKind == "importer") == (madeKind == "import")
}

// CleanText trims s and refuses control characters. Line breaks and tabs pass only when multiline is true.
func CleanText(s string, multiline bool) (string, bool) {
	s = strings.TrimSpace(strings.ToValidUTF8(s, ""))
	for _, r := range s {
		if unicode.IsControl(r) && (!multiline || (r != '\n' && r != '\t' && r != '\r')) {
			return "", false
		}
	}
	return s, true
}

// tooLong reports whether s has more than max characters (not bytes).
func tooLong(s string, max int) bool { return utf8.RuneCountInString(s) > max }
